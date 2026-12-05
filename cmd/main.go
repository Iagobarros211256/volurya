package main

import (
	"api/auth"
	"api/config"
	"api/controller"
	"api/db"
	"api/email"
	"api/jobs"
	"api/logger"
	"api/middleware"
	"api/notifications"
	"api/repository"
	"api/storage"
	"api/usecase"
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "api/docs"
)

// @title Volurya API
// @version 1.0
// @description API de e-commerce para a Volurya Shop
// @termsOfService http://swagger.io/terms/

// @contact.name Volurya Support
// @contact.url http://www.volurya.com/support
// @contact.email support@volurya.com

// @license.name Apache 2.0
// @license.url http://www.apache.org/licenses/LICENSE-2.0.html

// @host api.volurya.com
// @BasePath /api
// @schemes https http

func main() {
	logger.Init()

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	if err := middleware.ConfigureTrustedProxy(
		router, os.Getenv("TRUSTED_PROXY_IP"), os.Getenv("APP_ENV") == "production",
	); err != nil {
		slog.Error("configuracao invalida de proxy confiavel", "erro", err)
		os.Exit(1)
	}
	router.Use(gin.Recovery())
	router.Use(middleware.RequestID())
	router.Use(middleware.RequestLogger())
	router.Use(middleware.CORS())
	router.Use(middleware.CSRFProtection())
	router.Use(middleware.CSRFTokenProvider())
	router.Use(middleware.SecurityHeaders())

	// Worker pool para processamento de imagens
	imageProcessor := jobs.NewImageProcessor(4)
	defer imageProcessor.Shutdown()
	notificationHub := notifications.NewHub()

	//templates do frontend
	router.LoadHTMLGlob("views/templates/*")
	router.Static("/static", "./views/static")

	// Rotas de páginas
	router.GET("/", func(c *gin.Context) { c.HTML(200, "index.html", gin.H{}) })
	router.GET("/store", func(c *gin.Context) {
		sales := config.GetPublicSalesConfig()

		c.HTML(http.StatusOK, "store.html", gin.H{
			"title":            "VOLURYA SHOP - Produtos Oficiais",
			"salesWhatsAppURL": sales.SalesWhatsAppURL,
			"salesMode":        sales.SalesMode,
			"cartAvailable":    config.CartAvailable(),
		})
	})
	router.GET("/about", func(c *gin.Context) { c.HTML(200, "about.html", gin.H{}) })
	router.GET("/cart", config.CartPageGuard, func(c *gin.Context) {
		c.HTML(http.StatusOK, "cart.html", gin.H{})
	})
	router.GET("/login", func(c *gin.Context) { c.HTML(200, "login.html", gin.H{}) })
	router.GET("/signup", func(c *gin.Context) { c.HTML(200, "signup.html", gin.H{}) })

	router.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "pong"})
	})

	// Swagger apenas fora de produção
	if os.Getenv("APP_ENV") != "production" {
		router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))
	}

	router.GET("/admin", func(c *gin.Context) {
		c.HTML(200, "adminpanel.html", gin.H{})
	})

	// Metricas desabilitadas sem token Bearer configurado.
	router.GET("/metrics", middleware.MetricsAccessGuard(os.Getenv("METRICS_BEARER_TOKEN")), func(c *gin.Context) {
		promhttp.Handler().ServeHTTP(c.Writer, c.Request)
	})

	router.HEAD("/", func(c *gin.Context) { c.Status(200) })

	// Handler 404 customizado
	router.NoRoute(func(c *gin.Context) {
		c.HTML(http.StatusNotFound, "404.html", gin.H{})
	})

	// DB
	dbConnection, err := db.ConnectDB()
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}

	// Storage R2
	r2Storage, err := storage.NewR2Storage()
	if err != nil {
		slog.Warn("R2 unavailable; image uploads disabled", "error", err)
	}

	// Stripe
	if err := config.InitStripe(); err != nil {
		slog.Warn("Stripe initialization warning", "error", err)
	}

	// Migrations
	if err := db.RunMigrations(dbConnection); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	if err := db.BootstrapAdminUser(dbConnection); err != nil {
		slog.Error("failed to bootstrap admin user", "error", err)
		os.Exit(1)
	}

	// Repositories
	productRepository := repository.NewProductRepository(dbConnection)
	userRepository := repository.NewUserRepository(dbConnection)
	orderRepository := repository.NewOrderRepository(dbConnection)
	refreshTokenRepository := repository.NewRefreshTokenRepository(dbConnection)
	cartRepository := repository.NewCartRepository(dbConnection)
	paymentRepository := repository.NewPaymentRepository(dbConnection)

	// Context de aplicação — cancelado no shutdown
	appCtx, appCancel := context.WithCancel(context.Background())
	defer appCancel()

	// Token cleanup job — roda a cada 24h
	jobs.StartTokenCleanup(appCtx, refreshTokenRepository, 24*time.Hour)

	// Usecases
	productUsecase := usecase.NewProductUsecase(productRepository)
	authUseCase := usecase.NewAuthUsecase(userRepository, refreshTokenRepository)
	orderUsecase := usecase.NewOrderUsecase(orderRepository, productRepository)
	cartUsecase := usecase.NewCartUsecase(cartRepository, productRepository)
	emailService := email.NewEmailService()
	paymentUsecase := usecase.NewPaymentUsecase(orderRepository, paymentRepository, productRepository, emailService)

	// Controllers
	productController := controller.NewProductController(
		productUsecase,
		productRepository,
		r2Storage,
		imageProcessor,
	)
	authController := controller.NewAuthController(authUseCase)
	orderController := controller.NewOrderController(orderUsecase, notificationHub)
	cartController := controller.NewCartController(cartUsecase, orderUsecase, notificationHub)
	notificationController := controller.NewNotificationController(notificationHub)
	healthController := controller.NewHealthController(dbConnection)
	paymentController := controller.NewPaymentController(paymentUsecase)

	// Pagamentos desabilitados por padrão.
	paymentsEnabled := os.Getenv("PAYMENTS_ENABLED") == "true"
	paymentGate := func(c *gin.Context) {
		if !paymentsEnabled {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
				"error": "payments temporarily unavailable",
			})
			return
		}
		c.Next()
	}

	// Rate limiters
	authLimiter := middleware.NewRateLimiter(5, 1*time.Minute)
	refreshLimiter := middleware.NewRateLimiter(10, 1*time.Minute)

	// Rotas públicas
	public := router.Group("/api")
	{
		public.GET("/config", func(c *gin.Context) {
			sales := config.GetPublicSalesConfig()

			c.JSON(http.StatusOK, gin.H{
				"publishable_key":    config.GetStripePublishableKey(),
				"sales_mode":         sales.SalesMode,
				"sales_whatsapp_url": sales.SalesWhatsAppURL,
				"payments_enabled":   sales.PaymentsEnabled,
			})
		})
		public.POST("/signup", authLimiter.Middleware(), authController.Signup)
		public.POST("/login", authLimiter.Middleware(), authController.Login)
		public.POST("/refresh", refreshLimiter.Middleware(), authController.RefreshToken)
		public.POST("/refresh/logout", authController.Logout)
		public.GET("/health", healthController.Health)
		// Catálogo público: somente leitura.
		public.GET("/products", productController.GetProducts)
		public.GET("/products/:productId", productController.GetProductById)
		public.POST("/webhook", paymentGate, paymentController.Webhook)
	}

	router.GET("/checkout", paymentGate, func(c *gin.Context) {
		c.HTML(200, "checkout.html", gin.H{})
	})
	router.GET("/order/success", func(c *gin.Context) {
		c.HTML(200, "order-success.html", gin.H{})
	})

	// Rotas protegidas
	protected := router.Group("/api")
	protected.Use(auth.Middleware())
	{
		// Produtos: leitura pública; escrita restrita a administradores.

		// Produtos — admin only
		adminProduct := protected.Group("/products")
		adminProduct.Use(auth.RequireAdminRole())
		{
			adminProduct.POST("", productController.CreateProduct)
			adminProduct.PUT("/:productId", productController.UpdateProduct)
			adminProduct.DELETE("/:productId", productController.Delete)
			adminProduct.POST("/:productId/image", func(c *gin.Context) {
				if r2Storage == nil {
					c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{
						"error": "image uploads temporarily unavailable",
					})
					return
				}
				productController.UploadImage(c)
			})
		}

		// Checkout — protegido
		protected.POST("/checkout", paymentGate, paymentController.Checkout)

		// Ordens
		protected.POST("/orders", paymentGate, orderController.CreateOrder)

		// SSE
		protected.GET("/events", notificationController.Stream)

		// Carrinho
		protected.GET("/cart", cartController.GetCart)
		protected.POST("/cart/items", cartController.AddItem)
		protected.PUT("/cart/items/:itemId", cartController.UpdateItem)
		protected.DELETE("/cart/items/:itemId", cartController.RemoveItem)
		protected.POST("/cart/checkout", paymentGate, cartController.Checkout)
		protected.GET("/auth/me", authController.Me)
	}

	// Porta
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	srv.RegisterOnShutdown(notificationHub.Close)

	go func() {
		slog.Info("API Volurya rodando", "port", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("erro ao iniciar servidor", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("Desligando servidor...")

	shutdownTimeout := 15 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("erro no shutdown", "error", err)
		os.Exit(1)
	}

	slog.Info("Servidor finalizado corretamente")
}
