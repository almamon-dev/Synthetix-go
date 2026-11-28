package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/synthetix/erp-api/internal/modules/accounting"
	"github.com/synthetix/erp-api/internal/modules/billing"
	"github.com/synthetix/erp-api/internal/modules/hrm"
	"github.com/synthetix/erp-api/internal/modules/identity"
	"github.com/synthetix/erp-api/internal/modules/inventory"
	"github.com/synthetix/erp-api/internal/modules/superadmin"
	"github.com/synthetix/erp-api/internal/platform/auth"
	"github.com/synthetix/erp-api/internal/platform/cache"
	"github.com/synthetix/erp-api/internal/platform/config"
	"github.com/synthetix/erp-api/internal/platform/db"
	"github.com/synthetix/erp-api/internal/platform/httpx"
	"github.com/synthetix/erp-api/internal/platform/logger"
	"github.com/synthetix/erp-api/internal/platform/rbac"
)

func main() {
	cfg := config.Load()
	log := logger.New(cfg.AppEnv)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	migPool, err := db.NewPool(ctx, cfg.MigrateDatabaseURL)
	if err != nil {
		log.Error("failed to connect to postgres for migrations", slog.Any("error", err))
		os.Exit(1)
	}
	if err := db.RunMigrations(ctx, migPool); err != nil {
		migPool.Close()
		log.Error("failed to run migrations", slog.Any("error", err))
		os.Exit(1)
	}
	migPool.Close()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to postgres", slog.Any("error", err))
		os.Exit(1)
	}
	defer pool.Close()

	rdb, err := cache.New(ctx, cfg.RedisURL)
	if err != nil {
		log.Warn("redis unavailable; continuing without cache", slog.Any("error", err))
		rdb = nil
	} else {
		defer rdb.Close()
	}

	if cfg.AppEnv != "development" {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(httpx.CORS(cfg.CORSAllowOrigins))
	router.Use(logger.RequestMiddleware(log))

	router.GET("/health", func(c *gin.Context) {
		dbOK := pool.Ping(c.Request.Context()) == nil
		redisOK := rdb != nil && rdb.Ping(c.Request.Context()) == nil
		status := http.StatusOK
		if !dbOK {
			status = http.StatusServiceUnavailable
		}
		c.JSON(status, gin.H{
			"status":   "ok",
			"postgres": dbOK,
			"redis":    redisOK,
		})
	})

	jwtSvc := auth.NewService(cfg.JWTAccessSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	authMW := rbac.AuthMiddleware(jwtSvc)
	tenantMW := rbac.TenantMiddleware(pool, rdb)
	subMW := rbac.RequireActiveSubscription(pool)
	adminMW := rbac.RequirePlatformAdmin(pool)

	v1 := router.Group("/api/v1")
	identity.NewHandler(pool, rdb, jwtSvc).RegisterRoutes(v1, authMW, tenantMW, subMW)
	billing.NewHandler(pool, rdb).RegisterRoutes(v1, authMW, tenantMW)
	superadmin.NewHandler(pool, rdb, jwtSvc).RegisterRoutes(v1, authMW, adminMW)
	accounting.NewHandler(pool).RegisterRoutes(v1, authMW, tenantMW, subMW)
	hrm.NewHandler(pool).RegisterRoutes(v1, authMW, tenantMW, subMW)
	inventory.NewHandler(pool).RegisterRoutes(v1, authMW, tenantMW, subMW)

	srv := &http.Server{
		Addr:              ":" + cfg.APIPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Info("erp api server listening", slog.String("addr", srv.Addr), slog.String("env", cfg.AppEnv))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server error", slog.Any("error", err))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down api server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", slog.Any("error", err))
	}
}

