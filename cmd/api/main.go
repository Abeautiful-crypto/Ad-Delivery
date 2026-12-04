package main

import (
	"log"
	"log/slog"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/yunhesheng/ad-delivery/internal/handler"
	"github.com/yunhesheng/ad-delivery/internal/middleware"
	"github.com/yunhesheng/ad-delivery/internal/service"
	"github.com/yunhesheng/ad-delivery/internal/store"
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

	r := handler.NewRouter(handler.Deps{
		AuthRequired: tokens.AuthRequired(),
		RequireRole:  middleware.RequireRole,
		Tokens:       tokens,
		Events:       handler.NewInMemoryEventSink(),
		Campaigns:    service.NewCampaignService(service.NewInMemoryCampaignStore(), nil),
		Contracts:    service.NewContractService(service.NewInMemoryContractStore(), store.NewMemContractCounter()),
		Global: gin.HandlersChain{
			middleware.RequestID(),
			middleware.StructuredLogging(logger),
		},
	})
	if err := r.Run(":" + port); err != nil {
		log.Fatal(err)
	}
}
