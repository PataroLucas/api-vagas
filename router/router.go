package router

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/PataroLucas/api-vagas/config"
	"github.com/gin-gonic/gin"
)

func newServer(handler http.Handler) *http.Server {
	addr := "127.0.0.1:8080"
	if os.Getenv("VAGAS_CONTAINER") == "1" {
		// Compose publishes the container port exclusively on host loopback.
		addr = "0.0.0.0:8080"
	}
	protected := http.NewCrossOriginProtection().Handler(handler)
	return &http.Server{
		Addr: addr,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := r.Host
			if name, _, err := net.SplitHostPort(host); err == nil {
				host = name
			}
			if !strings.EqualFold(host, "localhost") && host != "127.0.0.1" && host != "::1" {
				http.Error(w, "local host required", http.StatusForbidden)
				return
			}
			protected.ServeHTTP(w, r)
		}),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
}

func Initialize(ctx context.Context) error {
	router := gin.Default()
	server := newServer(router)
	listener, err := net.Listen("tcp", server.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()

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
