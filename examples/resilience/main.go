package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fdasabino/stresswire/internal/httpserver"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/security"
)

func main() {
	app := flag.String("app-listen", "127.0.0.1:8091", "application listener")
	dependency := flag.String("dependency-listen", "127.0.0.1:8092", "synthetic dependency listener")
	proxyURL := flag.String("proxy", "http://127.0.0.1:8080/bank", "fixed proxy route for the dependency")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serve(ctx, *app, *dependency, *proxyURL); err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context, app, dependency, proxyURL string) error {
	url, err := security.Upstream(proxyURL)
	if err != nil {
		return err
	}
	appListener, err := net.Listen("tcp", app)
	if err != nil {
		return err
	}
	defer appListener.Close()
	dependencyListener, err := net.Listen("tcp", dependency)
	if err != nil {
		return err
	}
	defer dependencyListener.Close()
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	client := &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	defer client.CloseIdleConnections()
	appHandler := http.NewServeMux()
	appHandler.HandleFunc("GET /balance", account(client, url.JoinPath("balance").String()))
	appHandler.HandleFunc("GET /snapshot", snapshot(client, url.JoinPath("balance").String(), true))
	// Negative control for the recipe suite. Only this route drops the capability.
	appHandler.HandleFunc("GET /unscoped", snapshot(client, url.JoinPath("balance").String(), false))
	bank := http.NewServeMux()
	bank.HandleFunc("GET /balance", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(proxy.ContextHeader) != "" {
			http.Error(w, "unexpected test context at dependency", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"balance":42}`)
	})
	server := func(handler http.Handler) *http.Server {
		return &http.Server{Handler: handler, ReadHeaderTimeout: time.Second, WriteTimeout: time.Second}
	}
	done := make(chan error, 2)
	go func() { done <- httpserver.Serve(ctx, appListener, server(appHandler), time.Second) }()
	go func() { done <- httpserver.Serve(ctx, dependencyListener, server(bank), time.Second) }()
	fmt.Printf("application=%s dependency=%s\n", appListener.Addr(), dependencyListener.Addr())
	err = <-done
	stop()
	return errors.Join(err, <-done)
}

type balanceResponse struct {
	Mode    string `json:"mode"`
	Balance int    `json:"balance"`
}

func account(client *http.Client, target string) http.HandlerFunc {
	return func(w http.ResponseWriter, incoming *http.Request) {
		ctx, cancel := context.WithTimeout(incoming.Context(), 250*time.Millisecond)
		defer cancel()
		out := balanceResponse{Mode: "fallback", Balance: 40}
		for attempt := 0; attempt < 2; attempt++ {
			if attempt > 0 {
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Millisecond):
				}
			}
			balance, ok := readBalance(ctx, client, target, incoming.Header.Get(proxy.ContextHeader))
			if ok {
				out = balanceResponse{Mode: "live", Balance: balance}
				break
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Test-Mode", out.Mode)
		_ = json.NewEncoder(w).Encode(out)
	}
}

func readBalance(ctx context.Context, client *http.Client, target, capability string) (int, bool) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, false
	}
	if capability != "" {
		request.Header.Set(proxy.ContextHeader, capability)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, false
	}
	defer response.Body.Close()
	var value struct{ Balance int }
	err = json.NewDecoder(io.LimitReader(response.Body, 1024)).Decode(&value)
	return value.Balance, err == nil && response.StatusCode == http.StatusOK
}
