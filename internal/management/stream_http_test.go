package management

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stresswire/stresswire/internal/telemetry"
)

// Exercise real net/http framing and write deadlines without opening a socket.
func TestStreamHTTPFramingAndShutdown(t *testing.T) {
	f := newAPIFixture(t)
	client, pipe := net.Pipe()
	defer client.Close()
	listener := &streamPipeListener{
		conn:   make(chan net.Conn, 1),
		closed: make(chan struct{}),
	}
	listener.conn <- streamPipe{pipe}
	server := &http.Server{Handler: f.api, WriteTimeout: 250 * time.Millisecond}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() {
		f.api.StopStreams()
		_ = server.Close()
		if err := <-done; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("HTTP server exit: %v", err)
		}
	})
	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+apiTestHost+streamPath, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+apiTestToken)
	if err := request.Write(client); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(client), request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream; charset=utf-8" {
		t.Fatalf("unexpected stream status %d and type %s", response.StatusCode, response.Header.Get("Content-Type"))
	}
	lines := bufio.NewReader(response.Body)
	id, err := lines.ReadString('\n')
	if want := "id: " + f.api.processID + ":0\n"; err != nil || id != want {
		t.Fatalf("first event ID %q (%v), want %q", id, err, want)
	}
	// Wait past the ordinary HTTP write timeout and observe a subsequent event.
	// This proves that the handler keeps the stream's deadline policy separate.
	time.Sleep(300 * time.Millisecond)
	f.api.recent.RecordChange(telemetry.Change{Revision: 2, Action: "imported"})
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("stream expired after the short HTTP deadline: %v", err)
		}
		if line == "event: configuration_changed\n" {
			break
		}
	}
	f.api.StopStreams()
	if _, err := io.Copy(io.Discard, lines); err != nil {
		t.Fatalf("stream did not end cleanly: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
}

type streamPipe struct{ net.Conn }

func (streamPipe) RemoteAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 12345} }

type streamPipeListener struct {
	conn   chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func (l *streamPipeListener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.conn:
		return conn, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}
func (l *streamPipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}
func (l *streamPipeListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8082}
}
