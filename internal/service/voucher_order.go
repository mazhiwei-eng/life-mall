package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/mq"
	"life-mall/internal/base/redis_worker"
	"life-mall/internal/base/user_holder"
	"life-mall/internal/model"
	"life-mall/pkg/scheduler"
)

const (
	seckillMetaCacheTTL   = 30 * time.Second
	seckillPendingViewTTL = 2 * time.Minute
)

var (
	errDuplicateSeckillOrder = errors.New("duplicate seckill voucher order")
	errDBStockExhausted      = errors.New("seckill voucher stock exhausted in db")

	// seckillGateScript 秒杀原子闸门脚本（KEYS 显式传参，配合 Hash Tag 兼容 Redis Cluster）。
	// KEYS[1]: seckill:stock:{voucherId}
	// KEYS[2]: seckill:order:{voucherId}
	// ARGV[1]: userId
	// 返回值: 0 成功预扣 | 1 库存不足 | 2 重复下单（一人一单）
	seckillGateScript = redis.NewScript(`
local stock = tonumber(redis.call('GET', KEYS[1]))
if (not stock or stock <= 0) then
    return 1
end
if redis.call('SISMEMBER', KEYS[2], ARGV[1]) == 1 then
    return 2
end
redis.call('DECR', KEYS[1])
redis.call('SADD', KEYS[2], ARGV[1])
return 0
`)

	// seckillRollbackScript 天然幂等的秒杀补偿回滚脚本：仅当用户在已购集合中时移除资格并回补库存。
	// KEYS[1]: seckill:stock:{voucherId}
	// KEYS[2]: seckill:order:{voucherId}
	// ARGV[1]: userId
	seckillRollbackScript = redis.NewScript(`
if redis.call('SISMEMBER', KEYS[2], ARGV[1]) == 1 then
    redis.call('SREM', KEYS[2], ARGV[1])
    redis.call('INCR', KEYS[1])
    return 1
end
return 0
`)

	// seckillExhaustedCleanupScript 当 MySQL 兜底扣库存发现已真正售罄时，移除该用户占位并将 Redis 库存校准归 0（绝不 INCR 防止死循环）。
	// KEYS[1]: seckill:stock:{voucherId}
	// KEYS[2]: seckill:order:{voucherId}
	// ARGV[1]: userId
	seckillExhaustedCleanupScript = redis.NewScript(`
redis.call('SREM', KEYS[2], ARGV[1])
redis.call('SET', KEYS[1], 0)
return 1
`)
)

type seckillMQPublisher interface {
	PublishWithConfirm(ctx context.Context, exchange, routingKey, messageID string, body []byte) error
}

type seckillOrderMessage struct {
	OrderID   int64  `json:"orderId"`
	UserID    uint64 `json:"userId"`
	VoucherID uint64 `json:"voucherId"`
}

type pendingOrderRecord struct {
	OrderID    int64     `json:"orderId"`
	VoucherID  uint64    `json:"voucherId"`
	CreateTime time.Time `json:"createTime"`
}

type seckillMetaEntry struct {
	beginTime *time.Time
	endTime   *time.Time
	expireAt  time.Time
}

type VoucherOrderService interface {
	SeckillVoucher(ctx context.Context, req *v1.SeckillVoucherReq) (int64, error)
	QueryMyOrders(ctx context.Context, current int) ([]*v1.MyVoucherOrderItem, error)
}

type voucherOrderService struct {
	*Service
	redisWorker redis_worker.RedisWorker
	publisher   seckillMQPublisher
	metaCache   sync.Map // map[uint64]seckillMetaEntry
	metaGroup   singleflight.Group
}

func NewVoucherOrderService(
	service *Service,
	redisWorker redis_worker.RedisWorker,
	mqClient *mq.RabbitMQ,
	_ *scheduler.Scheduler,
) VoucherOrderService {
	srv := &voucherOrderService{
		Service:     service,
		redisWorker: redisWorker,
	}
	if mqClient != nil {
		srv.publisher = mqClient
		mqClient.Subscribe(constants.SeckillQueueName, srv.handleOrderMessage)
	}
	return srv
}

// getSeckillMeta 通过进程内短 TTL 缓存 + singleflight 获取秒杀活动时间窗口，避免同步链路高频查库。
func (s *voucherOrderService) getSeckillMeta(ctx context.Context, voucherID uint64) (*seckillMetaEntry, error) {
	now := time.Now()
	if raw, ok := s.metaCache.Load(voucherID); ok {
		entry := raw.(seckillMetaEntry)
		if entry.expireAt.After(now) {
			return &entry, nil
		}
	}

	val, err, _ := s.metaGroup.Do(strconv.FormatUint(voucherID, 10), func() (any, error) {
		sv, dbErr := s.query.SeckillVoucher.Where(s.query.SeckillVoucher.VoucherID.Eq(voucherID)).First()
		if dbErr != nil {
			if errors.Is(dbErr, gorm.ErrRecordNotFound) {
				return nil, v1.ErrInsufficientStock
			}
			return nil, dbErr
		}
		// 首次加载元数据时顺带 SetNX 兜底预热 Redis 库存，避免未浏览商铺页直接秒杀时无库存 Key
		_ = s.rdb.SetNX(ctx, constants.SeckillStockKey(voucherID), sv.Stock, 0).Err()

		entry := seckillMetaEntry{
			beginTime: sv.BeginTime,
			endTime:   sv.EndTime,
			expireAt:  time.Now().Add(seckillMetaCacheTTL),
		}
		s.metaCache.Store(voucherID, entry)
		return &entry, nil
	})
	if err != nil {
		return nil, err
	}
	return val.(*seckillMetaEntry), nil
}

func (s *voucherOrderService) rollbackRedisQualification(ctx context.Context, voucherID, userID uint64) {
	_, _ = seckillRollbackScript.Run(
		ctx,
		s.rdb,
		[]string{constants.SeckillStockKey(voucherID), constants.SeckillOrderKey(voucherID)},
		strconv.FormatUint(userID, 10),
	).Result()
}

func (s *voucherOrderService) cleanupRedisOnStockExhausted(ctx context.Context, voucherID, userID uint64) {
	_, _ = seckillExhaustedCleanupScript.Run(
		ctx,
		s.rdb,
		[]string{constants.SeckillStockKey(voucherID), constants.SeckillOrderKey(voucherID)},
		strconv.FormatUint(userID, 10),
	).Result()
}

func (s *voucherOrderService) savePendingOrderView(ctx context.Context, userID, voucherID uint64, orderID int64) {
	key := constants.RedisSeckillPendingKey + strconv.FormatUint(userID, 10)
	b, err := json.Marshal(pendingOrderRecord{
		OrderID:    orderID,
		VoucherID:  voucherID,
		CreateTime: time.Now(),
	})
	if err != nil {
		return
	}
	pipe := s.rdb.Pipeline()
	pipe.HSet(ctx, key, strconv.FormatInt(orderID, 10), string(b))
	pipe.Expire(ctx, key, seckillPendingViewTTL)
	_, _ = pipe.Exec(ctx)
}

func (s *voucherOrderService) clearPendingOrderView(ctx context.Context, userID uint64, orderID int64) {
	key := constants.RedisSeckillPendingKey + strconv.FormatUint(userID, 10)
	_ = s.rdb.HDel(ctx, key, strconv.FormatInt(orderID, 10)).Err()
}

// SeckillVoucher 执行高并发异步秒杀主流程（同步链路 0 DB 写）：
// 1. 本地缓存校验秒杀时间窗口 -> 2. Redis Lua 原子预扣库存与一人一单 -> 3. RabbitMQ(Confirm) 异步投递（失败立即幂等回滚）。
func (s *voucherOrderService) SeckillVoucher(ctx context.Context, req *v1.SeckillVoucherReq) (int64, error) {
	user := user_holder.GetUser(ctx)
	if user == nil || user.ID == nil {
		return 0, v1.ErrCanNotGetUser
	}
	userID := *user.ID
	voucherID := req.VoucherID

	// 1. 校验秒杀券是否存在及秒杀时间窗口（短 TTL 本地缓存 + singleflight）
	meta, err := s.getSeckillMeta(ctx, voucherID)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	if meta.beginTime != nil && meta.beginTime.After(now) {
		return 0, v1.ErrSeckillNotStart
	}
	if meta.endTime != nil && meta.endTime.Before(now) {
		return 0, v1.ErrSeckillIsEnd
	}

	// 2. 执行 Redis Lua 原子闸门（校验库存与一人一单并原子预扣）
	luaRes, err := seckillGateScript.Run(
		ctx,
		s.rdb,
		[]string{constants.SeckillStockKey(voucherID), constants.SeckillOrderKey(voucherID)},
		strconv.FormatUint(userID, 10),
	).Int64()
	if err != nil {
		return 0, err
	}
	if luaRes == 1 {
		return 0, v1.ErrInsufficientStock
	}
	if luaRes == 2 {
		return 0, v1.ErrNotAllowDoubleBuy
	}

	// 3. 生成全局唯一订单 ID（失败则立刻幂等回滚 Redis 资格与库存）
	orderID, err := s.redisWorker.NextId(ctx, "order")
	if err != nil {
		s.rollbackRedisQualification(context.Background(), voucherID, userID)
		return 0, err
	}

	// 4. 通过 RabbitMQ（持久化 + Publisher Confirm）异步投递落单消息；投递失败立刻幂等回滚补偿
	if s.publisher == nil {
		s.rollbackRedisQualification(context.Background(), voucherID, userID)
		return 0, errors.New("seckill mq publisher is not initialized")
	}
	payloadBytes, err := json.Marshal(seckillOrderMessage{
		OrderID:   orderID,
		UserID:    userID,
		VoucherID: voucherID,
	})
	if err != nil {
		s.rollbackRedisQualification(context.Background(), voucherID, userID)
		return 0, err
	}
	bizKey := fmt.Sprintf("seckill:order:%d", orderID)
	if pubErr := s.publisher.PublishWithConfirm(ctx, constants.SeckillExchangeName, constants.SeckillRoutingKey, bizKey, payloadBytes); pubErr != nil {
		s.rollbackRedisQualification(context.Background(), voucherID, userID)
		return 0, pubErr
	}

	// 记录短 TTL 待出单视图，确保用户秒杀成功后在「我的订单」立刻看到「排队出单中」
	s.savePendingOrderView(ctx, userID, voucherID, orderID)

	return orderID, nil
}

// handleOrderMessage 消费 RabbitMQ 订单消息（配合手动 Ack），依靠 MySQL 唯一索引与 stock > 0 乐观锁实现幂等建单与超卖兜底。
func (s *voucherOrderService) handleOrderMessage(ctx context.Context, body []byte) error {
	var payload seckillOrderMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		if s.logger != nil {
			s.logger.Error("invalid seckill mq payload", zap.Error(err))
		}
		return nil // 脏消息不再重入队
	}

	txErr := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 先写入订单表：依托 (user_id, voucher_id) 物理唯一索引实现一人一单与重复消费幂等拦截
		order := model.VoucherOrder{
			ID:        payload.OrderID,
			UserID:    payload.UserID,
			VoucherID: payload.VoucherID,
		}
		if err := tx.Create(&order).Error; err != nil {
			if isDuplicateKeyErr(err) {
				return errDuplicateSeckillOrder
			}
			return err
		}

		// 2. 条件乐观锁扣减 MySQL 秒杀库存，作为绝不超卖的最终底线
		upd := tx.Model(&model.SeckillVoucher{}).
			Where("voucher_id = ? AND stock > 0", payload.VoucherID).
			Update("stock", gorm.Expr("stock - 1"))
		if upd.Error != nil {
			return upd.Error
		}
		if upd.RowsAffected == 0 {
			// 返回错误自动回滚上面刚插入的订单，事务外清理用户 Redis 占位并校准库存归 0
			return errDBStockExhausted
		}
		return nil
	})

	switch {
	case txErr == nil:
		s.clearPendingOrderView(context.Background(), payload.UserID, payload.OrderID)
		return nil
	case errors.Is(txErr, errDuplicateSeckillOrder):
		s.clearPendingOrderView(context.Background(), payload.UserID, payload.OrderID)
		return nil
	case errors.Is(txErr, errDBStockExhausted):
		s.clearPendingOrderView(context.Background(), payload.UserID, payload.OrderID)
		s.cleanupRedisOnStockExhausted(context.Background(), payload.VoucherID, payload.UserID)
		return nil
	default:
		// 临时数据库异常返回 error，由 RabbitMQ 手动 Nack 重新入队重试
		return txErr
	}
}

func isDuplicateKeyErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var mysqlErr *mysqlDriver.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate entry") || strings.Contains(msg, "UNIQUE constraint failed")
}

// QueryMyOrders 查询当前用户的优惠券订单列表（按时间倒序，每页 constants.MaxPageSize 条）。
// 同时合并 Redis 中处于「RabbitMQ 异步出单中」的待落库订单视图，保证下单后立即可见。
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

	orderIDSet := make(map[int64]struct{}, len(orders))
	voucherIDs := make([]uint64, 0, len(orders)+4)
	for _, order := range orders {
		orderIDSet[order.ID] = struct{}{}
		voucherIDs = append(voucherIDs, order.VoucherID)
	}

	// 读取尚未落库的异步排队中订单视图（仅第 1 页置顶展示）
	var pendingList []pendingOrderRecord
	if current == 1 && s.rdb != nil {
		pendingKey := constants.RedisSeckillPendingKey + strconv.FormatUint(userID, 10)
		if rawMap, hErr := s.rdb.HGetAll(ctx, pendingKey).Result(); hErr == nil {
			for _, rawVal := range rawMap {
				var rec pendingOrderRecord
				if uErr := json.Unmarshal([]byte(rawVal), &rec); uErr != nil {
					continue
				}
				if _, exists := orderIDSet[rec.OrderID]; exists {
					// 已落库则顺手清理缓存视图，避免重复展示
					s.clearPendingOrderView(ctx, userID, rec.OrderID)
					continue
				}
				pendingList = append(pendingList, rec)
				voucherIDs = append(voucherIDs, rec.VoucherID)
			}
		}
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
	for _, rec := range pendingList {
		createdAt := rec.CreateTime
		items = append(items, buildMyVoucherOrderItem(
			strconv.FormatInt(rec.OrderID, 10),
			rec.VoucherID,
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
