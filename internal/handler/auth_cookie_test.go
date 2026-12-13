package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	v1 "life-mall/api/v1"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/middleware"
	"life-mall/internal/service"
)

// Exercise the actual JWT manager, Lua scripts and HTTP cookie boundary together.
type cookieUserService struct {
	service.UserService
	tokens *jwtauth.Manager
}

func cookieResponse(pair *jwtauth.TokenPair) *v1.LoginRespData {
	return &v1.LoginRespData{Token: pair.AccessToken, User: pair.User, IsDemo: pair.IsDemo, RefreshToken: pair.RefreshToken, RefreshExpiresAt: pair.RefreshExpiresAt}
}

func (s cookieUserService) Login(ctx context.Context, _ *v1.LoginReq) (*v1.LoginRespData, error) {
	id := uint64(42)
	pair, err := s.tokens.CreateSession(ctx, &v1.SimpleUser{ID: &id}, false)
	if err != nil {
		return nil, err
	}
	return cookieResponse(pair), nil
}

func (s cookieUserService) Refresh(ctx context.Context, raw string) (*v1.LoginRespData, error) {
	pair, err := s.tokens.Refresh(ctx, raw)
	if err != nil {
		return nil, err
	}
	return cookieResponse(pair), nil
}

func (s cookieUserService) Logout(ctx context.Context, access, refresh string) error {
	if err := s.tokens.Revoke(ctx, access); err != nil {
		return err
	}
	return s.tokens.RevokeRefresh(ctx, refresh)
}

func TestRefreshCookieHTTPFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: store.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	conf := viper.New()
	conf.Set("auth.jwt.secret", strings.Repeat("test-key", 8))
	conf.Set("env", "prod")
	conf.Set("security.cors_allowed_origins", []string{"https://trusted.example", "*"})
	tokens, err := jwtauth.New(conf, rdb)
	if err != nil {
		t.Fatal(err)
	}
	h := NewUserHandler(nil, cookieUserService{tokens: tokens}, conf)
	router := gin.New()
	router.Use(middleware.JWTAuth(tokens))
	router.POST("/user/login", h.Login)
	router.POST("/user/refresh", h.Refresh)
	router.POST("/user/logout", h.Logout)
	router.GET("/private", middleware.Login(), func(c *gin.Context) { c.Status(http.StatusOK) })
	request := func(path, origin, header, access string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		method := http.MethodPost
		if path == "/private" {
			method = http.MethodGet
		}
		req := httptest.NewRequest(method, "https://mall.example"+path, strings.NewReader(`{"phone":"13800000000","code":"123456"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Requested-With", header)
		if access != "" {
			req.Header.Set("Authorization", "Bearer "+access)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}
	for _, origin := range []string{"https://evil.example", "http://mall.example", "null"} {
		if got := request("/user/login", origin, "XMLHttpRequest", "", nil); got.Code != http.StatusForbidden {
			t.Fatal("untrusted origin accepted:", origin, got.Code)
		}
	}
	if got := request("/user/refresh", "https://mall.example", "", "", nil); got.Code != http.StatusForbidden {
		t.Fatal("simple request accepted")
	}
	login := request("/user/login", "https://mall.example", "XMLHttpRequest", "", nil)
	if login.Code != http.StatusOK {
		t.Fatal(login.Code, login.Body.String())
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing refresh cookie")
	}
	cookie := cookies[0]
	if cookie.Name != refreshCookieName || !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge < 604790 {
		t.Fatal("wrong cookie attributes:", cookie)
	}
	if login.Header().Get("Cache-Control") != "no-store" || strings.Contains(login.Body.String(), cookie.Value) || strings.Contains(login.Body.String(), "refreshToken") {
		t.Fatal("refresh credential leaked/cached")
	}
	var result struct {
		Data v1.LoginRespData `json:"data"`
	}
	if err := json.Unmarshal(login.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	oldAccess := result.Data.Token
	if got := request("/private", "", "", oldAccess, nil); got.Code != http.StatusOK {
		t.Fatal("login JWT rejected")
	}
	refresh := request("/user/refresh", "https://trusted.example", "XMLHttpRequest", "expired-access", cookie)
	if refresh.Code != http.StatusOK {
		t.Fatal(refresh.Code, refresh.Body.String())
	}
	newCookie := refresh.Result().Cookies()[0]
	if newCookie.Value == cookie.Value || !newCookie.Expires.Equal(cookie.Expires) {
		t.Fatal("rotation extended absolute cookie expiry")
	}
	_ = json.Unmarshal(refresh.Body.Bytes(), &result)
	newAccess := result.Data.Token
	// Logout must work using the cookie even when Authorization has expired.
	logout := request("/user/logout", "https://mall.example", "XMLHttpRequest", "expired-access", newCookie)
	if logout.Code != http.StatusOK || logout.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("logout did not clear cookie")
	}
	for _, access := range []string{oldAccess, newAccess} {
		if got := request("/private", "", "", access, nil); got.Code != http.StatusUnauthorized {
			t.Fatal("logout left access valid")
		}
	}
	if got := request("/user/refresh", "", "XMLHttpRequest", "", newCookie); got.Code != http.StatusUnauthorized || got.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal("revoked cookie refreshed")
	}
	// Availability errors preserve the cookie and return no internal Redis details.
	login = request("/user/login", "", "XMLHttpRequest", "", nil)
	cookie = login.Result().Cookies()[0]
	_ = json.Unmarshal(login.Body.Bytes(), &result)
	store.Close()
	unavailable := request("/user/refresh", "", "XMLHttpRequest", result.Data.Token, cookie)
	if unavailable.Code != http.StatusServiceUnavailable || len(unavailable.Result().Cookies()) != 0 || strings.Contains(unavailable.Body.String(), "127.0.0.1") {
		t.Fatal("outage mishandled:", unavailable.Code, unavailable.Body.String())
	}
	logout = request("/user/logout", "", "XMLHttpRequest", result.Data.Token, cookie)
	if logout.Code != http.StatusServiceUnavailable || len(logout.Result().Cookies()) != 0 {
		t.Fatal("failed logout reported success")
	}
	conf.Set("auth.jwt.cookie_secure", false)
	if h.refreshCookie("value").Secure {
		t.Fatal("HTTP demo override ignored")
	}
}
