package middleware

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// CORSMiddleware 基于 security.cors_allowed_origins 白名单收敛跨域来源。
// 仅当请求的 Origin 命中白名单时才回写 Access-Control-Allow-Origin。
// 生产环境走同源 Nginx 反代时仅需配置自有域名；开发环境配置 http://localhost:5173。
// 同时支持通过环境变量 CORS_ALLOWED_ORIGINS（英文逗号分隔）覆盖白名单，便于容器化部署。
func CORSMiddleware(conf *viper.Viper) gin.HandlerFunc {
	allowedOrigins := conf.GetStringSlice("security.cors_allowed_origins")
	if raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); raw != "" {
		allowedOrigins = strings.Split(raw, ",")
	}
	allowSet := make(map[string]struct{}, len(allowedOrigins))
	allowAll := false
	for _, origin := range allowedOrigins {
		origin = strings.TrimSpace(strings.TrimRight(origin, "/"))
		if origin == "" {
			continue
		}
		if origin == "*" {
			allowAll = true
			continue
		}
		allowSet[origin] = struct{}{}
	}

	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin != "" {
			origin = strings.TrimRight(origin, "/")
			_, hit := allowSet[origin]
			if allowAll || hit {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				accessHeaders := c.GetHeader("Access-Control-Request-Headers")
				if accessHeaders == "" {
					accessHeaders = "Authorization, Content-Type, X-Admin-Key"
				}
				c.Header("Access-Control-Allow-Headers", accessHeaders)
				c.Header("Access-Control-Max-Age", "7200")
			}
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
