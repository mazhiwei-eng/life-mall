package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-redsync/redsync/v4"
	"github.com/redis/go-redis/v9"
	"life-mall/api/v1"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/mq"
	"life-mall/internal/base/redis_worker"
	"life-mall/internal/base/user_holder"
	"life-mall/internal/model"
	"life-mall/pkg/scheduler"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math"
	"strconv"
	"time"
)

const (
	initGateLeaseDuration = 30 * time.Second
	reservedLeaseDuration = 5 * time.Minute
)

var (
	seckillGateScript = redis.NewScript(`
local voucherId = ARGV[1]
local userId = ARGV[2]
local stockKey = 'seckill:stock:' .. voucherId
local orderKey = 'seckill:order:' .. voucherId
local stock = tonumber(redis.call('get', stockKey))
if (not stock or stock <= 0) then
    return 1
end
if redis.call('sismember', orderKey, userId) == 1 then
    return 2
end
redis.call('decr', stockKey)
redis.call('sadd', orderKey, userId)
return 0
`)

	seckillRollbackScript = redis.NewScript(`
local stockKey = 'seckill:stock:' .. ARGV[1]
local orderKey = 'seckill:order:' .. ARGV[1]
if redis.call('sismember', orderKey, ARGV[2]) == 1 then
    redis.call('srem', orderKey, ARGV[2])
    redis.call('incr', stockKey)
    return 1
end
return 0
`)
)

type seckillOrderMessage struct {
	OrderID   int64  `json:"orderId"`
	UserID    uint64 `json:"userId"`
	VoucherID uint64 `json:"voucherId"`
}

type VoucherOrderService interface {
	SeckillVoucher(ctx context.Context, req *v1.SeckillVoucherReq) (int64, error)
	QueryMyOrders(ctx context.Context, current int) ([]*v1.MyVoucherOrderItem, error)
}

type voucherOrderService struct {
	*Service
	redisWorker  redis_worker.RedisWorker
	mqClient     *mq.RabbitMQ
	outboxNotify chan struct{}
}

func NewVoucherOrderService(
	service *Service,
	redisWorker redis_worker.RedisWorker,
	mqClient *mq.RabbitMQ,
	sched *scheduler.Scheduler,
) VoucherOrderService {
	srv := &voucherOrderService{
		Service:      service,
		redisWorker:  redisWorker,
		mqClient:     mqClient,
		outboxNotify: make(chan struct{}, 1),
	}

	if mqClient != nil {
		mqClient.Subscribe(constants.SeckillQueueName, srv.handleOrderMessage)
	}
	if sched != nil {
		// Outbox 投递轮询兜底任务
		sched.Register("seckill-outbox-relay", 2*time.Second, true, srv.RelayPendingOutbox)
		// 预留单租约超时回收与 Redis 资格/库存补偿任务
		sched.Register("seckill-reservation-reaper", 10*time.Second, true, srv.ReclaimExpiredReservations)
		// 监听实时信号加速 Outbox 投递
		sched.Register("seckill-outbox-fast-signal", 500*time.Millisecond, false, func(ctx context.Context) error {
			select {
			case <-srv.outboxNotify:
				return srv.RelayPendingOutbox(ctx)
			default:
				return nil
			}
		})
	}
	return srv
}

// acquireReservation writes or re-activates the DB reservation credential BEFORE running the Redis Lua gate.
func (s *voucherOrderService) acquireReservation(ctx context.Context, orderID int64, userID, voucherID uint64) error {
	now := time.Now()
	expireAt := now.Add(initGateLeaseDuration)

	var existing model.SeckillReservation
	err := s.db.WithContext(ctx).
		Where("user_id = ? AND voucher_id = ?", userID, voucherID).
		First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		res := model.SeckillReservation{
			ID:        orderID,
			UserID:    userID,
			VoucherID: voucherID,
			Status:    model.ReservationStatusInit,
			ExpireAt:  expireAt,
		}
		if createErr := s.db.WithContext(ctx).Create(&res).Error; createErr != nil {
			return v1.ErrNotAllowDoubleBuy
		}
		return nil
	}
	if err != nil {
		return err
	}

	switch existing.Status {
	case model.ReservationStatusConfirmed, model.ReservationStatusReserved:
		return v1.ErrAlreadySeckill
	case model.ReservationStatusInit:
		if existing.ExpireAt.After(now) {
			return v1.ErrNotAllowDoubleBuy
		}
	}

	// Re-activate only if currently FAILED, EXPIRED, or stale INIT
	tx := s.db.WithContext(ctx).Model(&model.SeckillReservation{}).
		Where("user_id = ? AND voucher_id = ? AND status = ?", userID, voucherID, existing.Status).
		Updates(map[string]any{
			"id":          orderID,
			"status":      model.ReservationStatusInit,
			"expire_at":   expireAt,
			"update_time": now,
		})
	if tx.Error != nil {
		return tx.Error
	}
	if tx.RowsAffected == 0 {
		return v1.ErrNotAllowDoubleBuy
	}
	// If we took over an expired INIT row whose prior Redis Lua gate might have succeeded,
	// idempotently roll back any leftover Redis qualification before Stage 2 runs.
	if existing.Status == model.ReservationStatusInit {
		s.rollbackRedisQualification(ctx, voucherID, userID)
	}
	return nil
}

func (s *voucherOrderService) markReservationFailed(ctx context.Context, orderID int64, userID, voucherID uint64) {
	_ = s.db.WithContext(ctx).Model(&model.SeckillReservation{}).
		Where("id = ? AND user_id = ? AND voucher_id = ? AND status = ?", orderID, userID, voucherID, model.ReservationStatusInit).
		Update("status", model.ReservationStatusFailed).Error
}

func (s *voucherOrderService) rollbackRedisQualification(ctx context.Context, voucherID, userID uint64) {
	_, _ = seckillRollbackScript.Run(
		ctx,
		s.rdb,
		[]string{},
		strconv.FormatUint(voucherID, 10),
		strconv.FormatUint(userID, 10),
	).Result()
}

// SeckillVoucher executes the 3-stage flow: 1) DB Reservation -> 2) Redis Lua Gate -> 3) Local Tx (RESERVED + Outbox) -> RabbitMQ.
func (s *voucherOrderService) SeckillVoucher(ctx context.Context, req *v1.SeckillVoucherReq) (int64, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return 0, v1.ErrCanNotGetUser
	}
	userID := *user.ID
	voucherID := req.VoucherID

	// 校验秒杀券是否存在及秒杀时间窗口
	seckillVoucher, err := s.query.SeckillVoucher.Where(s.query.SeckillVoucher.VoucherID.Eq(voucherID)).First()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, v1.ErrInsufficientStock
		}
		return 0, err
	}
	now := time.Now()
	if seckillVoucher.BeginTime != nil && seckillVoucher.BeginTime.After(now) {
		return 0, v1.ErrSeckillNotStart
	}
	if seckillVoucher.EndTime != nil && seckillVoucher.EndTime.Before(now) {
		return 0, v1.ErrSeckillIsEnd
	}

	orderID, err := s.redisWorker.NextId(ctx, "order")
	if err != nil {
		return 0, err
	}

	// 阶段 1：优先写入 DB 预留单（保证后续 Lua 预扣成功必有持久化补偿凭证）
	if err := s.acquireReservation(ctx, orderID, userID, voucherID); err != nil {
		return 0, err
	}

	// 阶段 2：执行 Redis Lua 原子闸门（校验库存与一人一单并原子预扣）
	luaRes, err := seckillGateScript.Run(
		ctx,
		s.rdb,
		[]string{},
		strconv.FormatUint(voucherID, 10),
		strconv.FormatUint(userID, 10),
	).Int64()
	if err != nil {
		// 若网络超时导致状态未知，保留 INIT 预留单交由租约回收任务安全幂等对账回滚
		return 0, err
	}
	if luaRes != 0 {
		s.markReservationFailed(ctx, orderID, userID, voucherID)
		if luaRes == 1 {
			return 0, v1.ErrInsufficientStock
		}
		return 0, v1.ErrNotAllowDoubleBuy
	}

	// 阶段 3：本地事务联动更新预留单租约状态为 RESERVED 并写入 Outbox 本地消息表
	payloadBytes, _ := json.Marshal(seckillOrderMessage{
		OrderID:   orderID,
		UserID:    userID,
		VoucherID: voucherID,
	})
	bizKey := fmt.Sprintf("seckill:order:%d", orderID)
	leaseExpire := time.Now().Add(reservedLeaseDuration)

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		upd := tx.Model(&model.SeckillReservation{}).
			Where("id = ? AND user_id = ? AND voucher_id = ? AND status = ?", orderID, userID, voucherID, model.ReservationStatusInit).
			Updates(map[string]any{
				"status":    model.ReservationStatusReserved,
				"expire_at": leaseExpire,
			})
		if upd.Error != nil {
			return upd.Error
		}
		if upd.RowsAffected == 0 {
			return errors.New("reservation state changed unexpectedly")
		}

		outbox := model.OutboxMessage{
			BizKey:      bizKey,
			Exchange:    constants.SeckillExchangeName,
			RoutingKey:  constants.SeckillRoutingKey,
			Payload:     string(payloadBytes),
			Status:      model.OutboxStatusPending,
			RetryCount:  0,
			NextRetryAt: time.Now(),
		}
		return tx.Create(&outbox).Error
	})
	if txErr != nil {
		// 本地事务失败立即执行快速通道补偿（即使此刻进程崩溃，阶段 1 的 INIT 预留单也会由定时回收任务兜底回补）
		s.rollbackRedisQualification(context.Background(), voucherID, userID)
		s.markReservationFailed(context.Background(), orderID, userID, voucherID)
		return 0, txErr
	}

	select {
	case s.outboxNotify <- struct{}{}:
	default:
	}

	return orderID, nil
}

// QueryMyOrders 查询当前用户的优惠券订单列表（按时间倒序，每页 constants.MaxPageSize 条）。
// 同时合并「已通过 Redis Lua 闸门、但仍处于 RabbitMQ 异步出单中」的 RESERVED 预留单，
// 使用户在秒杀成功后能立刻在「我的订单」看到「排队出单中」记录。
func (s *voucherOrderService) QueryMyOrders(ctx context.Context, current int) ([]*v1.MyVoucherOrderItem, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return nil, v1.ErrCanNotGetUser
	}
	userID := *user.ID
	if current < 1 {
		current = 1
	}
	offset := (current - 1) * constants.MaxPageSize

	orders, _, err := s.query.VoucherOrder.
		Where(s.query.VoucherOrder.UserID.Eq(userID)).
		Order(s.query.VoucherOrder.CreateTime.Desc(), s.query.VoucherOrder.ID.Desc()).
		FindByPage(offset, constants.MaxPageSize)
	if err != nil {
		return nil, err
	}

	// 异步出单中的预留单：状态 RESERVED 且尚未落入 tb_voucher_order
	var reservedList []model.SeckillReservation
	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND status = ?", userID, model.ReservationStatusReserved).
		Order("create_time DESC, id DESC").
		Limit(constants.MaxPageSize).
		Find(&reservedList).Error; err != nil {
		return nil, err
	}

	orderIDSet := make(map[int64]struct{}, len(orders))
	voucherIDs := make([]uint64, 0, len(orders)+len(reservedList))
	for _, order := range orders {
		orderIDSet[order.ID] = struct{}{}
		voucherIDs = append(voucherIDs, order.VoucherID)
	}
	pendingList := make([]model.SeckillReservation, 0, len(reservedList))
	for _, res := range reservedList {
		if _, exists := orderIDSet[res.ID]; exists {
			continue // 已落单，避免重复展示
		}
		pendingList = append(pendingList, res)
		voucherIDs = append(voucherIDs, res.VoucherID)
	}

	// 批量查询优惠券与商户，避免 N+1 查询
	voucherMap := make(map[uint64]*model.Voucher, len(voucherIDs))
	shopIDs := make([]uint64, 0, len(voucherIDs))
	if len(voucherIDs) > 0 {
		vouchers, findErr := s.query.Voucher.Where(s.query.Voucher.ID.In(dedupeUint64(voucherIDs)...)).Find()
		if findErr != nil {
			return nil, findErr
		}
		for _, voucher := range vouchers {
			voucherMap[voucher.ID] = voucher
			if voucher.ShopID != nil {
				shopIDs = append(shopIDs, *voucher.ShopID)
			}
		}
	}
	shopMap := make(map[uint64]*model.Shop, len(shopIDs))
	if len(shopIDs) > 0 {
		shops, shopErr := s.query.Shop.Where(s.query.Shop.ID.In(dedupeUint64(shopIDs)...)).Find()
		if shopErr != nil {
			return nil, shopErr
		}
		for _, shop := range shops {
			shopMap[shop.ID] = shop
		}
	}

	items := make([]*v1.MyVoucherOrderItem, 0, len(pendingList)+len(orders))
	for _, res := range pendingList {
		createdAt := res.CreateTime
		items = append(items, buildMyVoucherOrderItem(
			strconv.FormatInt(res.ID, 10),
			res.VoucherID,
			1,
			1,
			true,
			&createdAt,
			voucherMap,
			shopMap,
		))
	}
	for _, order := range orders {
		payType := uint8(1)
		if order.PayType != nil {
			payType = *order.PayType
		}
		status := uint8(1)
		if order.Status != nil {
			status = *order.Status
		}
		items = append(items, buildMyVoucherOrderItem(
			strconv.FormatInt(order.ID, 10),
			order.VoucherID,
			payType,
			status,
			false,
			order.CreateTime,
			voucherMap,
			shopMap,
		))
	}
	return items, nil
}

func buildMyVoucherOrderItem(
	orderID string,
	voucherID uint64,
	payType uint8,
	status uint8,
	pending bool,
	createTime *time.Time,
	voucherMap map[uint64]*model.Voucher,
	shopMap map[uint64]*model.Shop,
) *v1.MyVoucherOrderItem {
	item := &v1.MyVoucherOrderItem{
		ID:         orderID,
		VoucherID:  voucherID,
		PayType:    payType,
		Status:     status,
		Pending:    pending,
		CreateTime: createTime,
	}
	if voucher, ok := voucherMap[voucherID]; ok && voucher != nil {
		item.VoucherTitle = voucher.Title
		if voucher.SubTitle != nil {
			item.SubTitle = *voucher.SubTitle
		}
		item.PayValue = voucher.PayValue
		item.ActualValue = voucher.ActualValue
		if voucher.ShopID != nil {
			item.ShopID = *voucher.ShopID
		}
	}
	if shop, ok := shopMap[item.ShopID]; ok && shop != nil {
		item.ShopName = shop.Name
	}
	return item
}

// dedupeUint64 保持顺序去重。
func dedupeUint64(values []uint64) []uint64 {
	if len(values) <= 1 {
		return values
	}
	seen := make(map[uint64]struct{}, len(values))
	result := make([]uint64, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// RelayPendingOutbox polls PENDING outbox messages and publishes them to RabbitMQ with Publisher Confirm.
func (s *voucherOrderService) RelayPendingOutbox(ctx context.Context) error {
	if s.mqClient == nil {
		return nil
	}
	now := time.Now()
	var msgs []model.OutboxMessage
	if err := s.db.WithContext(ctx).
		Where("status = ? AND next_retry_at <= ?", model.OutboxStatusPending, now).
		Order("id ASC").
		Limit(100).
		Find(&msgs).Error; err != nil {
		return err
	}
	if len(msgs) == 0 {
		return nil
	}

	for _, msg := range msgs {
		pubErr := s.mqClient.PublishWithConfirm(ctx, msg.Exchange, msg.RoutingKey, msg.BizKey, []byte(msg.Payload))
		if pubErr != nil {
			backoffSec := math.Min(60, math.Pow(2, float64(msg.RetryCount+1)))
			_ = s.db.WithContext(ctx).Model(&model.OutboxMessage{}).
				Where("id = ? AND status = ?", msg.ID, model.OutboxStatusPending).
				Updates(map[string]any{
					"retry_count":   msg.RetryCount + 1,
					"next_retry_at": time.Now().Add(time.Duration(backoffSec) * time.Second),
				}).Error
			continue
		}
		_ = s.db.WithContext(ctx).Model(&model.OutboxMessage{}).
			Where("id = ?", msg.ID).
			Update("status", model.OutboxStatusSent).Error
	}
	return nil
}

// handleOrderMessage consumes RabbitMQ delivery and creates the final voucher order idempotently.
func (s *voucherOrderService) handleOrderMessage(ctx context.Context, body []byte) error {
	var payload seckillOrderMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		s.logger.Error("invalid seckill mq payload", zap.Error(err))
		return nil // permanent malformed message, do not requeue
	}

	lockName := fmt.Sprintf("lock:order:%d", payload.UserID)
	lock := s.rs.NewMutex(lockName)
	if err := lock.TryLock(); err != nil {
		return err // transient lock contention, requeue
	}
	defer func(m *redsync.Mutex) {
		_, _ = m.Unlock()
	}(lock)

	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var res model.SeckillReservation
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("user_id = ? AND voucher_id = ?", payload.UserID, payload.VoucherID).
			First(&res).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		// 若消息对应的是已过期重抢前的旧预留单 ID，幂等忽略防止错认新单
		if res.ID != payload.OrderID {
			return nil
		}
		// 若预留单已被租约回收任务标记为 EXPIRED/FAILED 或已 CONFIRMED，幂等忽略不再落单
		if res.Status == model.ReservationStatusConfirmed ||
			res.Status == model.ReservationStatusExpired ||
			res.Status == model.ReservationStatusFailed {
			return nil
		}

		// 一人一单幂等校验
		var orderCount int64
		if err := tx.Model(&model.VoucherOrder{}).
			Where("user_id = ? AND voucher_id = ?", payload.UserID, payload.VoucherID).
			Count(&orderCount).Error; err != nil {
			return err
		}
		if orderCount > 0 {
			return tx.Model(&model.SeckillReservation{}).
				Where("id = ?", res.ID).
				Update("status", model.ReservationStatusConfirmed).Error
		}

		// 乐观锁扣减 MySQL 秒杀库存
		upd := tx.Model(&model.SeckillVoucher{}).
			Where("voucher_id = ? AND stock > 0", payload.VoucherID).
			Update("stock", gorm.Expr("stock - 1"))
		if upd.Error != nil {
			return upd.Error
		}
		if upd.RowsAffected == 0 {
			_ = tx.Model(&model.SeckillReservation{}).
				Where("id = ?", res.ID).
				Update("status", model.ReservationStatusFailed).Error
			s.rollbackRedisQualification(ctx, payload.VoucherID, payload.UserID)
			return nil
		}

		order := model.VoucherOrder{
			ID:        payload.OrderID,
			UserID:    payload.UserID,
			VoucherID: payload.VoucherID,
		}
		if err := tx.Create(&order).Error; err != nil {
			return err
		}

		return tx.Model(&model.SeckillReservation{}).
			Where("id = ?", res.ID).
			Update("status", model.ReservationStatusConfirmed).Error
	})
}

// ReclaimExpiredReservations scans expired INIT/RESERVED reservations, marks them EXPIRED, and rolls back Redis stock & user qualification.
func (s *voucherOrderService) ReclaimExpiredReservations(ctx context.Context) error {
	now := time.Now()
	var expiredList []model.SeckillReservation
	if err := s.db.WithContext(ctx).
		Where("status IN ? AND expire_at <= ?", []string{model.ReservationStatusInit, model.ReservationStatusReserved}, now).
		Limit(100).
		Find(&expiredList).Error; err != nil {
		return err
	}
	if len(expiredList) == 0 {
		return nil
	}

	reclaimed := 0
	for _, item := range expiredList {
		transitioned := false
		txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var locked model.SeckillReservation
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ?", item.ID).
				First(&locked).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil
				}
				return err
			}
			if (locked.Status != model.ReservationStatusInit && locked.Status != model.ReservationStatusReserved) ||
				locked.ExpireAt.After(time.Now()) {
				return nil
			}
			upd := tx.Model(&model.SeckillReservation{}).
				Where("id = ? AND status = ?", locked.ID, locked.Status).
				Update("status", model.ReservationStatusExpired)
			if upd.Error != nil {
				return upd.Error
			}
			if upd.RowsAffected == 0 {
				return nil
			}
			transitioned = true
			bizKey := fmt.Sprintf("seckill:order:%d", locked.ID)
			return tx.Model(&model.OutboxMessage{}).
				Where("biz_key = ? AND status = ?", bizKey, model.OutboxStatusPending).
				Update("status", model.OutboxStatusFailed).Error
		})
		if txErr != nil || !transitioned {
			continue
		}

		s.rollbackRedisQualification(ctx, item.VoucherID, item.UserID)
		reclaimed++
	}
	if reclaimed > 0 {
		s.logger.Info("reclaimed expired seckill reservations", zap.Int("count", reclaimed))
	}
	return nil
}
