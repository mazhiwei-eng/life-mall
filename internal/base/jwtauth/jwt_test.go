package jwtauth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/constants"
)

func newTestManager(t *testing.T) (*Manager, *miniredis.Miniredis) {
	t.Helper()
	store := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: store.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	conf := viper.New()
	conf.Set("auth.jwt.secret", "test-only-secret-with-at-least-32-bytes")
	m, err := New(conf, rdb)
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC) }
	return m, store
}

func testUser() *v1.SimpleUser {
	id := uint64(42)
	name, icon := "校园同学", "/imgs/avatar.png"
	return &v1.SimpleUser{ID: &id, NickName: &name, Icon: &icon}
}

func TestIssueAuthenticateAndRevoke(t *testing.T) {
	m, store := newTestManager(t)
	ctx := context.Background()
	raw, err := m.Issue(testUser())
	if err != nil {
		t.Fatal(err)
	}
	if len(strings.Split(raw, ".")) != 3 {
		t.Fatal("not a compact JWT")
	}
	if len(store.Keys()) != 0 {
		t.Fatal("issuing a JWT must not create a Redis login session")
	}
	user, err := m.Authenticate(ctx, raw)
	if err != nil || user == nil || *user.ID != 42 || *user.NickName != "校园同学" || *user.Icon != "/imgs/avatar.png" {
		t.Fatalf("unexpected authenticated user: %v, %v", user, err)
	}
	claims, err := m.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Issuer != "lifemall" || claims.Audience[0] != "lifemall-web" || claims.Subject != "42" ||
		claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 30*time.Minute {
		t.Fatal("incorrect registered claims")
	}

	second, err := m.Issue(testUser())
	if err != nil {
		t.Fatal(err)
	}
	secondClaims, _ := m.Parse(second)
	if secondClaims.ID == claims.ID {
		t.Fatal("separate logins must have unique JWT IDs")
	}

	issued := m.now()
	m.now = func() time.Time { return issued.Add(10 * time.Minute) }
	if err := m.Revoke(ctx, raw); err != nil {
		t.Fatal(err)
	}
	key := constants.RedisJWTRevokedKey + claims.ID
	if !store.Exists(key) || store.TTL(key) != 20*time.Minute {
		t.Fatal("revocation must expire with the original JWT")
	}
	if err := m.Revoke(ctx, raw); err != nil {
		t.Fatal("repeated logout must be safe:", err)
	}
	if _, err := m.Authenticate(ctx, raw); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("revoked JWT authenticated:", err)
	}
	if _, err := m.Authenticate(ctx, second); err != nil {
		t.Fatal("logout should only revoke the current login:", err)
	}
	store.FastForward(20 * time.Minute)
	if store.Exists(key) {
		t.Fatal("revocation entry did not expire")
	}
	m.now = func() time.Time { return issued.Add(30 * time.Minute) }
	if _, err := m.Authenticate(ctx, second); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("expired JWT authenticated:", err)
	}
	if err := m.Revoke(ctx, raw); err != nil {
		t.Fatal("logout of expired token must be idempotent:", err)
	}
}

func TestRejectInvalidJWTs(t *testing.T) {
	m, _ := newTestManager(t)
	valid, err := m.Issue(testUser())
	if err != nil {
		t.Fatal(err)
	}
	validClaims, _ := m.Parse(valid)
	cases := []struct {
		name   string
		mutate func(*Claims)
		method jwt.SigningMethod
		key    any
	}{
		{name: "wrong issuer", mutate: func(c *Claims) { c.Issuer = "other" }},
		{name: "wrong audience", mutate: func(c *Claims) { c.Audience = jwt.ClaimStrings{"other"} }},
		{name: "missing expiry", mutate: func(c *Claims) { c.ExpiresAt = nil }},
		{name: "expired", mutate: func(c *Claims) { c.ExpiresAt = jwt.NewNumericDate(m.now().Add(-time.Second)) }},
		{name: "future issued at", mutate: func(c *Claims) { c.IssuedAt = jwt.NewNumericDate(m.now().Add(time.Minute)) }},
		{name: "future not before", mutate: func(c *Claims) { c.NotBefore = jwt.NewNumericDate(m.now().Add(time.Minute)) }},
		{name: "missing issued at", mutate: func(c *Claims) { c.IssuedAt = nil }},
		{name: "missing not before", mutate: func(c *Claims) { c.NotBefore = nil }},
		{name: "missing JWT ID", mutate: func(c *Claims) { c.ID = "" }},
		{name: "invalid user", mutate: func(c *Claims) { c.Subject = "not-a-user" }},
		{name: "zero user", mutate: func(c *Claims) { c.Subject = "0" }},
		{name: "missing user", mutate: func(c *Claims) { c.Subject = "" }},
		{name: "wrong key", key: []byte("different-secret-at-least-32-bytes-long")},
		{name: "wrong algorithm", method: jwt.SigningMethodHS384},
		{name: "unsigned", method: jwt.SigningMethodNone, key: jwt.UnsafeAllowNoneSignatureType},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims := *validClaims
			if tc.mutate != nil {
				tc.mutate(&claims)
			}
			method, key := tc.method, tc.key
			if method == nil {
				method = jwt.SigningMethodHS256
			}
			if key == nil {
				key = m.secret
			}
			raw, err := jwt.NewWithClaims(method, claims).SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := m.Parse(raw); !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("expected rejection, got %v", err)
			}
		})
	}
	for _, raw := range []string{"", "old-uuid-token", valid + "tampered"} {
		if _, err := m.Parse(raw); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("malformed token accepted: %v", err)
		}
	}
}

func TestRedisFailureDoesNotAcceptJWT(t *testing.T) {
	m, store := newTestManager(t)
	raw, _ := m.Issue(testUser())
	store.Close()
	if _, err := m.Authenticate(context.Background(), raw); err == nil || errors.Is(err, ErrInvalidToken) {
		t.Fatal("Redis failure must surface as an availability error:", err)
	}
	if err := m.Revoke(context.Background(), raw); err == nil {
		t.Fatal("logout must not report success when revocation fails")
	}
}

func TestConfigurationValidation(t *testing.T) {
	_, store := newTestManager(t)
	rdb := redis.NewClient(&redis.Options{Addr: store.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	for _, secret := range []string{"", "short", strings.Repeat(" ", 40)} {
		conf := viper.New()
		conf.Set("auth.jwt.secret", secret)
		if _, err := New(conf, rdb); err == nil {
			t.Fatal("weak/missing secret accepted")
		}
	}
	conf := viper.New()
	conf.Set("auth.jwt.secret", "test-only-secret-with-at-least-32-bytes")
	for _, ttl := range []string{"0s", "-1m", "invalid"} {
		conf.Set("auth.jwt.access_ttl", ttl)
		if _, err := New(conf, rdb); err == nil {
			t.Fatal("invalid lifetime accepted:", ttl)
		}
	}
	conf.Set("auth.jwt.access_ttl", "15m")
	m, err := New(conf, rdb)
	if err != nil || m.ttl != 15*time.Minute {
		t.Fatal("configured lifetime not applied:", err)
	}
	if _, err := New(conf, nil); err == nil {
		t.Fatal("missing revocation store accepted")
	}
	if _, err := m.Issue(nil); err == nil {
		t.Fatal("missing user accepted")
	}
}

func TestTokenFromHeader(t *testing.T) {
	for input, want := range map[string]string{
		"": "", "Bearer": "", " Bearer ": "", "Bearer abc": "abc",
		" bearer   abc ": "abc", "abc": "abc", "Basic abc": "", "Bearer abc def": "",
	} {
		if got := TokenFromHeader(input); got != want {
			t.Fatalf("header %q: got %q, want %q", input, got, want)
		}
	}
}
