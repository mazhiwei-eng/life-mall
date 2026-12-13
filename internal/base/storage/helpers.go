package storage

import (
	"net/url"
	"path"
	"strings"

	v1 "life-mall/api/v1"
)

// normalizeObjectKey 统一对象键格式：使用正斜杠、去掉前导斜杠，并拒绝路径穿越。
func normalizeObjectKey(objectKey string) (string, error) {
	key := strings.TrimSpace(strings.ReplaceAll(objectKey, "\\", "/"))
	key = strings.TrimLeft(key, "/")
	if key == "" {
		return "", v1.ErrIncorrectFilename
	}
	for _, segment := range strings.Split(key, "/") {
		if segment == ".." {
			return "", v1.ErrIncorrectFilename
		}
	}
	clean := path.Clean(key)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", v1.ErrIncorrectFilename
	}
	return clean, nil
}

// extractObjectKey 从「完整 URL / 带前缀的相对路径 / 裸相对路径」中解析出对象键。
func extractObjectKey(fileRef string, urlPrefix string) (string, error) {
	ref := strings.TrimSpace(fileRef)
	if ref == "" {
		return "", v1.ErrIncorrectFilename
	}
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		u, err := url.Parse(ref)
		if err != nil {
			return "", v1.ErrIncorrectFilename
		}
		ref = u.Path
	}
	ref = strings.ReplaceAll(ref, "\\", "/")
	if urlPrefix != "" && strings.HasPrefix(ref, urlPrefix) {
		ref = strings.TrimPrefix(ref, urlPrefix)
	}
	return normalizeObjectKey(ref)
}

// isSafeBlogKey 校验对象键是否位于 blogs/ 前缀下，防止越权删除其他业务对象。
func isSafeBlogKey(key string) bool {
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if !strings.HasPrefix(key, "blogs/") {
		return false
	}
	for _, segment := range strings.Split(key, "/") {
		if segment == ".." {
			return false
		}
	}
	return true
}
