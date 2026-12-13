package handler

import (
	"github.com/gin-gonic/gin"
	v1 "life-mall/api/v1"
	"life-mall/internal/model"
	"life-mall/internal/service"
	"net/http"
)

type BlogHandler struct {
	*Handler
	blogService service.BlogService
}

func NewBlogHandler(
	handler *Handler,
	blogService service.BlogService,
) *BlogHandler {
	return &BlogHandler{
		Handler:     handler,
		blogService: blogService,
	}
}

// SaveBlog godoc
// @Summary 保存博文
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param blog body model.Blog true "博文信息"
// @Success 200 {object} v1.Response
// @Router /blog/ [post]
func (h *BlogHandler) SaveBlog(ctx *gin.Context) {
	var blog model.Blog
	if err := ctx.ShouldBindJSON(&blog); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}
	id, err := h.blogService.SaveBlog(ctx.Request.Context(), &blog)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, id)
}

// LikeBlog godoc
// @Summary 点赞博文
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param id path uint64 true "博文 FollowUserId"
// @Success 200 {object} v1.Response
// @Router /blog/like/{id} [put]
func (h *BlogHandler) LikeBlog(ctx *gin.Context) {
	var req struct {
		ID uint64 `uri:"id" binding:"required"`
	}
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	if err := h.blogService.LikeBlog(ctx.Request.Context(), req.ID); err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, nil)
}

// CollectBlog godoc
// @Summary 收藏/取消收藏博文
// @Tags blog
// @Produce json
// @Param id path uint64 true "博文 ID"
// @Success 200 {object} v1.Response
// @Router /blog/collect/{id} [put]
func (h *BlogHandler) CollectBlog(ctx *gin.Context) {
	var req struct {
		ID uint64 `uri:"id" binding:"required"`
	}
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if err := h.blogService.CollectBlog(ctx.Request.Context(), req.ID); err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, nil)
}

// QueryMyBlog godoc
// @Summary 查询我的博文
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param current query int true "当前页码"
// @Success 200 {object} v1.QueryMyBlogResp
// @Router /blog/of/me [get]
func (h *BlogHandler) QueryMyBlog(ctx *gin.Context) {
	var req struct {
		Current int `form:"current,default=1"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	records, err := h.blogService.QueryMyBlog(ctx.Request.Context(), req.Current)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleListSuccess(ctx, records, len(records))
}

// QueryHotBlog godoc
// @Summary 查询热门博文
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param current query int true "当前页码"
// @Success 200 {object} v1.QueryHotBlogResp
// @Router /blog/hot [get]
func (h *BlogHandler) QueryHotBlog(ctx *gin.Context) {
	var req struct {
		Current int `form:"current,default=1"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	records, err := h.blogService.QueryHotBlog(ctx.Request.Context(), req.Current)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleListSuccess(ctx, records, len(records))
}

// QueryById godoc
// @Summary 根据 FollowUserId 查询博文
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param id path uint64 true "博文 FollowUserId"
// @Success 200 {object} v1.QueryBlogByIDResp
// @Router /blog/{id} [get]
func (h *BlogHandler) QueryById(ctx *gin.Context) {
	var req struct {
		ID uint64 `uri:"id" binding:"required"`
	}
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	blog, err := h.blogService.QueryBlogById(ctx.Request.Context(), req.ID)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, blog)
}

// QueryBlogLikes godoc
// @Summary 根据博文的点赞信息
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param id path uint64 true "博文 FollowUserId"
// @Success 200 {object} v1.QueryBlogByIDResp
// @Router /blog/likes/{id} [get]
func (h *BlogHandler) QueryBlogLikes(ctx *gin.Context) {
	var req struct {
		ID uint64 `uri:"id" binding:"required"`
	}
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	blog, err := h.blogService.QueryBlogLikes(ctx.Request.Context(), req.ID)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, blog)
}

// QueryBlogByUserID godoc
// @Summary 根据 userID 查询博文
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param id query uint64 true "userID"
// @Success 200 {object} v1.QueryBlogByUserIDResp
// @Router /blog/of/user [get]
func (h *BlogHandler) QueryBlogByUserID(ctx *gin.Context) {
	var req struct {
		ID      uint64 `form:"id" binding:"required"`
		Current int    `form:"current,default=1"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	blogs, err := h.blogService.QueryBlogByUserID(ctx.Request.Context(), req.ID, req.Current)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleListSuccess(ctx, blogs, len(blogs))
}

// QueryBlogOfFollow godoc
// @Summary 查询关注里的 Blog
// @Schemes
// @Description
// @Tags shop
// @Accept json
// @Produce json
// @Param lastID query int true "上一次查询的最小时间戳"
// @Param offset query int true "偏移量"
// @Success 200 {object} v1.QueryBlogByUserIDResp
// @Router /blog/of/follow [get]
func (h *BlogHandler) QueryBlogOfFollow(ctx *gin.Context) {
	var req struct {
		Max      int64  `form:"lastId" binding:"required"`
		Offset   int    `form:"offset,default=0"`
		CursorID uint64 `form:"cursorId,default=0"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	blogs, err := h.blogService.QueryBlogOfFollow(ctx.Request.Context(), req.Max, req.Offset, req.CursorID)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleSuccess(ctx, blogs)
}

// QueryBlogByShopID godoc
// @Summary 查询商户关联的探店笔记列表
// @Schemes
// @Description 公开可读；若请求携带有效 Token，会补充当前用户的点赞/收藏状态
// @Tags blog
// @Produce json
// @Param shopId query int64 true "商户 ID"
// @Param current query int false "页码，默认 1"
// @Success 200 {object} v1.QueryBlogByUserIDResp
// @Router /blog/of/shop [get]
func (h *BlogHandler) QueryBlogByShopID(ctx *gin.Context) {
	var req struct {
		ShopID  int64 `form:"shopId" binding:"required"`
		Current int   `form:"current,default=1"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	blogs, err := h.blogService.QueryBlogByShopID(ctx.Request.Context(), req.ShopID, req.Current)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleListSuccess(ctx, blogs, len(blogs))
}
