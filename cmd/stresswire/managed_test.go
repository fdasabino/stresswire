package main

import (
	"bufio"
	"bytes"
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

// The sockets bind before SQLite initialization. Wait for the command to
// launch both servers before starting the health request's own deadline.
type managementListening chan struct{}

func (listening managementListening) Write(record []byte) (int, error) {
	if bytes.Contains(record, []byte(`"msg":"management listening"`)) {
		close(listening)
	}
	return len(record), nil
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
	listening := make(managementListening)
	runResult := make(chan error, 1)
	go func() {
		runResult <- run(ctx, []string{"-config", cfg, "-db", filepath.Join(dir, "state.db"), "-management-listen", managementAddress}, listening)
	}()
	select {
	case <-listening:
	case err := <-runResult:
		t.Fatalf("managed process exited during startup: %v", err)
	case <-time.After(managedStartupTimeout):
		t.Fatalf("management listener startup exceeded %s", managedStartupTimeout)
	}
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	health, err := client.Get("http://" + managementAddress + "/api/v1/health")
	if err != nil {
		t.Fatalf("management health request after startup: %v", err)
	}
	health.Body.Close()
	if health.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unexpected unauthenticated status %d", health.StatusCode)
	}
	token, err := os.ReadFile(filepath.Join(dir, "management.token"))
	if err != nil {
		t.Fatal(err)
	}
	sseRequest, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"http://"+managementAddress+"/api/v1/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseRequest.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	events, err := client.Do(sseRequest)
	if err != nil {
		t.Fatal(err)
	}
	defer events.Body.Close()
	eventReader := bufio.NewReader(events.Body)
	if first, err := eventReader.ReadString('\n'); err != nil || events.StatusCode != 200 || !strings.HasPrefix(first, "id: ") {
		t.Fatalf("event stream failed to start: %d %v", events.StatusCode, err)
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
	sseDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, eventReader)
		sseDone <- err
	}()
	select {
	case err := <-sseDone:
		if err != nil {
			t.Fatalf("event stream did not drain normally: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("management shutdown did not close the active event stream")
	}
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
