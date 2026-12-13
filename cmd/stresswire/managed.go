package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/control"
	"github.com/fdasabino/stresswire/internal/httpserver"
	"github.com/fdasabino/stresswire/internal/management"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/resilience"
	"github.com/fdasabino/stresswire/internal/storage"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

const managedStartupTimeout = 10 * time.Second

type managedOptions struct {
	database    string
	listen      string
	tokenFile   string
	requestLogs bool
	testTargets string
}

func serveManaged(ctx context.Context, opts managedOptions, doc config.Document, cfg config.Server, logger *slog.Logger) (result error) {
	if !management.LoopbackAddress(opts.listen) {
		return errors.New("management listener must be a numeric loopback address and a nonzero port")
	}
	var targets map[string]url.URL
	if opts.testTargets != "" {
		var err error
		targets, err = resilience.LoadTargets(opts.testTargets)
		if err != nil {
			return err
		}
		for _, address := range targets {
			if address.Host == opts.listen || address.Host == cfg.Listen {
				return errors.New("test targets must be application listeners separate from Stresswire")
			}
		}
	}
	proxyListener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen for proxy: %w", err)
	}
	defer proxyListener.Close()
	managementListener, err := net.Listen("tcp", opts.listen)
	if err != nil {
		return fmt.Errorf("listen for management: %w", err)
	}
	defer managementListener.Close()

	startup, cancelStartup := context.WithTimeout(ctx, managedStartupTimeout)
	defer cancelStartup()
	store, err := storage.Open(startup, opts.database)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, store.Close()) }()

	tokenPath := opts.tokenFile
	if tokenPath == "" {
		tokenPath = filepath.Join(filepath.Dir(opts.database), "management.token")
	}
	token, err := management.LoadOrCreateToken(tokenPath)
	if err != nil {
		return err
	}
	recent := &telemetry.Recent{}
	var requestLogger *slog.Logger
	if opts.requestLogs {
		requestLogger = logger
	}
	recorder := telemetry.NewWithEvents(requestLogger, recent)
	controller, handler, err := control.New(startup, store, doc, recorder, recent)
	if err != nil {
		return err
	}
	if err := store.RecoverRuns(startup); err != nil {
		return fmt.Errorf("recover resilience runs: %w", err)
	}
	cancelStartup()

	serving, stop := context.WithCancel(ctx)
	defer stop()
	runner := resilience.NewRunner(serving, store, handler, func() (config.Document, uint64) {
		view := controller.View()
		return view.Document, view.Revision.ID
	}, targets, recent, logger)
	buildInfo, _ := debug.ReadBuildInfo()
	api := management.New(managementListener.Addr().String(), token, executableVersion(buildInfo), controller, recorder, recent, logger)
	api.MountResilience(store, runner)
	httpManagement := &http.Server{
		Handler: api, DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog: httpserver.ErrorLog(logger),
	}
	stopStreaming := context.AfterFunc(serving, api.StopStreams)
	defer stopStreaming()
	done := make(chan error, 2)
	go func() {
		done <- proxy.Serve(serving, proxyListener, cfg, handler, logger)
	}()
	go func() {
		done <- httpserver.Serve(serving, managementListener, httpManagement, cfg.ShutdownTimeout)
	}()
	logger.Info("proxy listening", "address", proxyListener.Addr().String())
	logger.Info("management listening", "address", managementListener.Addr().String())
	select {
	case <-controller.Fatal():
		stop()
		result = errors.Join(errors.New("configuration commit outcome unknown; restart to recover committed state"), <-done, <-done)
	case result = <-done:
		stop()
		result = errors.Join(result, <-done)
	}
	drain, cancelDrain := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelDrain()
	result = errors.Join(result, runner.Shutdown(drain))
	logCounts(logger, recorder.Counts())
	return result
}
