package storage

import (
	"context"
	"io"
)

// ImageStorage 定义图片对象存储抽象接口，屏蔽本地磁盘与阿里云 OSS 的差异。
// 生产环境使用 OSS 驱动直传对象存储并返回公网 HTTPS 地址；
// 本地开发使用 local 驱动写入本地目录并返回 /imgs/... 路径。
type ImageStorage interface {
	// PutObject 上传图片，objectKey 形如 "blogs/2026/12/10/<uuid>.jpg"，
	// 返回可直接用于 <img :src> 的公网 URL 或本地可访问路径。
	PutObject(ctx context.Context, objectKey string, reader io.Reader, contentType string) (string, error)
	// DeleteObject 根据前端传入的 URL 或相对路径删除对象（仅允许删除 blogs/ 前缀下的文件）。
	DeleteObject(ctx context.Context, fileRef string) error
}
