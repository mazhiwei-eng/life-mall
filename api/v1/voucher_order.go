package v1

import "time"

type (
	SeckillVoucherReq struct {
		VoucherID uint64 `uri:"id" binding:"required"`
	}
)

// MyVoucherOrderItem 我的优惠券订单列表项。
// 注意：ID 必须为字符串，防止 Redis 生成的 64 位订单 ID 在 JS 端丢失精度。
type MyVoucherOrderItem struct {
	ID           string     `json:"id"`
	VoucherID    uint64     `json:"voucherId"`
	ShopID       uint64     `json:"shopId"`
	ShopName     string     `json:"shopName"`
	VoucherTitle string     `json:"voucherTitle"`
	SubTitle     string     `json:"subTitle"`
	PayValue     uint64     `json:"payValue"`
	ActualValue  int64      `json:"actualValue"`
	PayType      uint8      `json:"payType"`
	Status       uint8      `json:"status"`
	Pending      bool       `json:"pending"` // true 表示秒杀订单仍在异步出单中（排队出单中）
	CreateTime   *time.Time `json:"createTime"`
}
