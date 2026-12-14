package server

import (
	netHttp "net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"life-mall/docs"
	"life-mall/internal/base/jwtauth"
	"life-mall/internal/handler"
	"life-mall/internal/middleware"
	"life-mall/pkg/log"
	"life-mall/pkg/server/http"
)

func NewHTTPServer(
	logger *log.Logger,
	conf *viper.Viper,
	rdb *redis.Client,
	tokens *jwtauth.Manager,
	blogHandler *handler.BlogHandler,
	followHandler *handler.FollowHandler,
	shopHandler *handler.ShopHandler,
	shopTypeHandler *handler.ShopTypeHandler,
	uploadHandler *handler.UploadHandler,
	userHandler *handler.UserHandler,
	voucherHandler *handler.VoucherHandler,
	voucherOrderHandler *handler.VoucherOrderHandler,
) *http.Server {
	if conf.GetString("env") == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}
	g := gin.Default()
	g.RedirectTrailingSlash = true
	g.ContextWithFallback = true

	s := http.NewServer(
		g,
		logger,
		http.WithServerHost(conf.GetString("http.host")),
		http.WithServerPort(conf.GetInt("http.port")),
	)

	// Swagger 在线文档仅在非生产环境开放
	if conf.GetString("env") != "prod" {
		docs.SwaggerInfo.BasePath = "/"
		s.GET("/swagger/*any", ginSwagger.WrapHandler(
			swaggerfiles.Handler,
			ginSwagger.DefaultModelsExpandDepth(-1),
			ginSwagger.PersistAuthorization(true),
		))
	}

	// 本地存储模式下由后端直接托管历史图片（/imgs/**），方便未配置 OSS 时本地联调
	if conf.GetString("storage.driver") != "oss" {
		imgsDir := conf.GetString("storage.local.dir")
		if imgsDir == "" {
			imgsDir = filepath.Join("storage", "imgs")
		}
		if absDir, err := filepath.Abs(imgsDir); err == nil {
			if info, statErr := os.Stat(absDir); statErr == nil && info.IsDir() {
				s.Static("/imgs", absDir)
			}
		}
	}

	s.Use(
		middleware.CORSMiddleware(conf),
		middleware.ResponseLogMiddleware(logger),
		middleware.RequestLogMiddleware(logger),
		middleware.JWTAuth(tokens),
	)

	adminAuth := middleware.AdminAuth(conf)

	// ========== router ==========
	s.GET("/", func(ctx *gin.Context) {
		ctx.String(netHttp.StatusOK, "OK")
	})
	{
		blogRouter := s.Group("/blog")
		{
			blogRouter.GET("/hot", blogHandler.QueryHotBlog)
			blogRouter.GET("/of/shop", blogHandler.QueryBlogByShopID)
			blogRouter.GET("/of/user", blogHandler.QueryBlogByUserID)
			blogRouter.GET("/likes/:id", blogHandler.QueryBlogLikes)
			blogRouter.GET("/:id", blogHandler.QueryById)

			blogAuthRouter := blogRouter.Group("").Use(middleware.Login())
			{
				blogAuthRouter.POST("", blogHandler.SaveBlog)
				blogAuthRouter.PUT("/like/:id", blogHandler.LikeBlog)
				blogAuthRouter.PUT("/collect/:id", blogHandler.CollectBlog)
				blogAuthRouter.GET("/of/me", blogHandler.QueryMyBlog)
				blogAuthRouter.GET("/of/follow", blogHandler.QueryBlogOfFollow)
			}
		}

		followRouter := s.Group("/follow")
		{
			followRouter.GET("/or/not/:id", followHandler.IsFollow)
			followAuthRouter := followRouter.Group("").Use(middleware.Login())
			{
				followAuthRouter.PUT("/:id/:isFollow", followHandler.Follow)
				followAuthRouter.GET("/common/:id", followHandler.FollowCommons)
			}
		}

		shopRouter := s.Group("/shop")
		{
			shopRouter.GET("/:id", shopHandler.QueryShopById)
			shopRouter.GET("/of/type", shopHandler.QueryShopOfType)
			shopRouter.GET("/of/name", shopHandler.QueryShopByName)
			shopRouter.PUT("", adminAuth, shopHandler.UpdateShop)
		}

		shopTypeRouter := s.Group("/shop-type")
		{
			shopTypeRouter.GET("/list", shopTypeHandler.QueryTypeList)
		}

		uploadRouter := s.Group("/upload").Use(middleware.Login())
		{
			uploadRouter.POST("/blog",
				middleware.RateLimit(rdb, "upload-blog", 20, time.Minute, true),
				uploadHandler.UploadImage,
			)
			uploadRouter.GET("/blog/delete", uploadHandler.DeleteBlogImg)
			uploadRouter.DELETE("/blog", uploadHandler.DeleteBlogImg)
		}

		userRouter := s.Group("/user")
		{
			userRouter.POST("/code",
				middleware.RateLimit(rdb, "user-code", 5, time.Minute, false),
				userHandler.SendCode,
			)
			userRouter.POST("/login", userHandler.Login)
			userRouter.POST("/demo-login",
				middleware.RateLimit(rdb, "user-demo-login", 20, time.Hour, false),
				userHandler.DemoLogin,
			)
			userRouter.POST("/logout", userHandler.Logout)
			userRouter.POST("/refresh", userHandler.Refresh)
			userRouter.GET("/:id", userHandler.QueryUserByID)
			userRouter.GET("/info/:id", userHandler.QueryUserInfoByID)

			authRouter := userRouter.Group("").Use(middleware.Login())
			{
				authRouter.GET("/me", userHandler.Me)
				authRouter.POST("/sign", userHandler.Sign)
				authRouter.GET("/sign/count", userHandler.SignCount)
			}
		}

		voucherRouter := s.Group("/voucher")
		{
			voucherRouter.POST("/seckill", adminAuth, voucherHandler.AddSeckillVoucher)
			voucherRouter.POST("", adminAuth, voucherHandler.AddVoucher)
			voucherRouter.GET("/list/:shopId", voucherHandler.QueryVoucherOfShop)
		}

		voucherOrderRouter := s.Group("/voucher-order").Use(middleware.Login())
		{
			voucherOrderRouter.GET("/of/me", voucherOrderHandler.QueryMyOrders)
			voucherOrderRouter.POST("/seckill/:id",
				middleware.RateLimit(rdb, "voucher-order-seckill", 5, 10*time.Second, true),
				voucherOrderHandler.SeckillVoucher,
			)
		}
	}

	return s
}
