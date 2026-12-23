package router

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/PataroLucas/api-vagas/config"
	"github.com/gin-gonic/gin"
)

func Initialize(ctx context.Context) error {
	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		return err
	}
	defer listener.Close()

	router := gin.Default()
	created := make(chan uint, 64)
	initializeRoutes(router, created)

	logger := config.GetLogger("opening-events")
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		for id := range created {
			logger.Infof("opening_created opening_id=%d", id)
		}
	}()

	server := &http.Server{Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second}
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- server.Serve(listener)
	}()

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-serverDone:
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return err
	}

	// All handlers have finished sending. Drain queued events before exiting.
	close(created)
	select {
	case <-drained:
	case <-shutdownCtx.Done():
		return shutdownCtx.Err()
	}

	if errors.Is(serveErr, http.ErrServerClosed) {
		return nil
	}
	return serveErr
}
