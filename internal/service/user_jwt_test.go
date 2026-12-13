package service

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"

	"life-mall/internal/base/jwtauth"
	"life-mall/internal/model"
)

func TestIssueUserJWTAndLogout(t *testing.T) {
	store := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: store.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = rdb.Close() })
	conf := viper.New()
	conf.Set("auth.jwt.secret", "test-only-secret-with-at-least-32-bytes")
	tokens, err := jwtauth.New(conf, rdb)
	if err != nil {
		t.Fatal(err)
	}
	srv := &userService{Service: &Service{tokens: tokens, rdb: rdb}}
	ctx := context.Background()
	for _, demo := range []bool{false, true} {
		response, err := srv.issueToken(ctx, &model.User{ID: 7}, demo)
		if err != nil {
			t.Fatal(err)
		}
		if response.IsDemo != demo || response.User == nil || *response.User.ID != 7 ||
			response.User.NickName == nil || *response.User.NickName != "user_7" {
			t.Fatal("login response compatibility lost")
		}
		user, err := tokens.Authenticate(ctx, response.Token)
		if err != nil || *user.ID != 7 {
			t.Fatal("issued login JWT cannot authenticate:", err)
		}
		if err := srv.Logout(ctx, response.Token, response.RefreshToken); err != nil {
			t.Fatal(err)
		}
		if _, err := tokens.Authenticate(ctx, response.Token); !errors.Is(err, jwtauth.ErrInvalidToken) {
			t.Fatal("logout did not invalidate JWT:", err)
		}
	}
	if err := srv.Logout(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := srv.Logout(ctx, "old-uuid-token", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.issueToken(ctx, nil, false); err == nil {
		t.Fatal("nil user must not be signed")
	}
}
