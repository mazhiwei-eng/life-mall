package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"

	v1 "life-mall/api/v1"
)

func newTestRouter(handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(handler)
	engine.GET("/ping", func(ctx *gin.Context) {
		ctx.JSON(http.StatusOK, gin.H{"ok": true})
	})
	return engine
}

func newViper(values map[string]any) *viper.Viper {
	conf := viper.New()
	for key, value := range values {
		conf.Set(key, value)
	}
	return conf
}

func TestAdminAuthDisabledByDefault(t *testing.T) {
	engine := newTestRouter(AdminAuth(newViper(map[string]any{"security.admin_api_key": ""})))
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	engine.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
}

func TestAdminAuthRejectsWrongKey(t *testing.T) {
	conf := newViper(map[string]any{"security.admin_api_key": "secret-key"})
	engine := newTestRouter(AdminAuth(conf))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("X-Admin-Key", "wrong-key")
	engine.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
	var resp v1.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Success {
		t.Fatal("success should be false")
	}
}

func TestAdminAuthAllowsCorrectKey(t *testing.T) {
	conf := newViper(map[string]any{"security.admin_api_key": "secret-key"})
	engine := newTestRouter(AdminAuth(conf))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("X-Admin-Key", "secret-key")
	engine.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
}

func TestCORSMiddlewareWhitelist(t *testing.T) {
	conf := newViper(map[string]any{
		"security.cors_allowed_origins": []string{"http://localhost:5173"},
	})
	engine := newTestRouter(CORSMiddleware(conf))

	// 命中白名单
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	engine.ServeHTTP(recorder, req)
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allowed origin header = %q", got)
	}

	// 未命中白名单：不回写 Access-Control-Allow-Origin
	recorder = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "http://evil.example.com")
	engine.ServeHTTP(recorder, req)
	if got := recorder.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin should not get CORS header, got %q", got)
	}
}

func TestCORSMiddlewarePreflight(t *testing.T) {
	conf := newViper(map[string]any{
		"security.cors_allowed_origins": []string{"http://localhost:5173"},
	})
	engine := newTestRouter(CORSMiddleware(conf))

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/ping", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
	engine.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", recorder.Code)
	}
	if got := recorder.Header().Get("Access-Control-Allow-Methods"); got == "" {
		t.Fatal("preflight should return allowed methods")
	}
}
