package proxy

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"

	"github.com/stresswire/stresswire/internal/config"
)

// Serve owns the listener and drains active handlers on cancellation.
func Serve(ctx context.Context, listener net.Listener, cfg config.Server, handler *Handler, logger *slog.Logger) error {
	defer handler.CloseIdleConnections()
	server := &http.Server{
		Handler:                      handler,
		DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout:            cfg.ReadHeaderTimeout,
		ReadTimeout:                  cfg.ReadTimeout,
		WriteTimeout:                 cfg.WriteTimeout,
		IdleTimeout:                  cfg.IdleTimeout,
		MaxHeaderBytes:               64 << 10,
		ErrorLog:                     log.New(serverLog{logger}, "", 0),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			closeErr := server.Close()
			<-serveErr
			return errors.Join(fmt.Errorf("drain HTTP server: %w", err), closeErr)
		}
		if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	}
}

type serverLog struct {
	logger *slog.Logger
}

func (l serverLog) Write(p []byte) (int, error) {
	if l.logger != nil {
		l.logger.Error("HTTP server error")
	}
	return len(p), nil
}
