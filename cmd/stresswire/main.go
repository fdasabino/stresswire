package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/proxy"
	"github.com/stresswire/stresswire/internal/telemetry"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stderr); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("stresswire stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, output io.Writer) error {
	flags := flag.NewFlagSet("stresswire", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "path to the YAML configuration file")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *configPath == "" || flags.NArg() != 0 {
		return errors.New("usage: stresswire -config path/to/stresswire.yaml")
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return fmt.Errorf("set log level: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level}))
	recorder := telemetry.New(logger)
	handler := proxy.New(cfg, recorder)
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Server.Listen, err)
	}
	logger.Info("proxy listening", "address", listener.Addr().String())
	err = proxy.Serve(ctx, listener, cfg.Server, handler, logger)
	counts := recorder.Counts()
	logger.Info("proxy stopped",
		"total_requests", counts.TotalRequests,
		"forwarded_requests", counts.ForwardedRequests,
		"injected_faults", counts.InjectedFaults,
		"upstream_errors", counts.UpstreamErrors,
		"cancelled_requests", counts.CancelledRequests,
	)
	return err
}
