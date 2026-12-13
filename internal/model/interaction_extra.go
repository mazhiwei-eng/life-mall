package model

import "time"

const (
	TableNameBlogLike           = "tb_blog_like"
	TableNameBlogCollect        = "tb_blog_collect"
	TableNameSeckillReservation = "tb_seckill_reservation"
	TableNameOutboxMessage      = "tb_outbox_message"
)

// BlogLike stores the ground-truth user like relation for reconciliation.
type BlogLike struct {
	ID         uint64    `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	BlogID     uint64    `gorm:"column:blog_id;not null;uniqueIndex:uk_blog_user_like,priority:1;index:idx_blog_like_blog" json:"blogId"`
	UserID     uint64    `gorm:"column:user_id;not null;uniqueIndex:uk_blog_user_like,priority:2" json:"userId"`
	CreateTime time.Time `gorm:"column:create_time;not null;autoCreateTime" json:"createTime"`
}

func (*BlogLike) TableName() string { return TableNameBlogLike }

// BlogCollect stores the ground-truth user collect/bookmark relation for reconciliation.
type BlogCollect struct {
	ID         uint64    `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	BlogID     uint64    `gorm:"column:blog_id;not null;uniqueIndex:uk_blog_user_collect,priority:1;index:idx_blog_collect_blog" json:"blogId"`
	UserID     uint64    `gorm:"column:user_id;not null;uniqueIndex:uk_blog_user_collect,priority:2" json:"userId"`
	CreateTime time.Time `gorm:"column:create_time;not null;autoCreateTime" json:"createTime"`
}

func (*BlogCollect) TableName() string { return TableNameBlogCollect }

const (
	ReservationStatusInit      = "INIT"
	ReservationStatusReserved  = "RESERVED"
	ReservationStatusConfirmed = "CONFIRMED"
	ReservationStatusFailed    = "FAILED"
	ReservationStatusExpired   = "EXPIRED"
)

// SeckillReservation is the DB reservation credential written before executing the Redis Lua gate.
type SeckillReservation struct {
	ID         int64     `gorm:"column:id;primaryKey;autoIncrement:false;comment:预留订单ID" json:"id"`
	UserID     uint64    `gorm:"column:user_id;not null;uniqueIndex:uk_res_user_voucher,priority:1" json:"userId"`
	VoucherID  uint64    `gorm:"column:voucher_id;not null;uniqueIndex:uk_res_user_voucher,priority:2" json:"voucherId"`
	Status     string    `gorm:"column:status;type:varchar(20);not null;index:idx_res_status_expire,priority:1" json:"status"`
	ExpireAt   time.Time `gorm:"column:expire_at;not null;index:idx_res_status_expire,priority:2" json:"expireAt"`
	CreateTime time.Time `gorm:"column:create_time;not null;autoCreateTime" json:"createTime"`
	UpdateTime time.Time `gorm:"column:update_time;not null;autoUpdateTime" json:"updateTime"`
}

func (*SeckillReservation) TableName() string { return TableNameSeckillReservation }

const (
	OutboxStatusPending = "PENDING"
	OutboxStatusSent    = "SENT"
	OutboxStatusFailed  = "FAILED"
)

// OutboxMessage implements the Transactional Outbox table for reliable MQ delivery.
type OutboxMessage struct {
	ID          uint64    `gorm:"column:id;primaryKey;autoIncrement:true" json:"id"`
	BizKey      string    `gorm:"column:biz_key;type:varchar(64);not null;uniqueIndex:uk_outbox_biz_key" json:"bizKey"`
	Exchange    string    `gorm:"column:exchange;type:varchar(128);not null" json:"exchange"`
	RoutingKey  string    `gorm:"column:routing_key;type:varchar(128);not null" json:"routingKey"`
	Payload     string    `gorm:"column:payload;type:text;not null" json:"payload"`
	Status      string    `gorm:"column:status;type:varchar(20);not null;index:idx_outbox_status_retry,priority:1" json:"status"`
	RetryCount  int       `gorm:"column:retry_count;not null;default:0" json:"retryCount"`
	NextRetryAt time.Time `gorm:"column:next_retry_at;not null;index:idx_outbox_status_retry,priority:2" json:"nextRetryAt"`
	CreateTime  time.Time `gorm:"column:create_time;not null;autoCreateTime" json:"createTime"`
	UpdateTime  time.Time `gorm:"column:update_time;not null;autoUpdateTime" json:"updateTime"`
}

func (*OutboxMessage) TableName() string { return TableNameOutboxMessage }
