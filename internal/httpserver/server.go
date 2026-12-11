package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// Serve owns the listener and drains active handlers within shutdownTimeout.
func Serve(ctx context.Context, listener net.Listener, server *http.Server, shutdownTimeout time.Duration) error {
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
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

// ErrorLog avoids logging raw transport errors and attacker-controlled text.
func ErrorLog(logger *slog.Logger) *log.Logger {
	return log.New(serverLog{logger}, "", 0)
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
