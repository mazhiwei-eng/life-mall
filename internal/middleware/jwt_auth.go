package middleware

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	v1 "life-mall/api/v1"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/base/user_holder"
)

// JWTAuth optionally resolves a user; Login enforces authentication per route.
// Invalid credentials remain anonymous on public routes. No sliding renewal.
func JWTAuth(tokens *jwtauth.Manager) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if ctx.Request.Method == http.MethodPost {
			switch ctx.Request.URL.Path {
			case "/user/login", "/user/demo-login", "/user/refresh", "/user/logout":
				ctx.Next()
				return
			}
		}
		raw := jwtauth.TokenFromHeader(ctx.GetHeader("Authorization"))
		if raw == "" {
			ctx.Next()
			return
		}
		user, err := tokens.Authenticate(ctx.Request.Context(), raw)
		if errors.Is(err, jwtauth.ErrInvalidToken) {
			ctx.Next()
			return
		}
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusServiceUnavailable, v1.Response{
				Success: false, ErrorMsg: "登录校验暂不可用，请稍后重试",
			})
			return
		}
		ctx.Request = ctx.Request.WithContext(user_holder.WithUser(ctx.Request.Context(), user))
		ctx.Next()
	}
}
