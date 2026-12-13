package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeTempConfig(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.yml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func TestGetConfigExpandsEnvPlaceholder(t *testing.T) {
	t.Setenv("TEST_LIFEMALL_MYSQL_DSN", "root:pass@tcp(db:3306)/life_mall?charset=utf8mb4")
	path := writeTempConfig(t, `
env: prod
data:
  db:
    life_mall:
      dsn: "${TEST_LIFEMALL_MYSQL_DSN}"
`)
	conf := getConfig(path)
	want := "root:pass@tcp(db:3306)/life_mall?charset=utf8mb4"
	if got := conf.GetString("data.db.life_mall.dsn"); got != want {
		t.Fatalf("dsn = %q, want %q", got, want)
	}
}

func TestGetConfigEnvOverridesFileValue(t *testing.T) {
	path := writeTempConfig(t, `
env: prod
storage:
  oss:
    bucket: "file-bucket"
security:
  admin_api_key: "file-key"
`)
	// AutomaticEnv + "." -> "_"：任意配置项可由大写环境变量覆盖
	t.Setenv("STORAGE_OSS_BUCKET", "env-bucket")
	// 显式绑定的短变量名同样优先生效
	t.Setenv("ADMIN_API_KEY", "env-admin-key")

	conf := getConfig(path)
	if got := conf.GetString("storage.oss.bucket"); got != "env-bucket" {
		t.Fatalf("bucket = %q, want env-bucket", got)
	}
	if got := conf.GetString("security.admin_api_key"); got != "env-admin-key" {
		t.Fatalf("admin_api_key = %q, want env-admin-key", got)
	}
}

func TestJWTEnvironmentBindings(t *testing.T) {
	path := writeTempConfig(t, "auth:\n  jwt:\n    secret: file-secret\n    access_ttl: 30m\n")
	t.Setenv("JWT_SECRET", "test-signing-key-at-least-32-bytes-long")
	t.Setenv("JWT_ACCESS_TTL", "15m")
	t.Setenv("JWT_REFRESH_TTL", "72h")
	t.Setenv("JWT_COOKIE_SECURE", "false")
	t.Setenv("JWT_ISSUER", "test-issuer")
	t.Setenv("JWT_AUDIENCE", "test-audience")
	conf := getConfig(path)
	if conf.GetString("auth.jwt.secret") != "test-signing-key-at-least-32-bytes-long" ||
		conf.GetString("auth.jwt.access_ttl") != "15m" ||
		conf.GetString("auth.jwt.refresh_ttl") != "72h" || conf.GetBool("auth.jwt.cookie_secure") ||
		conf.GetString("auth.jwt.issuer") != "test-issuer" ||
		conf.GetString("auth.jwt.audience") != "test-audience" {
		t.Fatal("JWT environment overrides were not applied")
	}
}
