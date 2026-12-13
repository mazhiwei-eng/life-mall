package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/base/user_holder"
)

func TestJWTAuthenticationRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: store.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	conf := viper.New()
	secret := "test-only-secret-with-at-least-32-bytes"
	conf.Set("auth.jwt.secret", secret)
	tokens, err := jwtauth.New(conf, rdb)
	if err != nil {
		t.Fatal(err)
	}
	id := uint64(42)
	raw, err := tokens.Issue(&v1.SimpleUser{ID: &id})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(JWTAuth(tokens))
	router.GET("/public", func(c *gin.Context) { c.Status(http.StatusOK) })
	router.GET("/private", Login(), func(c *gin.Context) {
		user := user_holder.GetUser(c.Request.Context())
		if user == nil || user.ID == nil || *user.ID != 42 {
			t.Error("verified identity not attached to request context")
		}
		c.Status(http.StatusOK)
	})
	request := func(path, auth string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", auth)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder.Code
	}
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: "lifemall", Subject: "42", Audience: jwt.ClaimStrings{"lifemall-web"}, ID: "expired",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Hour)),
		NotBefore: jwt.NewNumericDate(time.Now().Add(-time.Hour)),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	for _, auth := range []string{"", "old-uuid", "Bearer", "Basic abc", "Bearer " + expired, "Bearer " + raw + "tampered"} {
		if status := request("/public", auth); status != http.StatusOK {
			t.Fatalf("public route status = %d", status)
		}
		if status := request("/private", auth); status != http.StatusUnauthorized {
			t.Fatalf("invalid authentication status = %d", status)
		}
	}
	for _, auth := range []string{raw, "Bearer " + raw, "bearer " + raw} {
		if status := request("/private", auth); status != http.StatusOK {
			t.Fatalf("valid authentication status = %d", status)
		}
	}
	if err := tokens.Revoke(context.Background(), raw); err != nil {
		t.Fatal(err)
	}
	if status := request("/private", "Bearer "+raw); status != http.StatusUnauthorized {
		t.Fatalf("logged-out credential status = %d", status)
	}
	if status := request("/public", "Bearer "+raw); status != http.StatusOK {
		t.Fatalf("public route with logged-out credential status = %d", status)
	}
	other, _ := tokens.Issue(&v1.SimpleUser{ID: &id})
	store.Close()
	if status := request("/private", "Bearer "+other); status != http.StatusServiceUnavailable {
		t.Fatalf("unavailable revocation store status = %d", status)
	}
	if status := request("/public", ""); status != http.StatusOK {
		t.Fatalf("anonymous public route should not need Redis: %d", status)
	}
}
