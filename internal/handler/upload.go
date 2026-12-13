package handler

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/random"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/storage"
)

const maxImageSize = 5 * 1024 * 1024 // 单文件最大 5MB

var (
	allowedImgExts = map[string]bool{
		"jpg":  true,
		"jpeg": true,
		"png":  true,
		"gif":  true,
		"webp": true,
	}
	// 文件魔数检测结果 -> 规范扩展名
	allowedImgContentTypes = map[string]string{
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/gif":  "gif",
		"image/webp": "webp",
	}
)

type UploadHandler struct {
	*Handler
	store storage.ImageStorage
}

func NewUploadHandler(
	handler *Handler,
	store storage.ImageStorage,
) *UploadHandler {
	return &UploadHandler{
		Handler: handler,
		store:   store,
	}
}

// UploadImage 上传探店笔记图片。
// 依次校验文件大小、扩展名白名单与文件头魔数，通过后交由对象存储驱动落盘/直传，
// 返回值是可直接用于 <img :src> 的完整 OSS URL 或 /imgs/... 本地路径。
func (h *UploadHandler) UploadImage(ctx *gin.Context) {
	image, err := ctx.FormFile("file")
	if err != nil {
		image, err = ctx.FormFile("image")
	}
	if err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, "请选择要上传的图片文件", nil)
		return
	}

	// 1. 文件大小限制：单文件不得超过 5MB
	if image.Size > maxImageSize {
		v1.HandleError(ctx, http.StatusBadRequest, "图片大小不能超过 5MB", nil)
		return
	}

	// 2. 扩展名白名单校验
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(image.Filename), "."))
	if !allowedImgExts[ext] {
		v1.HandleError(ctx, http.StatusBadRequest, "仅支持 jpg/jpeg/png/gif/webp 格式的图片", nil)
		return
	}

	file, err := image.Open()
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, "读取上传文件失败", nil)
		return
	}
	defer func() { _ = file.Close() }()

	// 3. 文件头魔数（MIME）真实校验，防止伪造后缀上传恶意脚本
	head := make([]byte, 512)
	n, readErr := io.ReadFull(file, head)
	if readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF) && !errors.Is(readErr, io.EOF) {
		v1.HandleError(ctx, http.StatusInternalServerError, "读取上传文件失败", nil)
		return
	}
	head = head[:n]
	contentType := http.DetectContentType(head)
	if idx := strings.Index(contentType, ";"); idx >= 0 {
		contentType = strings.TrimSpace(contentType[:idx])
	}
	canonicalExt, ok := allowedImgContentTypes[contentType]
	if !ok {
		v1.HandleError(ctx, http.StatusBadRequest, "文件内容不是有效的图片", nil)
		return
	}

	// 4. 生成对象键：blogs/YYYY/MM/DD/<uuid>.<ext>
	uuid, err := random.UUIdV4()
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, "生成文件名失败", nil)
		return
	}
	objectKey := path.Join("blogs", time.Now().Format("2006/01/02"), uuid+"."+canonicalExt)

	// 5. 上传：魔数头部 + 剩余文件流拼接后交给存储驱动
	reader := io.MultiReader(bytes.NewReader(head), file)
	fileURL, err := h.store.PutObject(ctx.Request.Context(), objectKey, reader, contentType)
	if err != nil {
		h.logger.Error("图片上传失败", zap.String("objectKey", objectKey), zap.Error(err))
		v1.HandleError(ctx, http.StatusInternalServerError, fmt.Sprintf("图片上传失败：%v", err), nil)
		return
	}

	h.logger.Debug("图片上传成功", zap.String("objectKey", objectKey), zap.String("url", fileURL))
	v1.HandleSuccess(ctx, fileURL)
}

// DeleteBlogImg 删除尚未发布笔记中的图片（仅允许删除 blogs/ 前缀下的对象）。
// 兼容 GET /upload/blog/delete?name=<fileURL> 与 DELETE /upload/blog?name=<fileURL>。
func (h *UploadHandler) DeleteBlogImg(ctx *gin.Context) {
	var req struct {
		Name string `form:"name" binding:"required"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if err := h.store.DeleteObject(ctx.Request.Context(), req.Name); err != nil {
		if errors.Is(err, v1.ErrIncorrectFilename) {
			v1.HandleError(ctx, http.StatusBadRequest, v1.ErrIncorrectFilename.Error(), nil)
			return
		}
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, nil)
}
