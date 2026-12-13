package storage

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// NewImageStorage 是 Wire 的 Provider，根据 storage.driver 配置返回对应的对象存储实现。
//   - "oss"   -> 阿里云 OSSStorage
//   - "local" -> 本地磁盘 LocalStorage（默认）
func NewImageStorage(conf *viper.Viper) (ImageStorage, error) {
	driver := strings.ToLower(strings.TrimSpace(conf.GetString("storage.driver")))
	if driver == "" {
		driver = "local"
	}
	switch driver {
	case "oss":
		return NewOSSStorage(conf)
	case "local":
		return NewLocalStorage(conf)
	default:
		return nil, fmt.Errorf("不支持的图片存储驱动 storage.driver=%q（仅支持 local / oss）", driver)
	}
}
