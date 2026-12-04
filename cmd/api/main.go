package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/yunhesheng/ad-delivery/internal/handler"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
	"github.com/yunhesheng/ad-delivery/internal/service"
	"github.com/yunhesheng/ad-delivery/internal/store"
	"github.com/yunhesheng/ad-delivery/internal/store/mysqlstore"
)

func main() {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "8081"
	}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "dev-secret-change-me"
	}
	tokens := middleware.NewTokenService(secret, 2*time.Hour)
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	campaigns, contracts, accounts, state, events := buildStorage(logger)

	r := handler.NewRouter(handler.Deps{
		AuthRequired: tokens.AuthRequired(),
		RequireRole:  middleware.RequireRole,
		Tokens:       tokens,
		Events:       events,
		Campaigns:    campaigns,
		Contracts:    contracts,
		Accounts:     accounts,
		State:        state,
		Global: gin.HandlersChain{
			middleware.RequestID(),
			middleware.StructuredLogging(logger),
		},
	})
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}

// buildStorage 按 DB_DRIVER 选择存储实现。
// 默认 mysql：配置缺失或连不上直接终止启动，绝不静默回退内存（否则「已落库」是假象）。
// 需要无依赖演示时显式设置 DB_DRIVER=memory。
func buildStorage(logger *slog.Logger) (*service.CampaignService, *service.ContractService, *service.AccountService, handler.StateSyncer, handler.EventSink) {
	driver := strings.ToLower(strings.TrimSpace(os.Getenv("DB_DRIVER")))
	if driver == "" {
		driver = "mysql"
	}

	switch driver {
	case "memory":
		logger.Info("storage engine selected", "driver", "memory", "persistence", false)
		return service.NewCampaignService(service.NewInMemoryCampaignStore(), nil),
			service.NewContractService(service.NewInMemoryContractStore(), store.NewMemContractCounter()),
			service.NewAccountService(service.NewInMemoryAccountStore()),
			nil,
			handler.NewInMemoryEventSink()

	case "mysql":
		dsn := os.Getenv("MYSQL_DSN")
		if dsn == "" {
			log.Fatal("DB_DRIVER=mysql requires MYSQL_DSN; set DB_DRIVER=memory for the in-memory demo")
		}
		db, err := mysqlstore.Open(dsn)
		if err != nil {
			log.Fatalf("mysql unavailable (dsn host/db/user check): %v", err)
		}
		counter := service.DeliverCounter(store.NewMemContractCounter())
		if addr := strings.TrimSpace(os.Getenv("REDIS_ADDR")); addr != "" {
			rdb := redis.NewUniversalClient(&redis.UniversalOptions{Addrs: []string{addr}})
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := rdb.Ping(ctx).Err(); err != nil {
				log.Fatalf("redis unavailable at %s: %v", addr, err)
			}
			rc, err := store.NewContractCounter(ctx, rdb)
			if err != nil {
				log.Fatalf("init redis contract counter: %v", err)
			}
			counter = rc
			logger.Info("contract counter selected", "backend", "redis", "addr", addr)
		}
		logger.Info("storage engine selected", "driver", "mysql", "persistence", true)
		return service.NewCampaignService(mysqlstore.NewCampaignStore(db), nil),
			service.NewContractService(mysqlstore.NewContractStore(db), counter),
			service.NewAccountService(mysqlstore.NewAccountStore(db)),
			mysqlstore.NewStateStore(db),
			handler.NewMySQLEventSink(db)

	default:
		log.Fatalf("unknown DB_DRIVER %q (want mysql or memory)", driver)
		return nil, nil, nil, nil, nil
	}
}
