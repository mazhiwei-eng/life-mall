package constants

import (
	"fmt"
	"time"
)

type RedisKey string
type RedisTTL int

const (
	RedisLoginCodeKey = "login:code:"
	RedisLoginCodeTTL = time.Minute * 2

	RedisJWTRevokedKey = "auth:jwt:revoked:"

	RedisCacheShopKey = "cache:shop:"
	RedisCacheShopTTL = time.Minute * 30

	RedisCacheShopTypeKey = "cache:shop-type"
	RedisCacheShopTypeTTL = time.Minute * 30

	RedisCacheNullTTL = time.Minute * 2

	RedisLockShopKey = "redis_lock:shop:"

	RedisSeckillStockKey   = "seckill:stock:"
	RedisSeckillOrderKey   = "seckill:order:"
	RedisSeckillPendingKey = "seckill:pending:user:"

	RedisBloomShopKey = "bloom:shop"
	RedisBloomBlogKey = "bloom:blog"

	RedisBlogLikeKey         = "blog:liked:"
	RedisBlogCollectKey      = "blog:collected:"
	RedisBlogLikeDeltaKey    = "blog:delta:liked"
	RedisBlogCollectDeltaKey = "blog:delta:collected"
	RedisBlogEventQueueKey   = "blog:events:interaction"
	RedisBlogHotDirtyKey     = "blog:hot:dirty"
	RedisBlogHotRankKey      = "blog:hot:rank"

	RedisBlogFeedKey      = "feed:"
	RedisBlogOutboxKey    = "feed:outbox:"
	RedisInfluencerSetKey = "feed:influencers"

	RedisFollowKey = "follows:"

	RedisShopGeoKey = "shop:geo:"

	RedisUserSignKey = "user:sign:"
)

// SeckillStockKey 返回带 Hash Tag 的秒杀库存 Key，确保库存与已购集合在 Redis Cluster 模式下落在同一槽位。
func SeckillStockKey(voucherID uint64) string {
	return fmt.Sprintf("%s{%d}", RedisSeckillStockKey, voucherID)
}

// SeckillOrderKey 返回带 Hash Tag 的秒杀一人一单已购集合 Key。
func SeckillOrderKey(voucherID uint64) string {
	return fmt.Sprintf("%s{%d}", RedisSeckillOrderKey, voucherID)
}
