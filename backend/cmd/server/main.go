package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/livepoll/backend/internal/config"
	"github.com/livepoll/backend/internal/handlers"
	"github.com/livepoll/backend/internal/middleware"
	"github.com/livepoll/backend/internal/realtime"
	"github.com/livepoll/backend/internal/repository"
	"github.com/livepoll/backend/internal/services"
	"github.com/redis/go-redis/v9"
)

func main() {
	// ---- Structured logger ----
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	// ---- Configuration ----
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}

	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// ---- MongoDB ----
	mongoRepo, err := repository.NewMongoRepo(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		slog.Error("mongodb connect failed", "err", err)
		os.Exit(1)
	}
	slog.Info("mongodb connected")

	// ---- Redis (main client) ----
	redisRepo, err := repository.NewRedisRepo(ctx, cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		slog.Error("redis connect failed", "err", err)
		os.Exit(1)
	}
	slog.Info("redis connected")

	// ---- Redis (dedicated subscriber client — SUBSCRIBE blocks the connection) ----
	subOpts, err := repository.NewRedisOptions(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		slog.Error("redis subscriber config failed", "err", err)
		os.Exit(1)
	}
	subClient := redis.NewClient(subOpts)

	// ---- Cold-start: rebuild Redis counts from MongoDB ----
	rebuildCtx, rebuildCancel := context.WithTimeout(context.Background(), 60*time.Second)
	if err = services.RebuildRedisFromMongo(rebuildCtx, mongoRepo, redisRepo); err != nil {
		slog.Warn("cold-start rebuild had errors", "err", err)
	}
	rebuildCancel()

	// ---- Services ----
	authSvc := services.NewAuthService(mongoRepo)
	pollSvc := services.NewPollService(mongoRepo, redisRepo)
	voteSvc := services.NewVoteService(mongoRepo, redisRepo, cfg.RateLimitVotesPerMinute)

	// ---- Handlers ----
	authH := handlers.NewAuthHandler(authSvc, cfg)
	pollH := handlers.NewPollHandler(pollSvc, voteSvc)

	// ---- WebSocket Hub ----
	hub := realtime.NewHub(redisRepo, subClient, cfg.CORSOrigins)

	// ---- Gin router ----
	r := gin.New()
	if len(cfg.TrustedProxies) == 1 && cfg.TrustedProxies[0] == "*" {
		_ = r.SetTrustedProxies([]string{"0.0.0.0/0", "::/0"})
	} else if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		slog.Warn("set trusted proxies failed", "err", err)
	}
	r.Use(middleware.Recovery())
	r.Use(middleware.Logger())
	r.Use(middleware.SecureHeaders())

	// CORS
	corsConfig := cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Disposition"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
	r.Use(cors.New(corsConfig))
	r.Use(middleware.RequestSizeLimit(1 << 20)) // 1 MB

	// ---- Routes ----
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().UTC()})
	})

	api := r.Group("/api/v1")
	{
		auth := api.Group("/auth")
		auth.POST("/signup", authH.Signup)
		auth.POST("/login", authH.Login)
		auth.POST("/logout", authH.Logout)
		auth.GET("/me", middleware.AuthMiddleware(cfg), authH.Me)
	}
	{
		polls := api.Group("/polls")
		polls.GET("/:id", middleware.OptionalAuth(cfg), pollH.GetPoll)
		polls.POST("/:id/vote", pollH.CastVote)
		polls.GET("/:id/export", middleware.OptionalAuth(cfg), pollH.ExportCSV)

		// Authenticated routes
		authPolls := polls.Group("")
		authPolls.Use(middleware.AuthMiddleware(cfg))
		authPolls.POST("", pollH.CreatePoll)
		authPolls.GET("/my", pollH.GetMyPolls)
		authPolls.PATCH("/:id/close", pollH.ClosePoll)
		authPolls.DELETE("/:id", pollH.DeletePoll)
	}

	// WebSocket endpoint
	r.GET("/ws/poll/:id", middleware.OptionalAuth(cfg), hub.ServeWS)

	// ---- HTTP Server ----
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// ---- Graceful shutdown ----
	go func() {
		slog.Info("server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server error", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown error", "err", err)
	}
	slog.Info("server stopped")
}
