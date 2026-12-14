package service

import (
	"context"
	"fmt"
	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis/goredis/v9"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/model"
	"life-mall/internal/query"
	"life-mall/pkg/log"
	"life-mall/pkg/zapgorm2"
	"time"
)

type Service struct {
	logger *log.Logger
	conf   *viper.Viper
	db     *gorm.DB
	query  *query.Query
	rdb    *redis.Client
	rs     *redsync.Redsync
	tokens *jwtauth.Manager
}

func NewService(logger *log.Logger, conf *viper.Viper, db *gorm.DB, query *query.Query, rdb *redis.Client, rs *redsync.Redsync, tokens *jwtauth.Manager) *Service {
	return &Service{
		logger: logger,
		conf:   conf,
		db:     db,
		query:  query,
		rdb:    rdb,
		rs:     rs,
		tokens: tokens,
	}
}

func NewDB(conf *viper.Viper, l *log.Logger) *gorm.DB {
	dsn := conf.GetString("data.db.life_mall.dsn")
	logger := zapgorm2.New(l.Logger).LogMode(gormlogger.Info)
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger,
	})
	if err != nil {
		panic(err)
	}
	// 自动迁移扩展真值表及 tb_blog.collected 字段
	if err := db.AutoMigrate(
		&model.Blog{},
		&model.BlogLike{},
		&model.BlogCollect{},
	); err != nil {
		panic(err)
	}
	ensureVoucherOrderUniqueIndex(db, l)
	return db
}

// ensureVoucherOrderUniqueIndex 幂等为 tb_voucher_order 补齐 (user_id, voucher_id) 唯一索引，
// 作为秒杀消费端一人一单与防重复消费的 MySQL 物理底线。
func ensureVoucherOrderUniqueIndex(db *gorm.DB, l *log.Logger) {
	var count int64
	err := db.Raw(`
		SELECT COUNT(1)
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND INDEX_NAME = 'uk_order_user_voucher'
	`, model.TableNameVoucherOrder).Scan(&count).Error
	if err != nil || count > 0 {
		return
	}
	if alterErr := db.Exec("ALTER TABLE `tb_voucher_order` ADD UNIQUE INDEX `uk_order_user_voucher` (`user_id`, `voucher_id`)").Error; alterErr != nil && l != nil {
		l.Sugar().Warnf("ensure uk_order_user_voucher failed: %v", alterErr)
	}
}

func NewQuery(db *gorm.DB) *query.Query {
	return query.Use(db)
}

func NewRedis(conf *viper.Viper) *redis.Client {
	rdb := redis.NewClient(&redis.Options{
		Addr:     conf.GetString("data.redis.addr"),
		Password: conf.GetString("data.redis.password"),
		DB:       conf.GetInt("data.redis.db"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := rdb.Ping(ctx).Result()
	if err != nil {
		panic(fmt.Sprintf("redis error: %s", err.Error()))
	}

	return rdb
}

func NewRedSync(rdb *redis.Client) *redsync.Redsync {
	pool := goredis.NewPool(rdb)
	return redsync.New(pool)
}
