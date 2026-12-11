package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"accounts":[{"id":"demo-001"}]}`+"\n"); err != nil {
			slog.Error("write synthetic accounts", "error", err)
		}
	})
	mux.HandleFunc("GET /provider-error", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "Synthetic upstream outage", http.StatusServiceUnavailable)
	})

	server := &http.Server{
		Addr:              "127.0.0.1:8081",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}
	result := make(chan error, 1)
	go func() { result <- server.ListenAndServe() }()
	select {
	case err := <-result:
		slog.Error("synthetic upstream stopped", "error", err)
		os.Exit(1)
	case <-ctx.Done():
		drain, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			slog.Error("stop synthetic upstream", "error", err)
			os.Exit(1)
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			slog.Error("synthetic upstream stopped", "error", err)
			os.Exit(1)
		}
	}
}
