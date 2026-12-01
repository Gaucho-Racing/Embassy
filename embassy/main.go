package main

import (
	"github.com/gaucho-racing/embassy/embassy/api"
	"github.com/gaucho-racing/embassy/embassy/commands"
	"github.com/gaucho-racing/embassy/embassy/config"
	"github.com/gaucho-racing/embassy/embassy/database"
	"github.com/gaucho-racing/embassy/embassy/pkg/logger"
	"github.com/gaucho-racing/embassy/embassy/service"
)

func main() {
	logger.Init(config.IsProduction())
	defer logger.Logger.Sync()

	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	if err := service.ReloadLinkCache(); err != nil {
		logger.SugarLogger.Fatalf("Failed to load links: %v", err)
	}
	if err := service.ConnectDiscord(); err != nil {
		logger.SugarLogger.Fatalf("Failed to create Discord session: %v", err)
	}
	if err := commands.InitializeBot(); err != nil {
		logger.SugarLogger.Fatalf("Failed to connect to Discord: %v", err)
	}
	service.StartMaintenanceCron()

	api.Run()
}
