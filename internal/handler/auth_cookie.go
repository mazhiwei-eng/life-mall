package handler

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	v1 "life-mall/api/v1"
)

const refreshCookieName = "lifemall_refresh"

// Credential endpoints require a non-simple request header and verify Origin.
// This also prevents login CSRF. Wildcard CORS never grants cookie access here.
func (h *UserHandler) checkAuthRequest(ctx *gin.Context) bool {
	ctx.Header("Cache-Control", "no-store")
	allowed := ctx.GetHeader("X-Requested-With") == "XMLHttpRequest"
	origin := ctx.GetHeader("Origin")
	if origin != "" {
		parsed, err := url.Parse(origin)
		scheme := "http"
		if ctx.Request.TLS != nil || ctx.GetHeader("X-Forwarded-Proto") == "https" {
			scheme = "https"
		}
		sameOrigin := err == nil && parsed.User == nil && parsed.Host == ctx.Request.Host && parsed.Scheme == scheme && parsed.Path == "" && parsed.RawQuery == "" && parsed.Fragment == ""
		trusted := false
		origins := h.conf.GetStringSlice("security.cors_allowed_origins")
		if raw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS")); raw != "" {
			origins = strings.Split(raw, ",")
		}
		for _, candidate := range origins {
			if strings.TrimRight(strings.TrimSpace(candidate), "/") == origin && origin != "*" && origin != "null" {
				trusted = true
			}
		}
		allowed = allowed && (sameOrigin || trusted)
	}
	if !allowed {
		v1.HandleError(ctx, http.StatusForbidden, "请求来源校验失败", nil)
	}
	return allowed
}

func (h *UserHandler) refreshCookie(value string) *http.Cookie {
	secure := h.conf.GetString("env") == "prod"
	if h.conf.IsSet("auth.jwt.cookie_secure") {
		secure = h.conf.GetBool("auth.jwt.cookie_secure")
	}
	return &http.Cookie{Name: refreshCookieName, Value: value, Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode}
}

func (h *UserHandler) writeRefreshCookie(ctx *gin.Context, data *v1.LoginRespData) {
	cookie := h.refreshCookie(data.RefreshToken)
	cookie.Expires = data.RefreshExpiresAt
	cookie.MaxAge = int(time.Until(data.RefreshExpiresAt).Seconds())
	if cookie.MaxAge < 1 {
		cookie.MaxAge = 1
	}
	http.SetCookie(ctx.Writer, cookie)
}

func (h *UserHandler) clearRefreshCookie(ctx *gin.Context) {
	cookie := h.refreshCookie("")
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(1, 0).UTC()
	http.SetCookie(ctx.Writer, cookie)
}
