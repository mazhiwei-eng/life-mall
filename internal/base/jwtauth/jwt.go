// Package jwtauth signs access tokens and rotates/revokes refresh sessions in Redis.
package jwtauth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/constants"
)

var ErrInvalidToken = errors.New("invalid or expired access token")

type Claims struct {
	jwt.RegisteredClaims
	SessionID string  `json:"sid,omitempty"`
	NickName  *string `json:"nickName,omitempty"`
	Icon      *string `json:"icon,omitempty"`
}

type Manager struct {
	secret     []byte
	issuer     string
	audience   string
	ttl        time.Duration
	refreshTTL time.Duration
	rdb        *redis.Client
	now        func() time.Time
}

// New rejects missing signing keys instead of silently using a shared default.
func New(conf *viper.Viper, rdb *redis.Client) (*Manager, error) {
	secret := conf.GetString("auth.jwt.secret")
	if len(strings.TrimSpace(secret)) < 32 {
		return nil, errors.New("auth.jwt.secret / JWT_SECRET must contain at least 32 bytes")
	}
	issuer := strings.TrimSpace(conf.GetString("auth.jwt.issuer"))
	if issuer == "" {
		issuer = "lifemall"
	}
	audience := strings.TrimSpace(conf.GetString("auth.jwt.audience"))
	if audience == "" {
		audience = "lifemall-web"
	}
	ttl := 30 * time.Minute
	if conf.IsSet("auth.jwt.access_ttl") {
		ttl = conf.GetDuration("auth.jwt.access_ttl")
	}
	if ttl < time.Second {
		return nil, errors.New("auth.jwt.access_ttl must be at least 1s")
	}
	refreshTTL := 7 * 24 * time.Hour
	if conf.IsSet("auth.jwt.refresh_ttl") {
		refreshTTL = conf.GetDuration("auth.jwt.refresh_ttl")
	}
	if refreshTTL < ttl {
		return nil, errors.New("auth.jwt.refresh_ttl must be at least access_ttl")
	}
	if rdb == nil {
		return nil, errors.New("JWT logout revocation requires Redis")
	}
	return &Manager{
		secret: []byte(secret), issuer: issuer, audience: audience,
		ttl: ttl, refreshTTL: refreshTTL, rdb: rdb, now: time.Now,
	}, nil
}

func (m *Manager) Issue(user *v1.SimpleUser) (string, error) {
	return m.issue(user, "", m.now().Add(m.ttl))
}

func (m *Manager) issue(user *v1.SimpleUser, sessionID string, expires time.Time) (string, error) {
	if user == nil || user.ID == nil || *user.ID == 0 {
		return "", errors.New("cannot issue JWT without a user ID")
	}
	var randomID [16]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		return "", fmt.Errorf("generate JWT ID: %w", err)
	}
	now := m.now().UTC().Truncate(time.Second)
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: m.issuer, Subject: strconv.FormatUint(*user.ID, 10),
			Audience: jwt.ClaimStrings{m.audience}, ID: hex.EncodeToString(randomID[:]),
			IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
		SessionID: sessionID,
		NickName:  user.NickName, Icon: user.Icon,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Parse verifies the algorithm, signature and registered claims before any use.
func (m *Manager) Parse(raw string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(_ *jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer), jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(m.now))
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	userID, err := strconv.ParseUint(claims.Subject, 10, 64)
	if err != nil || userID == 0 || claims.ID == "" || claims.IssuedAt == nil ||
		claims.NotBefore == nil || !claims.ExpiresAt.After(claims.IssuedAt.Time) {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

func (m *Manager) Authenticate(ctx context.Context, raw string) (*v1.SimpleUser, error) {
	claims, err := m.Parse(raw)
	if err != nil {
		return nil, err
	}
	if claims.SessionID != "" {
		active, err := m.rdb.Exists(ctx, sessionKey(claims.SessionID)).Result()
		if err != nil {
			return nil, fmt.Errorf("check JWT session: %w", err)
		}
		if active == 0 {
			return nil, ErrInvalidToken
		}
	} else {
		// Only legacy JWTs without a refresh family use the per-jti blacklist.
		revoked, err := m.rdb.Exists(ctx, constants.RedisJWTRevokedKey+claims.ID).Result()
		if err != nil {
			return nil, fmt.Errorf("check JWT revocation: %w", err)
		}
		if revoked != 0 {
			return nil, ErrInvalidToken
		}
	}
	userID, _ := strconv.ParseUint(claims.Subject, 10, 64)
	return &v1.SimpleUser{ID: &userID, NickName: claims.NickName, Icon: claims.Icon}, nil
}

// Revoke deletes the refresh family, or blacklists a legacy JWT until expiry.
// Expired access tokens require RevokeRefresh to revoke their family.
func (m *Manager) Revoke(ctx context.Context, raw string) error {
	claims, err := m.Parse(raw)
	if errors.Is(err, ErrInvalidToken) {
		return nil // Expired, old UUID or malformed tokens cannot authenticate anyway.
	}
	if err != nil {
		return err
	}
	remaining := claims.ExpiresAt.Sub(m.now())
	if remaining <= 0 {
		return nil
	}
	if claims.SessionID != "" {
		return m.rdb.Del(ctx, sessionKey(claims.SessionID)).Err()
	}
	return m.rdb.Set(ctx, constants.RedisJWTRevokedKey+claims.ID, "1", remaining).Err()
}

// TokenFromHeader accepts the existing bare-token format as well as Bearer.
func TokenFromHeader(header string) string {
	parts := strings.Fields(header)
	if len(parts) == 1 && !strings.EqualFold(parts[0], "Bearer") {
		return parts[0]
	}
	if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		return parts[1]
	}
	return ""
}
