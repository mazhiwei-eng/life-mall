package constants

import "time"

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

	RedisSeckillStockKey = "seckill:stock:"
	RedisSeckillOrderKey = "seckill:order:"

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
