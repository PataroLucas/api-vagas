package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/PataroLucas/api-vagas/config"
	"github.com/PataroLucas/api-vagas/router"
)

var logger *config.Logger

func main() {
	logger = config.GetLogger("main")

	// Initialize Configs
	error := config.Init()
	if error != nil {
		logger.Errorf("config initialization error: %v", error)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := router.Initialize(ctx); err != nil {
		logger.Errorf("server error: %v", err)
	}
}
