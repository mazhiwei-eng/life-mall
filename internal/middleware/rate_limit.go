package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/ratelimit"
	"life-mall/internal/base/user_holder"
)

// RateLimit 基于 Redis 计数器的接口限流中间件。
//   - byUser == true 时按登录用户 ID 维度限流，未登录时降级为客户端 IP；
//   - byUser == false 时按客户端 IP 维度限流。
//
// 超过阈值返回 HTTP 429 + 统一错误响应体。
func RateLimit(rdb *redis.Client, keyPrefix string, limit int, window time.Duration, byUser bool) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		subject := ""
		if byUser {
			if user := user_holder.GetUser(ctx.Request.Context()); user != nil && user.ID != nil {
				subject = "u:" + strconv.FormatUint(*user.ID, 10)
			}
		}
		if subject == "" {
			subject = "ip:" + ctx.ClientIP()
		}
		key := "rate:limit:" + keyPrefix + ":" + subject

		allowed, _, err := ratelimit.Consume(ctx.Request.Context(), rdb, key, limit, window)
		if err != nil {
			// Redis 异常时放行，避免限流组件影响核心链路可用性
			ctx.Next()
			return
		}
		if !allowed {
			retryAfter := int(window.Seconds())
			if retryAfter < 1 {
				retryAfter = 1
			}
			ctx.Header("Retry-After", strconv.Itoa(retryAfter))
			ctx.AbortWithStatusJSON(http.StatusTooManyRequests, v1.Response{
				Success:  false,
				ErrorMsg: v1.ErrTooManyRequests.Error(),
			})
			return
		}
		ctx.Next()
	}
}
