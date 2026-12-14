package service

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	v1 "life-mall/api/v1"
	"life-mall/internal/base/constants"
	"life-mall/internal/base/user_holder"
)

type stubRedisWorker struct {
	seq atomic.Int64
}

func (w *stubRedisWorker) NextId(_ context.Context, _ string) (int64, error) {
	return w.seq.Add(1), nil
}

type stubMQPublisher struct {
	mu       sync.Mutex
	failNext bool
	failErr  error
	messages []seckillOrderMessage
}

func (p *stubMQPublisher) PublishWithConfirm(_ context.Context, _, _, _ string, body []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failNext {
		p.failNext = false
		if p.failErr != nil {
			return p.failErr
		}
		return errors.New("mq publish confirm failed")
	}
	var msg seckillOrderMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return err
	}
	p.messages = append(p.messages, msg)
	return nil
}

func newTestSeckillService(t *testing.T, voucherID uint64, stock int, begin, end time.Time) (*voucherOrderService, *miniredis.Miniredis, *stubMQPublisher) {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	require.NoError(t, rdb.Set(context.Background(), constants.SeckillStockKey(voucherID), stock, 0).Err())

	pub := &stubMQPublisher{}
	srv := &voucherOrderService{
		Service:     &Service{rdb: rdb},
		redisWorker: &stubRedisWorker{},
		publisher:   pub,
	}
	srv.metaCache.Store(voucherID, seckillMetaEntry{
		beginTime: &begin,
		endTime:   &end,
		expireAt:  time.Now().Add(time.Minute),
	})
	return srv, mr, pub
}

func ctxWithUser(uid uint64) context.Context {
	id := uid
	return user_holder.WithUser(context.Background(), &v1.SimpleUser{ID: &id})
}

func TestSeckillVoucher_ConcurrencyNoOversellAndOnePerUser(t *testing.T) {
	now := time.Now()
	voucherID := uint64(101)
	srv, _, pub := newTestSeckillService(t, voucherID, 2, now.Add(-time.Hour), now.Add(time.Hour))

	// 同一个用户重复抢：第 1 次成功，第 2 次必须命中一人一单
	order1, err := srv.SeckillVoucher(ctxWithUser(1), &v1.SeckillVoucherReq{VoucherID: voucherID})
	require.NoError(t, err)
	require.Positive(t, order1)

	_, err = srv.SeckillVoucher(ctxWithUser(1), &v1.SeckillVoucherReq{VoucherID: voucherID})
	require.ErrorIs(t, err, v1.ErrNotAllowDoubleBuy)

	// 剩余 1 张库存，20 个不同用户并发抢购，必须严格只有 1 人成功
	var successCount atomic.Int32
	var wg sync.WaitGroup
	for uid := uint64(2); uid <= 21; uid++ {
		wg.Add(1)
		go func(u uint64) {
			defer wg.Done()
			if _, sErr := srv.SeckillVoucher(ctxWithUser(u), &v1.SeckillVoucherReq{VoucherID: voucherID}); sErr == nil {
				successCount.Add(1)
			}
		}(uid)
	}
	wg.Wait()

	require.Equal(t, int32(1), successCount.Load())
	require.Len(t, pub.messages, 2)

	leftStock, err := srv.rdb.Get(context.Background(), constants.SeckillStockKey(voucherID)).Int()
	require.NoError(t, err)
	require.Equal(t, 0, leftStock)
}

func TestSeckillVoucher_PublishFailureIdempotentRollback(t *testing.T) {
	now := time.Now()
	voucherID := uint64(202)
	srv, _, pub := newTestSeckillService(t, voucherID, 1, now.Add(-time.Hour), now.Add(time.Hour))

	// 模拟 RabbitMQ 投递失败，必须立刻回补 Redis 库存与一人一单资格
	pub.failNext = true
	_, err := srv.SeckillVoucher(ctxWithUser(88), &v1.SeckillVoucherReq{VoucherID: voucherID})
	require.Error(t, err)

	leftStock, err := srv.rdb.Get(context.Background(), constants.SeckillStockKey(voucherID)).Int()
	require.NoError(t, err)
	require.Equal(t, 1, leftStock)

	isMember, err := srv.rdb.SIsMember(context.Background(), constants.SeckillOrderKey(voucherID), "88").Result()
	require.NoError(t, err)
	require.False(t, isMember)

	// 多次重复调用回滚脚本必须保持幂等（库存不能多加）
	srv.rollbackRedisQualification(context.Background(), voucherID, 88)
	srv.rollbackRedisQualification(context.Background(), voucherID, 88)
	leftStock, err = srv.rdb.Get(context.Background(), constants.SeckillStockKey(voucherID)).Int()
	require.NoError(t, err)
	require.Equal(t, 1, leftStock)

	// MQ 恢复后，同一用户可重新成功秒杀
	orderID, err := srv.SeckillVoucher(ctxWithUser(88), &v1.SeckillVoucherReq{VoucherID: voucherID})
	require.NoError(t, err)
	require.Positive(t, orderID)
	require.Len(t, pub.messages, 1)
}

func TestSeckillVoucher_TimeWindowAndExhaustedCleanup(t *testing.T) {
	now := time.Now()

	// 未开始
	srvNotStart, _, _ := newTestSeckillService(t, 301, 5, now.Add(time.Hour), now.Add(2*time.Hour))
	_, err := srvNotStart.SeckillVoucher(ctxWithUser(1), &v1.SeckillVoucherReq{VoucherID: 301})
	require.ErrorIs(t, err, v1.ErrSeckillNotStart)

	// 已结束
	srvEnded, _, _ := newTestSeckillService(t, 302, 5, now.Add(-2*time.Hour), now.Add(-time.Hour))
	_, err = srvEnded.SeckillVoucher(ctxWithUser(1), &v1.SeckillVoucherReq{VoucherID: 302})
	require.ErrorIs(t, err, v1.ErrSeckillIsEnd)

	// DB 库存耗尽清理脚本：只清用户占位并把 Redis 库存校准为 0，绝不 INCR
	srvCleanup, _, _ := newTestSeckillService(t, 303, 3, now.Add(-time.Hour), now.Add(time.Hour))
	require.NoError(t, srvCleanup.rdb.SAdd(context.Background(), constants.SeckillOrderKey(303), "77").Err())
	srvCleanup.cleanupRedisOnStockExhausted(context.Background(), 303, 77)

	stockAfter, err := srvCleanup.rdb.Get(context.Background(), constants.SeckillStockKey(303)).Int()
	require.NoError(t, err)
	require.Equal(t, 0, stockAfter)

	isMember, err := srvCleanup.rdb.SIsMember(context.Background(), constants.SeckillOrderKey(303), "77").Result()
	require.NoError(t, err)
	require.False(t, isMember)
}
