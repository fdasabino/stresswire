package proxy

import (
	"context"
	"log/slog"
	"net"
	"net/http"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/httpserver"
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
		ErrorLog:                     httpserver.ErrorLog(logger),
	}
	return httpserver.Serve(ctx, listener, server, cfg.ShutdownTimeout)
}
