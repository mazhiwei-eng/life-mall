package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"life-mall/pkg/log"
)

func TestAuthenticationResponsesAreNotLogged(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, entries := observer.New(zap.InfoLevel)
	logger := &log.Logger{Logger: zap.New(core)}
	router := gin.New()
	router.Use(ResponseLogMiddleware(logger))
	for _, path := range []string{"/user/login", "/user/demo-login", "/user/refresh", "/public"} {
		router.POST(path, func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"token": "credential-must-not-appear"})
		})
	}
	for _, path := range []string{"/user/login", "/user/demo-login", "/user/refresh", "/public"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, path, nil))
		if recorder.Code != http.StatusOK || recorder.Body.String() != "{\"token\":\"credential-must-not-appear\"}" {
			t.Fatal("redaction must not modify the HTTP response")
		}
		logged := entries.TakeAll()
		if len(logged) != 1 {
			t.Fatal("expected one response log entry")
		}
		body := logged[0].ContextMap()["response_body"]
		if path == "/public" {
			if body != recorder.Body.String() {
				t.Fatal("non-authentication response logging changed")
			}
		} else if body != "[authentication response redacted]" {
			t.Fatal("authentication credential leaked into response log")
		}
	}
}
