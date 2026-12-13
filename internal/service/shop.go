package service

import (
	"context"
	"errors"
	"math"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"life-mall/api/v1"
	"life-mall/internal/base/bloom"
	"life-mall/internal/base/cache_client"
	"life-mall/internal/base/constants"
	"life-mall/internal/model"
	"strconv"
	"strings"
)

const (
	hotShopIDThreshold uint64 = 3

	// ShopSortByDistance 距离优先（默认，Redis GEO 5000m 半径升序）
	ShopSortByDistance = "distance"
	// ShopSortByComments 人气/评论数降序
	ShopSortByComments = "comments"
	// ShopSortByScore 评分降序
	ShopSortByScore = "score"
)

// earthRadiusMeters 地球平均半径（米），用于 Haversine 距离计算
const earthRadiusMeters = 6371000.0

type ShopService interface {
	QueryById(ctx context.Context, req *v1.QueryShopByIDReq) (*model.Shop, error)
	UpdateShop(ctx context.Context, req *model.Shop) error
	QueryShopOfType(ctx context.Context, typeId uint64, current int, sortBy string, x *float64, y *float64) ([]*model.Shop, error)
	QueryShopByName(ctx context.Context, name string, current int) ([]*model.Shop, error)
}

type shopService struct {
	*Service
	cacheClient cache_client.CacheClient[model.Shop]
	bloom       *bloom.Filter
}

func NewShopService(
	service *Service,
	cacheClient cache_client.CacheClient[model.Shop],
	bloomFilter *bloom.Filter,
) ShopService {
	srv := &shopService{
		Service:     service,
		cacheClient: cacheClient,
		bloom:       bloomFilter,
	}
	srv.warmupShopCache(context.Background())
	return srv
}

func (s *shopService) warmupShopCache(ctx context.Context) {
	shops, err := s.query.Shop.Find()
	if err != nil || len(shops) == 0 {
		return
	}
	ids := make([]uint64, 0, len(shops))
	for _, shop := range shops {
		ids = append(ids, shop.ID)
		if shop.ID <= hotShopIDThreshold {
			key := constants.RedisCacheShopKey + strconv.FormatUint(shop.ID, 10)
			_ = s.cacheClient.SetWithLogicExpire(ctx, key, shop, constants.RedisCacheShopTTL)
		}
	}
	_ = s.bloom.AddBatch(ctx, constants.RedisBloomShopKey, ids)
}

func (s *shopService) QueryShopByName(_ context.Context, name string, current int) ([]*model.Shop, error) {
	if current < 1 {
		current = 1
	}
	offset := (current - 1) * constants.MaxPageSize
	q := s.query.Shop.Where()
	if name != "" {
		q = q.Where(s.query.Shop.Name.Like("%" + name + "%"))
	}
	shops, _, err := q.FindByPage(offset, constants.MaxPageSize)
	return shops, err
}

// QueryShopOfType 按商户分类分页查询，支持三种排序方式：
//   - ""/"distance"：距离优先，Redis GEO 5000m 半径升序检索（需同时传 x/y）
//   - "comments"：人气（评论数）降序
//   - "score"：评分降序
//
// 按人气/评分排序时若同时传入经纬度，会在内存中为每条商户计算直线距离（米）供前端展示。
func (s *shopService) QueryShopOfType(ctx context.Context, typeId uint64, current int, sortBy string, x *float64, y *float64) ([]*model.Shop, error) {
	if current < 1 {
		current = 1
	}
	sortBy = strings.ToLower(strings.TrimSpace(sortBy))
	switch sortBy {
	case "", ShopSortByDistance, ShopSortByComments, ShopSortByScore:
	default:
		sortBy = ""
	}

	if sortBy == "" || sortBy == ShopSortByDistance {
		if x == nil || y == nil {
			return s.queryShopByTypePage(typeId, current, "")
		}
		return s.queryShopByGeo(ctx, typeId, current, *x, *y)
	}

	var (
		page []*model.Shop
		err  error
	)
	if sortBy == ShopSortByComments {
		page, err = s.queryShopByTypePage(typeId, current, "comments_desc")
	} else {
		page, err = s.queryShopByTypePage(typeId, current, "score_desc")
	}
	if err != nil {
		return nil, err
	}
	if x != nil && y != nil {
		for _, shop := range page {
			shop.Distance = haversineDistanceMeters(*x, *y, shop.X, shop.Y)
		}
	}
	return page, nil
}

// queryShopByTypePage 普通分页查询（无坐标或按评论/评分排序）。
func (s *shopService) queryShopByTypePage(typeId uint64, current int, order string) ([]*model.Shop, error) {
	offset := (current - 1) * constants.DefaultPageSize
	q := s.query.Shop.Where(s.query.Shop.TypeID.Eq(typeId))
	switch order {
	case "comments_desc":
		q = q.Order(s.query.Shop.Comments.Desc(), s.query.Shop.ID.Desc())
	case "score_desc":
		q = q.Order(s.query.Shop.Score.Desc(), s.query.Shop.Comments.Desc(), s.query.Shop.ID.Desc())
	}
	page, _, err := q.FindByPage(offset, constants.DefaultPageSize)
	return page, err
}

// queryShopByGeo 保持原有 Redis GEO 5000m 半径升序检索逻辑不变。
func (s *shopService) queryShopByGeo(ctx context.Context, typeId uint64, current int, x float64, y float64) ([]*model.Shop, error) {
	from := (current - 1) * constants.DefaultPageSize
	end := current * constants.DefaultPageSize
	key := constants.RedisShopGeoKey + strconv.FormatUint(typeId, 10)

	if exist, err := s.rdb.Exists(ctx, key).Result(); err == nil && exist == 0 {
		if list, dbErr := s.query.Shop.Where(s.query.Shop.TypeID.Eq(typeId)).Find(); dbErr == nil && len(list) > 0 {
			locations := make([]*redis.GeoLocation, 0, len(list))
			for _, shop := range list {
				locations = append(locations, &redis.GeoLocation{
					Name:      strconv.FormatUint(shop.ID, 10),
					Longitude: shop.X,
					Latitude:  shop.Y,
				})
			}
			_ = s.rdb.GeoAdd(ctx, key, locations...).Err()
		}
	}

	results, err := s.rdb.GeoSearchLocation(ctx, key, &redis.GeoSearchLocationQuery{
		GeoSearchQuery: redis.GeoSearchQuery{
			Longitude:  x,
			Latitude:   y,
			Radius:     5000,
			RadiusUnit: "m",
			Sort:       "ASC",
			Count:      end,
		},
		WithCoord: false,
		WithDist:  true,
		WithHash:  false,
	}).Result()
	if errors.Is(err, redis.Nil) || len(results) == 0 {
		return []*model.Shop{}, nil
	} else if err != nil {
		return nil, err
	}

	if len(results) <= from {
		return []*model.Shop{}, nil
	}
	results = results[from:]
	ids := make([]uint64, len(results))
	distanceMap := map[string]float64{}
	for i, r := range results {
		shopIDStr := r.Name
		id, parseErr := strconv.ParseUint(shopIDStr, 10, 64)
		if parseErr != nil {
			return nil, parseErr
		}
		ids[i] = id
		distanceMap[shopIDStr] = r.Dist
	}

	shops, err := s.query.Shop.Where(s.query.Shop.ID.In(ids...)).Order(s.query.Shop.ID.Field(ids...)).Find()
	if err != nil {
		return nil, err
	}
	for _, shop := range shops {
		shop.Distance = distanceMap[strconv.FormatUint(shop.ID, 10)]
	}

	return shops, nil
}

// haversineDistanceMeters 计算两点间球面距离（单位：米）。
// 参数顺序：lng1, lat1, lng2, lat2。
func haversineDistanceMeters(lng1, lat1, lng2, lat2 float64) float64 {
	const degToRad = math.Pi / 180
	dLat := (lat2 - lat1) * degToRad
	dLng := (lng2 - lng1) * degToRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*degToRad)*math.Cos(lat2*degToRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	if a > 1 {
		a = 1
	}
	return 2 * earthRadiusMeters * math.Asin(math.Sqrt(a))
}

func (s *shopService) QueryById(ctx context.Context, req *v1.QueryShopByIDReq) (*model.Shop, error) {
	if req == nil || req.ID == nil {
		return nil, v1.ErrShopNotFound
	}
	id := *req.ID
	// 1. 布隆过滤器拦截非法/不存在商铺 ID（防缓存穿透）
	if exists, err := s.bloom.Contains(ctx, constants.RedisBloomShopKey, id); err == nil && !exists {
		return nil, v1.ErrShopNotFound
	}

	// 2. 热点商铺采用逻辑过期防缓存击穿；普通商铺采用互斥锁重建 + 动态随机 TTL 防雪崩
	var (
		shop *model.Shop
		err  error
	)
	if id <= hotShopIDThreshold {
		shop, err = s.cacheClient.QueryWithLogicalExpire(ctx, constants.RedisCacheShopKey, id, s.query.Shop.GetByID, constants.RedisCacheShopTTL)
	} else {
		shop, err = s.cacheClient.QueryWithMutex(ctx, constants.RedisCacheShopKey, id, s.query.Shop.GetByID, constants.RedisCacheShopTTL)
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, v1.ErrShopNotFound
	}
	return shop, err
}

func (s *shopService) UpdateShop(ctx context.Context, shop *model.Shop) error {
	if shop == nil || shop.ID == 0 {
		return v1.ErrShopNotFound
	}
	// 1. 先更新数据库（旁路缓存模式）
	if _, err := s.query.Shop.Where(s.query.Shop.ID.Eq(shop.ID)).Updates(shop); err != nil {
		return err
	}
	_ = s.bloom.Add(ctx, constants.RedisBloomShopKey, shop.ID)
	if shop.TypeID > 0 && (shop.X != 0 || shop.Y != 0) {
		geoKey := constants.RedisShopGeoKey + strconv.FormatUint(shop.TypeID, 10)
		_ = s.rdb.GeoAdd(ctx, geoKey, &redis.GeoLocation{
			Name:      strconv.FormatUint(shop.ID, 10),
			Longitude: shop.X,
			Latitude:  shop.Y,
		}).Err()
	}
	key := constants.RedisCacheShopKey + strconv.FormatUint(shop.ID, 10)
	// 2. 热点商铺刷新逻辑过期缓存，普通商铺直接淘汰缓存
	if shop.ID <= hotShopIDThreshold {
		if latest, err := s.query.Shop.GetByID(shop.ID); err == nil {
			return s.cacheClient.SetWithLogicExpire(ctx, key, latest, constants.RedisCacheShopTTL)
		}
	}
	return s.rdb.Del(ctx, key).Err()
}
