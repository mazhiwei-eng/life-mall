package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"

	v1 "life-mall/api/v1"
)

// AdminAuth 管理员接口鉴权中间件（保护 PUT /shop、POST /voucher、POST /voucher/seckill）。
//
//	security.admin_api_key 为空 -> 默认拒绝（HTTP 403 管理接口未启用）
//	请求头 X-Admin-Key 与配置不一致 -> HTTP 403 无管理员权限
//
// 敏感配置由环境变量 ADMIN_API_KEY 注入，禁止硬编码。
func AdminAuth(conf *viper.Viper) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		expected := strings.TrimSpace(conf.GetString("security.admin_api_key"))
		if expected == "" {
			ctx.AbortWithStatusJSON(http.StatusForbidden, v1.Response{
				Success:  false,
				ErrorMsg: v1.ErrAdminDisabled.Error(),
			})
			return
		}
		got := strings.TrimSpace(ctx.GetHeader("X-Admin-Key"))
		if subtle.ConstantTimeCompare([]byte(got), []byte(expected)) != 1 {
			ctx.AbortWithStatusJSON(http.StatusForbidden, v1.Response{
				Success:  false,
				ErrorMsg: v1.ErrNoAdminAuth.Error(),
			})
			return
		}
		ctx.Next()
	}
}
