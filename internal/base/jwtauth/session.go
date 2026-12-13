package jwtauth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	v1 "life-mall/api/v1"
)

var ErrInvalidRefresh = errors.New("refresh session expired or invalid; please sign in again")

const sessionPrefix = "auth:session:"

type TokenPair struct {
	AccessToken      string
	RefreshToken     string
	RefreshExpiresAt time.Time
	User             *v1.SimpleUser
	IsDemo           bool
}

type sessionData struct {
	User      *v1.SimpleUser `json:"user"`
	IsDemo    bool           `json:"isDemo"`
	ExpiresAt time.Time      `json:"expiresAt"`
}

var createSessionScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return 0 end
redis.call('HSET', KEYS[1], 'digest', ARGV[1], 'data', ARGV[2], 'expires', ARGV[3])
redis.call('PEXPIRE', KEYS[1], ARGV[4])
return 1
`)

// Rotation and reuse detection execute together. Used digests contain no token
// secret. Reusing a consumed credential invalidates the entire session family.
var rotateSessionScript = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 0 then return 0 end
if tonumber(redis.call('HGET', KEYS[1], 'expires')) <= tonumber(ARGV[3]) then
    redis.call('DEL', KEYS[1])
    return 0
end
if redis.call('HGET', KEYS[1], 'digest') ~= ARGV[1] then
    if redis.call('HEXISTS', KEYS[1], 'used:' .. ARGV[1]) == 1 then
        redis.call('DEL', KEYS[1])
    end
    return 0
end
redis.call('HSET', KEYS[1], 'used:' .. ARGV[1], '1', 'digest', ARGV[2])
return 1
`)

var revokeSessionScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'digest') == ARGV[1] or
   redis.call('HEXISTS', KEYS[1], 'used:' .. ARGV[1]) == 1 then
    return redis.call('DEL', KEYS[1])
end
return 0
`)

func sessionKey(id string) string { return sessionPrefix + id }

func randomHex(size int) (string, error) {
	buf := make([]byte, size)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// HMAC binds refresh credentials to the signing key, so changing JWT_SECRET
// invalidates both old access tokens and old refresh credentials.
func (m *Manager) refreshDigest(raw string) string {
	h := hmac.New(sha256.New, m.secret)
	_, _ = h.Write([]byte(raw))
	return hex.EncodeToString(h.Sum(nil))
}

func refreshSessionID(raw string) (string, bool) {
	if len(raw) != 97 || raw[32] != '.' {
		return "", false
	}
	id, secret := raw[:32], raw[33:]
	if _, err := hex.DecodeString(id); err != nil {
		return "", false
	}
	if _, err := hex.DecodeString(secret); err != nil {
		return "", false
	}
	return id, true
}

func (m *Manager) pair(id string, data sessionData) (*TokenPair, error) {
	now := m.now().UTC().Truncate(time.Second)
	expires := now.Add(m.ttl)
	if data.ExpiresAt.Before(expires) {
		expires = data.ExpiresAt
	}
	if !expires.After(now) {
		return nil, ErrInvalidRefresh
	}
	access, err := m.issue(data.User, id, expires)
	if err != nil {
		return nil, err
	}
	secret, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	return &TokenPair{
		AccessToken: access, RefreshToken: id + "." + secret,
		RefreshExpiresAt: data.ExpiresAt, User: data.User, IsDemo: data.IsDemo,
	}, nil
}

func (m *Manager) CreateSession(ctx context.Context, user *v1.SimpleUser, isDemo bool) (*TokenPair, error) {
	id, err := randomHex(16)
	if err != nil {
		return nil, err
	}
	data := sessionData{User: user, IsDemo: isDemo, ExpiresAt: m.now().UTC().Truncate(time.Second).Add(m.refreshTTL)}
	pair, err := m.pair(id, data)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	created, err := createSessionScript.Run(ctx, m.rdb, []string{sessionKey(id)},
		m.refreshDigest(pair.RefreshToken), string(encoded), data.ExpiresAt.UnixMilli(),
		data.ExpiresAt.Sub(m.now()).Milliseconds()).Int()
	if err != nil {
		return nil, fmt.Errorf("create refresh session: %w", err)
	}
	if created != 1 {
		return nil, errors.New("refresh session ID collision")
	}
	return pair, nil
}

func (m *Manager) Refresh(ctx context.Context, raw string) (*TokenPair, error) {
	id, valid := refreshSessionID(raw)
	if !valid {
		return nil, ErrInvalidRefresh
	}
	encoded, err := m.rdb.HGet(ctx, sessionKey(id), "data").Result()
	if errors.Is(err, redis.Nil) {
		return nil, ErrInvalidRefresh
	}
	if err != nil {
		return nil, fmt.Errorf("read refresh session: %w", err)
	}
	var data sessionData
	if err := json.Unmarshal([]byte(encoded), &data); err != nil {
		return nil, fmt.Errorf("decode refresh session: %w", err)
	}
	pair, err := m.pair(id, data)
	if err != nil {
		return nil, err
	}
	rotated, err := rotateSessionScript.Run(ctx, m.rdb, []string{sessionKey(id)},
		m.refreshDigest(raw), m.refreshDigest(pair.RefreshToken), m.now().UnixMilli()).Int()
	if err != nil {
		return nil, fmt.Errorf("rotate refresh session: %w", err)
	}
	if rotated != 1 {
		return nil, ErrInvalidRefresh
	}
	return pair, nil
}

func (m *Manager) RevokeRefresh(ctx context.Context, raw string) error {
	id, valid := refreshSessionID(strings.TrimSpace(raw))
	if !valid {
		return nil
	}
	return revokeSessionScript.Run(ctx, m.rdb, []string{sessionKey(id)}, m.refreshDigest(strings.TrimSpace(raw))).Err()
}
