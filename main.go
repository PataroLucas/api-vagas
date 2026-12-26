package main

import (
	"context"
	"encoding/json"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/PataroLucas/api-vagas/config"
	"github.com/PataroLucas/api-vagas/greenhouse"
	"github.com/PataroLucas/api-vagas/router"
	"github.com/PataroLucas/api-vagas/syncer"
)

var logger *config.Logger

// @securityDefinitions.apikey AdminBearer
// @in header
// @name Authorization
// @description Use a Bearer token configured with VAGAS_ADMIN_TOKEN. Manual writes are disabled when the variable is empty.

func main() {
	if code := run(os.Args[1:]); code != 0 {
		os.Exit(code)
	}
}

func run(args []string) int {
	logger = config.GetLogger("main")
	if len(args) > 1 || (len(args) == 1 && args[0] != "sync") {
		logger.Error("usage: api-vagas [sync]")
		return 2
	}
	board, company := "", ""
	if len(args) == 1 {
		board, company = os.Getenv("GH_BOARD"), os.Getenv("GH_COMPANY")
		if board == "" || company == "" {
			logger.Error("GH_BOARD and GH_COMPANY are required for sync")
			return 2
		}
	}

	// Initialize Configs
	if err := config.Init(); err != nil {
		logger.Errorf("config initialization error: %v", err)
		return 1
	}

	if len(args) == 1 {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		result, err := syncer.New(config.GetDatabase(), greenhouse.NewClient()).Sync(ctx, board, company)
		if err != nil {
			logger.Errorf("sync failed: %v", err)
			return 1
		}
		if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
			logger.Errorf("write sync summary: %v", err)
			return 1
		}
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := router.Initialize(ctx); err != nil {
		logger.Errorf("server error: %v", err)
		return 1
	}
	return 0
}
