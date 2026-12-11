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
	code := cli(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(int(code))
}

func run(ctx context.Context, args []string, output io.Writer) error {
	flags := flag.NewFlagSet("stresswire", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "YAML settings and optional initial managed catalog")
	var managed managedOptions
	flags.StringVar(&managed.database, "db", "", "SQLite path, enabling managed mode")
	flags.StringVar(&managed.listen, "management-listen", "127.0.0.1:8082", "numeric loopback management address")
	flags.StringVar(&managed.tokenFile, "token-file", "", "management token path (default: management.token beside the database)")
	flags.StringVar(&managed.testTargets, "test-targets", "", "startup YAML allowlist of applications under test")
	flags.StringVar(&managed.testTargets, "targets", "", "alias for --test-targets")
	flags.BoolVar(&managed.requestLogs, "managed-request-logs", false, "log each managed-mode proxy request")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return invalid(err)
	}
	if flags.NArg() != 0 || (*configPath == "" && managed.database == "") {
		return invalid(errors.New("usage: stresswire -config path/to/stresswire.yaml or stresswire -db private-dir/stresswire.db [-config path/to/bootstrap.yaml]"))
	}
	var managementFlags bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "management-listen" || f.Name == "token-file" || f.Name == "managed-request-logs" || f.Name == "test-targets" || f.Name == "targets" {
			managementFlags = true
		}
	})
	if managed.database == "" && managementFlags {
		return invalid(errors.New("management flags require -db"))
	}
	var doc config.Document
	if *configPath != "" {
		var err error
		doc, err = config.LoadDocument(*configPath)
		if err != nil {
			if managed.database != "" {
				return invalid(errors.New("could not read managed bootstrap YAML; check the file and configuration syntax"))
			}
			return invalid(err)
		}
	}
	var cfg config.Config
	var err error
	if managed.database == "" {
		cfg, err = doc.Compile(false)
	} else {
		cfg, err = doc.Startup.Compile()
	}
	if err != nil {
		return invalid(fmt.Errorf("validate startup configuration: %w", err))
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		return fmt.Errorf("set log level: %w", err)
	}
	logger := slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: level}))
	if managed.database != "" {
		return serveManaged(ctx, managed, doc, cfg.Server, logger)
	}
	recorder := telemetry.New(logger)
	handler := proxy.New(cfg, recorder)
	listener, err := net.Listen("tcp", cfg.Server.Listen)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Server.Listen, err)
	}
	logger.Info("proxy listening", "address", listener.Addr().String())
	err = proxy.Serve(ctx, listener, cfg.Server, handler, logger)
	logCounts(logger, recorder.Counts())
	return err
}

func logCounts(logger *slog.Logger, counts telemetry.Counts) {
	logger.Info("proxy stopped",
		"total_requests", counts.TotalRequests,
		"forwarded_requests", counts.ForwardedRequests,
		"injected_faults", counts.InjectedFaults,
		"upstream_errors", counts.UpstreamErrors,
		"cancelled_requests", counts.CancelledRequests,
	)
}
