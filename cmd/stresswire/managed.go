package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/control"
	"github.com/stresswire/stresswire/internal/httpserver"
	"github.com/stresswire/stresswire/internal/management"
	"github.com/stresswire/stresswire/internal/proxy"
	"github.com/stresswire/stresswire/internal/storage"
	"github.com/stresswire/stresswire/internal/telemetry"
)

type managedOptions struct {
	database    string
	listen      string
	tokenFile   string
	requestLogs bool
}

func serveManaged(ctx context.Context, opts managedOptions, doc config.Document, cfg config.Server, logger *slog.Logger) (result error) {
	if !management.LoopbackAddress(opts.listen) {
		return errors.New("management listener must be a numeric loopback address and a nonzero port")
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

	startup, cancelStartup := context.WithTimeout(ctx, 10*time.Second)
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
	cancelStartup()

	api := management.New(managementListener.Addr().String(), token, controller, recorder, recent, logger)
	httpManagement := &http.Server{
		Handler: api, DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout: 2 * time.Second, ReadTimeout: 5 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10,
		ErrorLog: httpserver.ErrorLog(logger),
	}
	serving, stop := context.WithCancel(ctx)
	defer stop()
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
	logCounts(logger, recorder.Counts())
	return result
}
