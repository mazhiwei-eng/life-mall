//go:build wireinject
// +build wireinject

package wire

import (
	"github.com/google/wire"
	"github.com/spf13/viper"
	"life-mall/internal/base/bloom"
	"life-mall/internal/base/cache_client"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/base/mq"
	"life-mall/internal/base/redis_worker"
	"life-mall/internal/base/storage"
	"life-mall/internal/handler"
	"life-mall/internal/server"
	"life-mall/internal/service"
	"life-mall/pkg/app"
	"life-mall/pkg/log"
	"life-mall/pkg/scheduler"
	"life-mall/pkg/server/http"
)

//1. wire.NewSet(...)
// Wire 的核心概念是 Provider：一个返回某类型实例的函数，比如 bloom.NewFilter 返回 *bloom.Filter。

// wire.NewSet 把多个 Provider 组合成一个 Set，方便复用和分层组织。

// 它不是运行时执行的代码，而是给 wire 工具（wire gen）看的“声明”，编译期会据此生成 wire_gen.go。
var infraSet = wire.NewSet(
	jwtauth.New,
	bloom.NewFilter,
	cache_client.NewCacheClientForShop,
	redis_worker.NewRedisWorker,
	scheduler.NewScheduler,
	mq.NewRabbitMQ,
	storage.NewImageStorage,
)

// wire.Build(...) 是 Wire 的另一个核心概念，它把 Provider Set 和最终需要的类型组合起来，生成依赖注入的代码。

// 这里的 newApp 是一个 Provider，它返回 *app.App，wire.Build(...) 会分析它的参数类型，找到对应的 Provider Set，生成依赖注入代码。
var serviceSet = wire.NewSet(
	service.NewDB,
	service.NewQuery,
	service.NewRedis,
	service.NewRedSync,

	service.NewService,
	service.NewBlogService,
	service.NewFollowService,
	service.NewSeckillVoucherService,
	service.NewShopService,
	service.NewShopTypeService,
	service.NewUserService,
	service.NewVoucherService,
	service.NewVoucherOrderService,
)

// 3. wire.Build(...) 生成的代码
// 生成的代码会在 wire_gen.go 中，里面会有一个 initApp 函数，它会调用各个 Provider，组装出 *app.App 实例。
var handlerSet = wire.NewSet(
	handler.NewHandler,
	handler.NewBlogHandler,
	handler.NewFollowHandler,
	handler.NewShopHandler,
	handler.NewShopTypeHandler,
	handler.NewUploadHandler,
	handler.NewUserHandler,
	handler.NewVoucherHandler,
	handler.NewVoucherOrderHandler,
)

var serverSet = wire.NewSet(
	server.NewHTTPServer,
)

// build App
func newApp(
	httpServer *http.Server,
	sched *scheduler.Scheduler,
	mqClient *mq.RabbitMQ,
) *app.App {
	return app.NewApp(
		app.WithServer(httpServer, sched, mqClient),
		app.WithName("life-mall"),
	)
}

func NewWire(*viper.Viper, *log.Logger) (*app.App, func(), error) {
	panic(wire.Build(
		infraSet,
		serverSet,
		serviceSet,
		handlerSet,
		newApp,
	))
}
