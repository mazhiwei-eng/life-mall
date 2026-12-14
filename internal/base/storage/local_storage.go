package storage

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/viper"
	v1 "life-mall/api/v1"
)

// LocalStorage 本地磁盘对象存储实现（未配置 OSS 时的开发兜底）。
type LocalStorage struct {
	rootDir   string // 本地图片根目录，例如 storage/imgs
	urlPrefix string // 对外 URL 前缀，例如 /imgs（不带结尾斜杠）
}

// NewLocalStorage 构建本地存储，配置项：
//
//	storage.local.dir        默认 "storage/imgs"
//	storage.local.url_prefix 默认 "/imgs"
func NewLocalStorage(conf *viper.Viper) (*LocalStorage, error) {
	rootDir := strings.TrimSpace(conf.GetString("storage.local.dir"))
	if rootDir == "" {
		rootDir = filepath.Join("storage", "imgs")
	}
	urlPrefix := strings.TrimSpace(conf.GetString("storage.local.url_prefix"))
	if urlPrefix == "" {
		urlPrefix = "/imgs"
	}
	urlPrefix = "/" + strings.Trim(urlPrefix, "/")
	if urlPrefix == "/" {
		urlPrefix = ""
	}
	if err := os.MkdirAll(rootDir, os.ModePerm); err != nil {
		return nil, err
	}
	return &LocalStorage{rootDir: rootDir, urlPrefix: urlPrefix}, nil
}

// resolveLocalPath 将对象键映射为安全的本地绝对路径（必须限定在 rootDir 内）。
func (s *LocalStorage) resolveLocalPath(key string) (string, error) {
	cleanKey, err := normalizeObjectKey(key)
	if err != nil {
		return "", err
	}
	rootAbs, err := filepath.Abs(s.rootDir)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(cleanKey)))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", v1.ErrIncorrectFilename
	}
	return targetAbs, nil
}

// PutObject 将图片写入本地目录，返回形如 "/imgs/blogs/2026/12/10/xxx.jpg" 的可用路径。
func (s *LocalStorage) PutObject(_ context.Context, objectKey string, reader io.Reader, _ string) (string, error) {
	key, err := normalizeObjectKey(objectKey)
	if err != nil {
		return "", err
	}
	targetPath, err := s.resolveLocalPath(key)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), os.ModePerm); err != nil {
		return "", err
	}
	file, err := os.Create(targetPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	if _, err := io.Copy(file, reader); err != nil {
		_ = os.Remove(targetPath)
		return "", err
	}
	return strings.TrimRight(s.urlPrefix, "/") + "/" + key, nil
}

// DeleteObject 删除 blogs/ 前缀下的本地图片；文件已不存在时视为删除成功（幂等）。
func (s *LocalStorage) DeleteObject(_ context.Context, fileRef string) error {
	key, err := extractObjectKey(fileRef, s.urlPrefix)
	if err != nil {
		return err
	}
	if !isSafeBlogKey(key) {
		return v1.ErrIncorrectFilename
	}
	targetPath, err := s.resolveLocalPath(key)
	if err != nil {
		return err
	}
	info, statErr := os.Stat(targetPath)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return nil
		}
		return statErr
	}
	if info.IsDir() {
		return v1.ErrIncorrectFilename
	}
	if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
