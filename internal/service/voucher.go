package service

import (
	"context"
	"fmt"
	"github.com/jinzhu/copier"
	v1 "life-mall/api/v1"
	"life-mall/internal/base/constants"
	"life-mall/internal/model"
	"gorm.io/gorm"
)

type VoucherService interface {
	AddSeckillVoucher(ctx context.Context, req *model.Voucher) error
	AddVoucher(ctx context.Context, req *model.Voucher) error
	QueryVoucherOfShop(ctx context.Context, req *v1.QueryVoucherOfShopReq) ([]*model.Voucher, error)
}

func NewVoucherService(
	service *Service,
) VoucherService {
	return &voucherService{
		Service: service,
	}
}

type voucherService struct {
	*Service
}

func (s *voucherService) AddSeckillVoucher(ctx context.Context, voucher *model.Voucher) error {
	voucher.Type = 1
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 保存优惠券
		if err := tx.Save(voucher).Error; err != nil {
			return err
		}
		// 保存秒杀信息
		var seckillVoucher model.SeckillVoucher
		if err := copier.Copy(&seckillVoucher, voucher); err != nil {
			return err
		}
		seckillVoucher.VoucherID = voucher.ID
		return tx.Save(&seckillVoucher).Error
	})
	if err != nil {
		return err
	}
	// 保存秒杀库存到 redis 中
	key := fmt.Sprintf("%s%d", constants.RedisSeckillStockKey, voucher.ID)
	return s.rdb.Set(ctx, key, voucher.Stock, 0).Err()
}

func (s *voucherService) AddVoucher(_ context.Context, voucher *model.Voucher) error {
	return s.query.Voucher.Save(voucher)
}

func (s *voucherService) QueryVoucherOfShop(ctx context.Context, req *v1.QueryVoucherOfShopReq) ([]*model.Voucher, error) {
	vouchers, err := s.query.Voucher.Where(s.query.Voucher.ShopID.Eq(req.ShopId)).Find()
	if err != nil {
		return nil, err
	}
	for _, v := range vouchers {
		if v.Type == 1 {
			sv, svErr := s.query.SeckillVoucher.Where(s.query.SeckillVoucher.VoucherID.Eq(v.ID)).First()
			if svErr == nil && sv != nil {
				// 显式映射秒杀字段：*time.Time -> time.Time 的指针拷贝交给 copier 容易出歧义，
				// 这里手动赋值保证 stock / beginTime / endTime 一定返回给前端。
				v.Stock = int(sv.Stock)
				if sv.BeginTime != nil {
					v.BeginTime = *sv.BeginTime
				}
				if sv.EndTime != nil {
					v.EndTime = *sv.EndTime
				}
				stockKey := fmt.Sprintf("%s%d", constants.RedisSeckillStockKey, v.ID)
				_ = s.rdb.SetNX(ctx, stockKey, v.Stock, 0).Err()
			}
		}
	}
	return vouchers, nil
}
