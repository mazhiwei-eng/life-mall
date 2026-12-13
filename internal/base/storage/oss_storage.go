package storage

import (
	"context"
	"io"
	"path"
	"strings"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/spf13/viper"
	v1 "life-mall/api/v1"
)

// OSSStorage 阿里云 OSS 对象存储实现。
type OSSStorage struct {
	bucket  *oss.Bucket
	baseURL string
	prefix  string
}

// NewOSSStorage 从配置构建阿里云 OSS 客户端，所有敏感配置均支持环境变量覆盖：
//
//	OSS_ENDPOINT / OSS_BUCKET / OSS_ACCESS_KEY_ID / OSS_ACCESS_KEY_SECRET / OSS_BASE_URL
func NewOSSStorage(conf *viper.Viper) (*OSSStorage, error) {
	endpoint := strings.TrimSpace(conf.GetString("storage.oss.endpoint"))
	scheme := "https"
	if strings.HasPrefix(endpoint, "http://") {
		scheme = "http"
		endpoint = strings.TrimPrefix(endpoint, "http://")
	} else if strings.HasPrefix(endpoint, "https://") {
		endpoint = strings.TrimPrefix(endpoint, "https://")
	}
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")

	bucketName := strings.TrimSpace(conf.GetString("storage.oss.bucket"))
	accessKeyID := strings.TrimSpace(conf.GetString("storage.oss.access_key_id"))
	accessKeySecret := strings.TrimSpace(conf.GetString("storage.oss.access_key_secret"))
	if endpoint == "" || bucketName == "" || accessKeyID == "" || accessKeySecret == "" {
		return nil, v1.ErrStorageNotConfigured
	}

	client, err := oss.New(endpoint, accessKeyID, accessKeySecret)
	if err != nil {
		return nil, err
	}
	bucket, err := client.Bucket(bucketName)
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(strings.TrimSpace(conf.GetString("storage.oss.base_url")), "/")
	if baseURL == "" {
		baseURL = scheme + "://" + bucketName + "." + endpoint
		// oss-cn-hangzhou.aliyuncs.com -> https://bucket.oss-cn-hangzhou.aliyuncs.com
		if !strings.Contains(endpoint, "aliyuncs.com") {
			baseURL = scheme + "://" + endpoint + "/" + bucketName
		}
	}

	prefix := strings.Trim(strings.TrimSpace(conf.GetString("storage.oss.prefix")), "/")
	if prefix == "" {
		prefix = "life-mall"
	}

	return &OSSStorage{
		bucket:  bucket,
		baseURL: baseURL,
		prefix:  prefix,
	}, nil
}

func (s *OSSStorage) objectKey(key string) string {
	if s.prefix == "" {
		return key
	}
	return path.Join(s.prefix, key)
}

// PutObject 上传对象，返回可直接访问的公网 URL。
func (s *OSSStorage) PutObject(_ context.Context, objectKey string, reader io.Reader, contentType string) (string, error) {
	key, err := normalizeObjectKey(objectKey)
	if err != nil {
		return "", err
	}
	fullKey := s.objectKey(key)
	options := make([]oss.Option, 0, 1)
	if contentType != "" {
		options = append(options, oss.ContentType(contentType))
	}
	if err := s.bucket.PutObject(fullKey, reader, options...); err != nil {
		return "", err
	}
	return strings.TrimRight(s.baseURL, "/") + "/" + fullKey, nil
}

// DeleteObject 删除 blogs/ 前缀下的对象；fileRef 允许是完整 URL 或相对路径。
func (s *OSSStorage) DeleteObject(_ context.Context, fileRef string) error {
	key, err := extractObjectKey(fileRef, "/imgs")
	if err != nil {
		return err
	}
	if !isSafeBlogKey(key) {
		return v1.ErrIncorrectFilename
	}
	fullKey := s.objectKey(key)
	allowedPrefix := path.Join(s.prefix, "blogs")
	if s.prefix == "" {
		allowedPrefix = "blogs"
	}
	if !strings.HasPrefix(fullKey, allowedPrefix+"/") {
		return v1.ErrIncorrectFilename
	}
	return s.bucket.DeleteObject(fullKey)
}
