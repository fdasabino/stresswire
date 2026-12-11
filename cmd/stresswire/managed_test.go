package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestManagedBindingRejectsNonLoopback(t *testing.T) {
	err := run(t.Context(), []string{"-db", "unused", "-management-listen", "0.0.0.0:8082"}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "numeric loopback") {
		t.Fatalf("unexpected management bind validation: %v", err)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func TestManagedGracefulShutdown(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-release:
			_, _ = io.WriteString(w, "finished")
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(upstream.Close)
	t.Cleanup(unblock)
	proxyAddress, managementAddress := freeAddress(t), freeAddress(t)
	for proxyAddress == managementAddress {
		managementAddress = freeAddress(t)
	}
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "bootstrap.yaml")
	yaml := fmt.Sprintf("server: {listen: %q, shutdown_timeout: 3s}\nservices: [{name: bank, route: /bank, upstream: %q}]\n", proxyAddress, upstream.URL)
	if err := os.WriteFile(cfg, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	t.Cleanup(stop)
	runResult := make(chan error, 1)
	go func() {
		runResult <- run(ctx, []string{"-config", cfg, "-db", filepath.Join(dir, "state.db"), "-management-listen", managementAddress}, io.Discard)
	}()
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	ready := false
	for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		res, err := client.Get("http://" + managementAddress + "/api/v1/health")
		if err == nil {
			res.Body.Close()
			if res.StatusCode != 401 {
				t.Fatalf("unexpected unauthenticated status %d", res.StatusCode)
			}
			ready = true
			break
		}
		select {
		case err := <-runResult:
			t.Fatalf("managed process failed to start: %v", err)
		default:
		}
	}
	if !ready {
		t.Fatal("management listener did not become ready")
	}
	traffic := make(chan string, 1)
	go func() {
		res, err := client.Get("http://" + proxyAddress + "/bank/request")
		if err != nil {
			traffic <- err.Error()
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		traffic <- fmt.Sprintf("%d %s %v", res.StatusCode, body, err)
	}()
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("proxy request did not start")
	}
	stop()
	managementClosed := false
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		conn, err := net.DialTimeout("tcp", managementAddress, 100*time.Millisecond)
		if err != nil {
			managementClosed = true
			break
		}
		conn.Close()
	}
	if !managementClosed {
		t.Fatal("management listener did not close")
	}
	select {
	case err := <-runResult:
		t.Fatalf("shutdown abandoned proxy traffic: %v", err)
	default:
	}
	unblock()
	select {
	case result := <-traffic:
		if result != "200 finished <nil>" {
			t.Fatalf("graceful response: %s", result)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("graceful response did not complete")
	}
	select {
	case err := <-runResult:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("shutdown did not finish")
	}
}
