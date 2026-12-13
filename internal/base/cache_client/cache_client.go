package cache_client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/duke-git/lancet/v2/random"
	"github.com/jinzhu/copier"
	"github.com/redis/go-redis/v9"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/redis_data"
	"life-mall/internal/model"
	"gorm.io/gorm"
	"math/rand/v2"
	"time"
)

var cacheUnlockScript = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0
`)



// WithJitterTTL 为给定的基础时间间隔添加随机抖动，以减少缓存击穿的风险。它会在基础时间间隔的 20% 范围内随机增加一个时间值，从而使得多个请求不会在同一时间点同时过期。
func WithJitterTTL(base time.Duration) time.Duration {
	if base <= 0 {
		return base
	}
	maxJitter := int64(base) / 5
	if maxJitter <= 0 {
		return base
	}
	return base + time.Duration(rand.Int64N(maxJitter))
}
// CacheClient 是一个通用的缓存客户端接口，提供了多种缓存操作方法，包括设置缓存、逻辑过期设置、缓存穿透查询、互斥锁查询以及逻辑过期查询等。
type CacheClient[ENTITY any] interface {
	Set(ctx context.Context, key string, value any, expireTime time.Duration) error
	SetWithLogicExpire(ctx context.Context, key string, value *ENTITY, expireTime time.Duration) error
	QueryWithPassThrough(ctx context.Context, keyPrefix string, id uint64, dbFallback func(uint64) (*ENTITY, error), expireTime time.Duration) (*ENTITY, error)
	QueryWithMutex(ctx context.Context, keyPrefix string, id uint64, dbFallback func(uint64) (*ENTITY, error), expireTime time.Duration) (*ENTITY, error)
	QueryWithLogicalExpire(ctx context.Context, keyPrefix string, id uint64, dbFallback func(uint64) (*ENTITY, error), expireTime time.Duration) (*ENTITY, error)
}
// cacheClient 是 CacheClient 接口的实现，它使用 Redis 作为底层存储。
type cacheClient[ENTITY any] struct {
	rdb *redis.Client
}
// NewCacheClient 创建一个新的 CacheClient 实例。
func NewCacheClient[ENTITY any](rdb *redis.Client) CacheClient[ENTITY] {
	return &cacheClient[ENTITY]{
		rdb: rdb,
	}
}
// Set 方法将给定的值存储在 Redis 中，并设置过期时间。如果值不是字符串或字节切片，它会先将其序列化为 JSON。
func (c *cacheClient[ENTITY]) Set(ctx context.Context, key string, value any, expireTime time.Duration) error {
	var payload any = value
	switch value.(type) {
	case string, []byte:
	default:
		b, err := json.Marshal(value)
		if err != nil {
			return err
		}
		payload = b
	}
	return c.rdb.Set(ctx, key, payload, WithJitterTTL(expireTime)).Err()
}
// SetWithLogicExpire 方法将给定的值存储在 Redis 中，并设置逻辑过期时间。它会将值和过期时间封装在一个 RedisData 结构中，然后序列化为 JSON 存储。
func (c *cacheClient[ENTITY]) SetWithLogicExpire(ctx context.Context, key string, value *ENTITY, expireTime time.Duration) error {
	redisData := redis_data.RedisData[*ENTITY]{
		ExpireTime: time.Now().Add(WithJitterTTL(expireTime)),
		Data:       value,
	}
	return c.rdb.Set(ctx, key, redisData, 0).Err()
}

func (c *cacheClient[ENTITY]) QueryWithPassThrough(ctx context.Context, keyPrefix string, id uint64, dbFallback func(uint64) (*ENTITY, error), expireTime time.Duration) (*ENTITY, error) {
	key := fmt.Sprintf("%s%d", keyPrefix, id)
	shopJson, err := c.rdb.Get(ctx, key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	if shopJson != "" {
		var ret ENTITY
		if err := json.Unmarshal([]byte(shopJson), &ret); err != nil {
			return nil, err
		}
		return &ret, nil
	}
	if err == nil {
		return nil, gorm.ErrRecordNotFound
	}

	ret, err := dbFallback(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if setErr := c.rdb.Set(ctx, key, "", WithJitterTTL(constants.RedisCacheNullTTL)).Err(); setErr != nil {
				return nil, setErr
			}
		}
		return nil, err
	}

	return ret, c.Set(ctx, key, ret, expireTime)
}

func (c *cacheClient[ENTITY]) QueryWithMutex(ctx context.Context, keyPrefix string, id uint64, dbFallback func(uint64) (*ENTITY, error), expireTime time.Duration) (ret *ENTITY, err error) {
	key := fmt.Sprintf("%s%d", keyPrefix, id)
	for attempt := 0; attempt < 20; attempt++ {
		shopJson, getErr := c.rdb.Get(ctx, key).Result()
		if getErr != nil && !errors.Is(getErr, redis.Nil) {
			return nil, getErr
		}
		if shopJson != "" {
			var val ENTITY
			if unmarshalErr := json.Unmarshal([]byte(shopJson), &val); unmarshalErr != nil {
				return nil, unmarshalErr
			}
			return &val, nil
		}
		if getErr == nil {
			return nil, gorm.ErrRecordNotFound
		}

		lockKey := fmt.Sprintf("redis_lock:%s%d", keyPrefix, id)
		lockToken, isLock, lockErr := c.tryLock(ctx, lockKey)
		if lockErr != nil {
			return nil, lockErr
		}
		if !isLock {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Millisecond * 50):
			}
			continue
		}

		defer func() {
			_ = c.unlock(context.Background(), lockKey, lockToken)
		}()

		// Double Check after acquiring mutex
		shopJson, getErr = c.rdb.Get(ctx, key).Result()
		if getErr != nil && !errors.Is(getErr, redis.Nil) {
			return nil, getErr
		}
		if shopJson != "" {
			var val ENTITY
			if unmarshalErr := json.Unmarshal([]byte(shopJson), &val); unmarshalErr != nil {
				return nil, unmarshalErr
			}
			return &val, nil
		}
		if getErr == nil {
			return nil, gorm.ErrRecordNotFound
		}

		entity, dbErr := dbFallback(id)
		if dbErr != nil {
			if errors.Is(dbErr, gorm.ErrRecordNotFound) {
				_ = c.rdb.Set(ctx, key, "", WithJitterTTL(constants.RedisCacheNullTTL)).Err()
			}
			return nil, dbErr
		}

		if setErr := c.Set(ctx, key, entity, expireTime); setErr != nil {
			return nil, setErr
		}
		return entity, nil
	}
	return dbFallback(id)
}

func (c *cacheClient[ENTITY]) QueryWithLogicalExpire(ctx context.Context, keyPrefix string, id uint64, dbFallback func(uint64) (*ENTITY, error), expireTime time.Duration) (ret *ENTITY, err error) {
	key := fmt.Sprintf("%s%d", keyPrefix, id)
	shopJson, err := c.rdb.Get(ctx, key).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	// If hot key not yet pre-warmed, acquire mutex and initialize with logical expire
	if errors.Is(err, redis.Nil) || shopJson == "" {
		if err == nil && shopJson == "" {
			return nil, gorm.ErrRecordNotFound
		}
		lockKey := fmt.Sprintf("redis_lock:%s%d", keyPrefix, id)
		lockToken, isLock, lockErr := c.tryLock(ctx, lockKey)
		if lockErr == nil && isLock {
			defer func() { _ = c.unlock(context.Background(), lockKey, lockToken) }()
			// Double check cache after acquiring lock
			if cached, getErr := c.rdb.Get(ctx, key).Result(); getErr == nil {
				if cached == "" {
					return nil, gorm.ErrRecordNotFound
				}
				var rd redis_data.RedisData[ENTITY]
				if uErr := json.Unmarshal([]byte(cached), &rd); uErr == nil && !rd.ExpireTime.IsZero() {
					return &rd.Data, nil
				}
			}
			entity, dbErr := dbFallback(id)
			if dbErr != nil {
				if errors.Is(dbErr, gorm.ErrRecordNotFound) {
					_ = c.rdb.Set(ctx, key, "", WithJitterTTL(constants.RedisCacheNullTTL)).Err()
				}
				return nil, dbErr
			}
			_ = c.SetWithLogicExpire(ctx, key, entity, expireTime)
			return entity, nil
		}
		return dbFallback(id)
	}

	var redisData redis_data.RedisData[ENTITY]
	if err := json.Unmarshal([]byte(shopJson), &redisData); err != nil || redisData.ExpireTime.IsZero() {
		// Fallback in case value was stored as plain JSON entity
		var plain ENTITY
		if plainErr := json.Unmarshal([]byte(shopJson), &plain); plainErr == nil {
			_ = c.SetWithLogicExpire(ctx, key, &plain, expireTime)
			return &plain, nil
		}
		if err != nil {
			return nil, err
		}
		return nil, errors.New("invalid logical expire cache payload")
	}
	var copied ENTITY
	if err := copier.Copy(&copied, &redisData.Data); err != nil {
		return nil, err
	}
	ret = &copied

	if redisData.ExpireTime.After(time.Now()) {
		return ret, nil
	}

	lockKey := fmt.Sprintf("redis_lock:%s%d", keyPrefix, id)
	lockToken, isLock, err := c.tryLock(ctx, lockKey)
	if err != nil {
		return ret, nil
	}
	if isLock {
		go func() {
			defer func() {
				_ = c.unlock(context.Background(), lockKey, lockToken)
			}()
			// Double check whether another goroutine already refreshed the logical expire cache
			if latestRaw, getErr := c.rdb.Get(context.Background(), key).Result(); getErr == nil && latestRaw != "" {
				var latestRD redis_data.RedisData[ENTITY]
				if uErr := json.Unmarshal([]byte(latestRaw), &latestRD); uErr == nil && latestRD.ExpireTime.After(time.Now()) {
					return
				}
			}
			retFromDB, dbErr := dbFallback(id)
			if dbErr != nil {
				return
			}
			_ = c.SetWithLogicExpire(context.Background(), key, retFromDB, expireTime)
		}()
	}
	return ret, nil
}

func (c *cacheClient[ENTITY]) tryLock(ctx context.Context, key string) (string, bool, error) {
	token, err := random.UUIdV4()
	if err != nil {
		return "", false, err
	}
	ok, err := c.rdb.SetNX(ctx, key, token, time.Second*10).Result()
	return token, ok, err
}

func (c *cacheClient[ENTITY]) unlock(ctx context.Context, key, token string) error {
	return cacheUnlockScript.Run(ctx, c.rdb, []string{key}, token).Err()
}

func NewCacheClientForShop(rdb *redis.Client) CacheClient[model.Shop] {
	return NewCacheClient[model.Shop](rdb)
}
