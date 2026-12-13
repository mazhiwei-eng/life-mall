package handler

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"

	"life-mall/api/v1"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/service"
)

func NewUserHandler(handler *Handler,
	userService service.UserService,
	conf *viper.Viper,
) *UserHandler {
	return &UserHandler{
		Handler:     handler,
		userService: userService,
		conf:        conf,
	}
}

type UserHandler struct {
	*Handler
	userService service.UserService
	conf        *viper.Viper
}

// handleUserServiceError 将用户模块的领域错误映射为语义化 HTTP 状态码。
func handleUserServiceError(ctx *gin.Context, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, v1.ErrPhoneIsInvalid),
		errors.Is(err, v1.ErrCodeIsInvalid),
		errors.Is(err, v1.ErrPasswordIsInvalid),
		errors.Is(err, v1.ErrSmsNotEnabled),
		errors.Is(err, v1.ErrDemoAccountNotSupported):
		status = http.StatusBadRequest
	case errors.Is(err, v1.ErrDemoLoginDisabled):
		status = http.StatusForbidden
	case errors.Is(err, v1.ErrDemoGuestTooFrequent):
		status = http.StatusTooManyRequests
	}
	v1.HandleError(ctx, status, err.Error(), nil)
}

// SendCode godoc
// @Summary 发送短信验证码并保存验证码
// @Schemes
// @Description
// @Tags user
// @Produce json
// @Param phone query string true "手机号"
// @Success 200 {object} v1.Response
// @Router /user/code [post]
func (h *UserHandler) SendCode(ctx *gin.Context) {
	var req v1.SendCodeReq
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	err := h.userService.SendCode(ctx.Request.Context(), &req)
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	v1.HandleSuccess(ctx, nil)
}

// Login godoc
// @Summary 实现登录功能
// @Schemes
// @Description
// @Tags user
// @Accept json
// @Produce json
// @Param request body v1.LoginReq true "登录请求体"
// @Success 200 {object} v1.LoginResp
// @Router /user/login [post]
func (h *UserHandler) Login(ctx *gin.Context) {
	if !h.checkAuthRequest(ctx) {
		return
	}
	var req v1.LoginReq
	if err := ctx.ShouldBind(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	data, err := h.userService.Login(ctx.Request.Context(), &req)
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	h.writeRefreshCookie(ctx, data)
	v1.HandleSuccess(ctx, data)
}

// DemoLogin godoc
// @Summary 访客体验登录（一键生成体验账号 / 预置达人账号）
// @Schemes
// @Description
// @Tags user
// @Accept json
// @Produce json
// @Param request body v1.DemoLoginReq true "体验登录请求体"
// @Success 200 {object} v1.LoginResp
// @Router /user/demo-login [post]
func (h *UserHandler) DemoLogin(ctx *gin.Context) {
	if !h.checkAuthRequest(ctx) {
		return
	}
	var req v1.DemoLoginReq
	if err := ctx.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	data, err := h.userService.DemoLogin(ctx.Request.Context(), &req, ctx.ClientIP())
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	h.writeRefreshCookie(ctx, data)
	v1.HandleSuccess(ctx, data)
}

// Me godoc
// @Summary 获取当前登录的用户并返回
// @Schemes
// @Description
// @Tags user
// @Produce json
// @Security Bearer
// @Success 200 {object} v1.MeResp
// @Router /user/me [get]
func (h *UserHandler) Me(ctx *gin.Context) {
	user, err := h.userService.Me(ctx.Request.Context())
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	v1.HandleSuccess(ctx, user)
}

// QueryUserByID godoc
// @Summary 根据用户ID查询用户简要信息
// @Schemes
// @Description
// @Tags user
// @Produce json
// @Security Bearer
// @Param id path uint64 true "用户ID"
// @Success 200 {object} v1.MeResp
// @Router /user/{id} [get]
func (h *UserHandler) QueryUserByID(ctx *gin.Context) {
	var req struct {
		UserID uint64 `uri:"id" binding:"required"`
	}
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	user, err := h.userService.QueryUserByID(ctx.Request.Context(), req.UserID)
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	v1.HandleSuccess(ctx, user)
}

// Sign godoc
// @Summary 签到
// @Schemes
// @Description
// @Tags user
// @Produce json
// @Security Bearer
// @Success 200 {object} v1.Response
// @Router /user/sign [post]
func (h *UserHandler) Sign(ctx *gin.Context) {
	err := h.userService.Sign(ctx.Request.Context())
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	v1.HandleSuccess(ctx, nil)
}

// SignCount godoc
// @Summary 签到统计
// @Schemes
// @Description
// @Tags user
// @Produce json
// @Security Bearer
// @Success 200 {object} v1.Response
// @Router /user/sign/count [get]
func (h *UserHandler) SignCount(ctx *gin.Context) {
	count, err := h.userService.SignCount(ctx.Request.Context())
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	v1.HandleSuccess(ctx, count)
}

func (h *UserHandler) QueryUserInfoByID(ctx *gin.Context) {
	var req struct {
		UserID uint64 `uri:"id" binding:"required"`
	}
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}
	info, err := h.userService.QueryUserInfoByID(ctx.Request.Context(), req.UserID)
	if err != nil {
		handleUserServiceError(ctx, err)
		return
	}
	v1.HandleSuccess(ctx, info)
}

func (h *UserHandler) Logout(ctx *gin.Context) {
	if !h.checkAuthRequest(ctx) {
		return
	}
	token := jwtauth.TokenFromHeader(ctx.GetHeader("Authorization"))
	refresh, _ := ctx.Cookie(refreshCookieName)
	if err := h.userService.Logout(ctx.Request.Context(), token, refresh); err != nil {
		v1.HandleError(ctx, http.StatusServiceUnavailable, "退出登录暂不可用，请稍后重试", nil)
		return
	}
	h.clearRefreshCookie(ctx)
	v1.HandleSuccess(ctx, nil)
}

// Refresh godoc
// @Summary 使用 HttpOnly Cookie 刷新访问令牌并轮换刷新凭证
// @Tags user
// @Produce json
// @Param X-Requested-With header string true "XMLHttpRequest"
// @Success 200 {object} v1.LoginResp
// @Failure 401 {object} v1.Response
// @Router /user/refresh [post]
func (h *UserHandler) Refresh(ctx *gin.Context) {
	if !h.checkAuthRequest(ctx) {
		return
	}
	ctx.Header("Cache-Control", "no-store")
	raw, _ := ctx.Cookie(refreshCookieName)
	data, err := h.userService.Refresh(ctx.Request.Context(), raw)
	if errors.Is(err, jwtauth.ErrInvalidRefresh) {
		h.clearRefreshCookie(ctx)
		v1.HandleError(ctx, http.StatusUnauthorized, "登录已过期，请重新登录", nil)
		return
	}
	if err != nil {
		v1.HandleError(ctx, http.StatusServiceUnavailable, "登录刷新暂不可用，请稍后重试", nil)
		return
	}
	h.writeRefreshCookie(ctx, data)
	v1.HandleSuccess(ctx, data)
}
