package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	v1 "life-mall/api/v1"
	"life-mall/internal/service"
)

type VoucherOrderHandler struct {
	*Handler
	voucherOrderService service.VoucherOrderService
}

func NewVoucherOrderHandler(
	handler *Handler,
	voucherOrderService service.VoucherOrderService,
) *VoucherOrderHandler {
	return &VoucherOrderHandler{
		Handler:             handler,
		voucherOrderService: voucherOrderService,
	}
}

// SeckillVoucher godoc
// @Summary 秒杀下单
// @Description 返回 64 位订单 ID 字符串（避免 JS Number 精度丢失）
// @Tags voucher-order
// @Produce json
// @Security Bearer
// @Param id path uint64 true "秒杀券 ID"
// @Success 200 {object} v1.Response
// @Router /voucher-order/seckill/{id} [post]
func (h *VoucherOrderHandler) SeckillVoucher(ctx *gin.Context) {
	var req v1.SeckillVoucherReq
	if err := ctx.ShouldBindUri(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	orderId, err := h.voucherOrderService.SeckillVoucher(ctx.Request.Context(), &req)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	// 关键：64 位订单 ID 必须以字符串返回，否则 JS 端会丢失精度
	v1.HandleSuccess(ctx, strconv.FormatInt(orderId, 10))
}

// QueryMyOrders godoc
// @Summary 查询我的优惠券订单列表
// @Tags voucher-order
// @Produce json
// @Security Bearer
// @Param current query int false "页码，默认 1"
// @Success 200 {object} v1.Response
// @Router /voucher-order/of/me [get]
func (h *VoucherOrderHandler) QueryMyOrders(ctx *gin.Context) {
	var req struct {
		Current int `form:"current,default=1"`
	}
	if err := ctx.ShouldBindQuery(&req); err != nil {
		v1.HandleError(ctx, http.StatusBadRequest, err.Error(), nil)
		return
	}

	items, err := h.voucherOrderService.QueryMyOrders(ctx.Request.Context(), req.Current)
	if err != nil {
		v1.HandleError(ctx, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	v1.HandleListSuccess(ctx, items, len(items))
}
