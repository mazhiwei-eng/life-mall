package config

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

// envBindings 显式绑定生产环境常用环境变量名 -> 配置键映射。
// 这些变量优先级高于配置文件中的值，便于容器化部署注入敏感配置。
var envBindings = map[string]string{
	"auth.jwt.secret":               "JWT_SECRET",
	"auth.jwt.issuer":               "JWT_ISSUER",
	"auth.jwt.audience":             "JWT_AUDIENCE",
	"auth.jwt.access_ttl":           "JWT_ACCESS_TTL",
	"auth.jwt.refresh_ttl":          "JWT_REFRESH_TTL",
	"auth.jwt.cookie_secure":        "JWT_COOKIE_SECURE",
	"storage.oss.endpoint":          "OSS_ENDPOINT",
	"storage.oss.bucket":            "OSS_BUCKET",
	"storage.oss.access_key_id":     "OSS_ACCESS_KEY_ID",
	"storage.oss.access_key_secret": "OSS_ACCESS_KEY_SECRET",
	"storage.oss.base_url":          "OSS_BASE_URL",
	"security.admin_api_key":        "ADMIN_API_KEY",
	"data.db.life_mall.dsn":         "MYSQL_DSN",
	"data.redis.password":           "REDIS_PASSWORD",
	"data.redis.addr":               "REDIS_ADDR",
	"data.rabbitmq.url":             "RABBITMQ_URL",
	"env":                           "APP_ENV",
}

// NewConfig 加载配置文件（路径可由环境变量 APP_CONF 覆盖）。
func NewConfig(p string) *viper.Viper {
	envConf := os.Getenv("APP_CONF")
	if envConf == "" {
		envConf = p
	}
	fmt.Println("load conf file:", envConf)
	return getConfig(envConf)
}

// getConfig 读取 YAML 配置：
//  1. 先对文件内容执行 os.ExpandEnv，支持 YAML 中的 ${VAR} 占位符（缺失时展开为空串）；
//  2. 开启 viper.AutomaticEnv + "." -> "_" 替换，任意配置项均可由环境变量覆盖；
//  3. 对 OSS / MYSQL_DSN / ADMIN_API_KEY 等约定变量名做显式绑定。
func getConfig(path string) *viper.Viper {
	raw, err := os.ReadFile(path)
	if err != nil {
		panic(err)
	}
	expanded := os.ExpandEnv(string(raw))

	conf := viper.New()
	conf.SetConfigType("yaml")
	if err := conf.ReadConfig(bytes.NewReader([]byte(expanded))); err != nil {
		panic(err)
	}

	conf.AutomaticEnv()
	conf.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	for key, envName := range envBindings {
		if err := conf.BindEnv(key, envName); err != nil {
			panic(err)
		}
	}
	return conf
}
