package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/stresswire/stresswire/internal/httpserver"
	"github.com/stresswire/stresswire/internal/proxy"
	"github.com/stresswire/stresswire/internal/security"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: checkout PROXY_PAYMENT_URL APPLICATION_LISTEN DEPENDENCY_LISTEN")
	}
	target, err := security.Upstream(os.Args[1])
	if err != nil {
		log.Fatal("invalid fixed payment proxy URL")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dependency, err := net.Listen("tcp", os.Args[3])
	if err != nil {
		log.Fatal(err)
	}
	defer dependency.Close()
	application, err := net.Listen("tcp", os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	defer application.Close()

	client := &http.Client{Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	defer client.CloseIdleConnections()
	app := http.NewServeMux()
	app.HandleFunc("GET /checkout", func(w http.ResponseWriter, incoming *http.Request) {
		ctx, cancel := context.WithTimeout(incoming.Context(), 175*time.Millisecond)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
		if err != nil {
			http.Error(w, "checkout unavailable", 503)
			return
		}
		// Copy only the single request-scoped credential to the fixed proxy route.
		if values := incoming.Header.Values(proxy.ContextHeader); len(values) == 1 {
			request.Header.Set(proxy.ContextHeader, values[0])
		}
		reply, err := client.Do(request)
		if err == nil {
			reply.Body.Close()
		}
		w.Header().Set("Content-Type", "application/json")
		if err != nil || reply.StatusCode != http.StatusOK {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"state":"payment_unavailable"}`)
			return
		}
		_, _ = io.WriteString(w, `{"state":"ready"}`)
	})
	payment := http.NewServeMux()
	payment.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(proxy.ContextHeader) != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	start := func(listener net.Listener, handler http.Handler, done chan<- error) {
		done <- httpserver.Serve(ctx, listener, &http.Server{
			Handler: handler, ReadHeaderTimeout: time.Second, WriteTimeout: time.Second,
		}, time.Second)
	}
	done := make(chan error, 2)
	go start(application, app, done)
	go start(dependency, payment, done)
	fmt.Printf("application=%s dependency=%s\n", application.Addr(), dependency.Addr())
	first := <-done
	stop()
	second := <-done
	if first != nil || second != nil {
		log.Fatal("checkout fixture stopped with a listener error")
	}
}
