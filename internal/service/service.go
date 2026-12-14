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
	// 自动迁移扩展真值表、预留单表、Outbox 表及 tb_blog.collected 字段
	if err := db.AutoMigrate(
		&model.Blog{},
		&model.BlogLike{},
		&model.BlogCollect{},
		&model.SeckillReservation{},
		&model.OutboxMessage{},
	); err != nil {
		panic(err)
	}
	return db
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
