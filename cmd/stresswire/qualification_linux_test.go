package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime/metrics"
	"syscall"
	"testing"
	"time"
)

// TestQualificationCompanion runs the normal command in a separate test process.
// It has no production entry point. The external observer signals once per
// sample to avoid forcing collection or exposing profiling over the network.
func TestQualificationCompanion(t *testing.T) {
	if flag.NArg() == 0 || flag.Arg(0) != "b2-companion" {
		t.Skip("requires isolated qualification arguments")
	}
	ctx, stop := signal.NotifyContext(t.Context(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	requests := make(chan os.Signal, 1)
	signal.Notify(requests, syscall.SIGUSR1)
	defer signal.Stop(requests)
	done := make(chan struct{})
	go func() {
		defer close(done)
		readings := []metrics.Sample{{Name: "/gc/heap/live:bytes"}, {Name: "/sched/goroutines:goroutines"}}
		for {
			select {
			case <-ctx.Done():
				return
			case <-requests:
				start := time.Now()
				metrics.Read(readings)
				fmt.Printf("sample %d %d %d\n", readings[0].Value.Uint64(), readings[1].Value.Uint64(), time.Since(start).Nanoseconds())
			}
		}
	}()
	code := cli(ctx, flag.Args()[1:], os.Stdout, os.Stderr)
	stop()
	<-done
	if code != ok {
		t.Fatalf("managed command returned %d", code)
	}
}
