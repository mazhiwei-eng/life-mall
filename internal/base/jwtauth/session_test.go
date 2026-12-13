package jwtauth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	v1 "life-mall/api/v1"
)

func TestRefreshAfterAccessExpiryAndAbsoluteDeadline(t *testing.T) {
	m, store := newTestManager(t)
	ctx := context.Background()
	pair, err := m.CreateSession(ctx, testUser(), true)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := refreshSessionID(pair.RefreshToken)
	if ttl := store.TTL(sessionKey(id)); ttl != 7*24*time.Hour {
		t.Fatal("wrong refresh lifetime:", ttl)
	}
	values, _ := m.rdb.HGetAll(ctx, sessionKey(id)).Result()
	encoded, _ := json.Marshal(values)
	if strings.Contains(string(encoded), pair.RefreshToken) || strings.Contains(string(encoded), pair.RefreshToken[33:]) {
		t.Fatal("raw refresh secret persisted")
	}
	loginTime := m.now()
	m.now = func() time.Time { return loginTime.Add(31 * time.Minute) }
	store.FastForward(31 * time.Minute)
	if _, err := m.Authenticate(ctx, pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("expired access accepted")
	}
	rotated, err := m.Refresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.RefreshToken == pair.RefreshToken || !rotated.IsDemo || *rotated.User.ID != 42 {
		t.Fatal("incorrect rotation")
	}
	if !rotated.RefreshExpiresAt.Equal(pair.RefreshExpiresAt) || store.TTL(sessionKey(id)) != 7*24*time.Hour-31*time.Minute {
		t.Fatal("rotation extended deadline")
	}
	if _, err := m.Authenticate(ctx, rotated.AccessToken); err != nil {
		t.Fatal(err)
	}
	claims, _ := m.Parse(rotated.AccessToken)
	if claims.SessionID != id || claims.ExpiresAt.Sub(m.now()) != 30*time.Minute {
		t.Fatal("wrong refreshed claims")
	}
	m.now = func() time.Time { return pair.RefreshExpiresAt.Add(-time.Minute) }
	nearEnd, err := m.Refresh(ctx, rotated.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	claims, _ = m.Parse(nearEnd.AccessToken)
	if !claims.ExpiresAt.Time.Equal(pair.RefreshExpiresAt) {
		t.Fatal("access outlived session")
	}
	m.now = func() time.Time { return pair.RefreshExpiresAt }
	if _, err := m.Refresh(ctx, nearEnd.RefreshToken); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal("absolute deadline not enforced:", err)
	}
}

func TestRefreshReuseRevokesFamilyButUnknownSecretDoesNot(t *testing.T) {
	m, _ := newTestManager(t)
	ctx := context.Background()
	pair, _ := m.CreateSession(ctx, testUser(), false)
	otherDevice, _ := m.CreateSession(ctx, testUser(), false)
	wrong := pair.RefreshToken[:33] + strings.Repeat("0", 64)
	if _, err := m.Refresh(ctx, wrong); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal(err)
	}
	if err := m.RevokeRefresh(ctx, wrong); err != nil {
		t.Fatal(err)
	}
	rotated, err := m.Refresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatal("unknown secret must not revoke legitimate session:", err)
	}
	if _, err := m.Refresh(ctx, pair.RefreshToken); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal("consumed refresh accepted")
	}
	for _, access := range []string{pair.AccessToken, rotated.AccessToken} {
		if _, err := m.Authenticate(ctx, access); !errors.Is(err, ErrInvalidToken) {
			t.Fatal("reuse failed to revoke access")
		}
	}
	if _, err := m.Refresh(ctx, rotated.RefreshToken); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal("reuse failed to revoke refresh")
	}
	if _, err := m.Authenticate(ctx, otherDevice.AccessToken); err != nil {
		t.Fatal("another device revoked:", err)
	}
}

func TestRefreshConcurrentConsumptionAndLogout(t *testing.T) {
	m, _ := newTestManager(t)
	ctx := context.Background()
	pair, _ := m.CreateSession(ctx, testUser(), false)
	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := m.Refresh(ctx, pair.RefreshToken); err == nil {
				successes.Add(1)
			} else if !errors.Is(err, ErrInvalidRefresh) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 1 {
		t.Fatal("credential consumed more than once:", successes.Load())
	}
	if _, err := m.Authenticate(ctx, pair.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatal("reuse must revoke session")
	}
	// A consumed cookie still authorizes logout of its family, including after access expiry.
	pair, _ = m.CreateSession(ctx, testUser(), false)
	rotated, _ := m.Refresh(ctx, pair.RefreshToken)
	start := m.now()
	m.now = func() time.Time { return start.Add(time.Hour) }
	if err := m.Revoke(ctx, pair.AccessToken); err != nil {
		t.Fatal(err)
	}
	if err := m.RevokeRefresh(ctx, pair.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Refresh(ctx, rotated.RefreshToken); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal("logout with expired access failed")
	}
	if err := m.RevokeRefresh(ctx, pair.RefreshToken); err != nil {
		t.Fatal("repeated logout:", err)
	}
}

func TestRefreshSecretRotationAndUnavailableRedis(t *testing.T) {
	m, store := newTestManager(t)
	ctx := context.Background()
	pair, _ := m.CreateSession(ctx, testUser(), false)
	m.secret = []byte(strings.Repeat("new-key-", 8))
	if _, err := m.Refresh(ctx, pair.RefreshToken); !errors.Is(err, ErrInvalidRefresh) {
		t.Fatal("key rotation must invalidate refresh")
	}
	for _, raw := range []string{"", "invalid", strings.Repeat("z", 32) + "." + strings.Repeat("0", 64)} {
		if _, err := m.Refresh(ctx, raw); !errors.Is(err, ErrInvalidRefresh) {
			t.Fatal("malformed refresh accepted")
		}
	}
	store.Close()
	if _, err := m.Refresh(ctx, pair.RefreshToken); err == nil || errors.Is(err, ErrInvalidRefresh) {
		t.Fatal("outage mistaken for expired session:", err)
	}
	if _, err := m.CreateSession(ctx, &v1.SimpleUser{}, false); err == nil {
		t.Fatal("missing user ID accepted")
	}
}
