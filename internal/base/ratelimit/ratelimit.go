// Package ratelimit 提供基于 Redis 的轻量级原子计数器限流能力（INCR + 首次 EXPIRE 的 Lua 脚本）。
package ratelimit

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

// incrWithExpireScript 原子自增并在首次写入时设置过期时间，避免多命令竞态导致 key 永不过期。
var incrWithExpireScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
    redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return current
`)

// Consume 在给定时间窗口内消耗一次配额。
// 返回 allowed 表示是否仍在配额内，current 为当前窗口累计次数。
// Redis 故障时默认放行（fail-open），避免限流组件拖垮核心业务。
func Consume(ctx context.Context, rdb *redis.Client, key string, limit int, window time.Duration) (allowed bool, current int64, err error) {
	if rdb == nil || key == "" || limit <= 0 || window <= 0 {
		return true, 0, nil
	}
	current, err = incrWithExpireScript.Run(ctx, rdb, []string{key}, window.Milliseconds()).Int64()
	if err != nil {
		return true, 0, err
	}
	return current <= int64(limit), current, nil
}
