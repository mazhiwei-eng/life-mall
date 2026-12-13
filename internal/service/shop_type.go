package service

import (
	"context"
	"encoding/json"
	"github.com/samber/lo"
	"life-mall/internal/base/cache_client"
	"life-mall/internal/base/constants"
	"life-mall/internal/model"
)

type ShopTypeService interface {
	QueryTypeList(ctx context.Context) ([]*model.ShopType, error)
}

type shopTypeService struct {
	*Service
}

func NewShopTypeService(
	service *Service,
) ShopTypeService {
	return &shopTypeService{
		Service: service,
	}
}

func (s *shopTypeService) QueryTypeList(ctx context.Context) ([]*model.ShopType, error) {
	// 使用 List 结构

	exist, err := s.rdb.Exists(ctx, constants.RedisCacheShopTypeKey).Result()
	if err != nil {
		return nil, err
	}
	if exist == 1 {
		strSlices, err := s.rdb.LRange(ctx, constants.RedisCacheShopTypeKey, 0, -1).Result()
		if err != nil {
			return nil, err
		}
		return lo.Map(strSlices, func(el string, idx int) *model.ShopType {
			var item model.ShopType
			if err := json.Unmarshal([]byte(el), &item); err != nil {
				return &item
			}
			return &item
		}), nil
	}

	list, err := s.query.ShopType.Order(s.query.ShopType.Sort.Asc()).Find()
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return []*model.ShopType{}, nil
	}

	values := make([]any, 0, len(list))
	for _, el := range list {
		bytes, marshalErr := json.Marshal(el)
		if marshalErr != nil {
			return nil, marshalErr
		}
		values = append(values, string(bytes))
	}

	// Atomically replace the list in a single MULTI/EXEC pipeline to avoid duplicate entries under concurrency.
	pipe := s.rdb.TxPipeline()
	pipe.Del(ctx, constants.RedisCacheShopTypeKey)
	pipe.RPush(ctx, constants.RedisCacheShopTypeKey, values...)
	pipe.Expire(ctx, constants.RedisCacheShopTypeKey, cache_client.WithJitterTTL(constants.RedisCacheShopTypeTTL))
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	return list, nil
}
