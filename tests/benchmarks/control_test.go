package benchmarks

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/control"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/storage"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func BenchmarkEventRecording(b *testing.B) {
	for _, test := range []struct {
		name      string
		retention bool
		logging   bool
		file      bool
	}{
		{name: "counters"},
		{name: "full_ring", retention: true},
		{name: "full_ring_and_json_log", retention: true, logging: true},
		{name: "full_ring_and_json_log_file", retention: true, logging: true, file: true},
	} {
		b.Run(test.name, func(b *testing.B) {
			var recent *telemetry.Recent
			if test.retention {
				recent = &telemetry.Recent{}
			}
			var logger *slog.Logger
			if test.logging {
				var sink io.Writer = io.Discard
				if test.file {
					logFile, err := os.Create(filepath.Join(b.TempDir(), "synthetic.jsonl"))
					if err != nil {
						b.Fatal(err)
					}
					defer logFile.Close()
					sink = logFile
				}
				logger = slog.New(slog.NewJSONHandler(sink, nil))
			}
			recorder := telemetry.NewWithEvents(logger, recent)
			event := telemetry.Event{Service: "synthetic", Method: "GET", Path: "/sample/[redacted]", Status: 200, Outcome: telemetry.Forwarded, Forwarded: true}
			if recent != nil {
				for range telemetry.EventCapacity {
					recorder.Record(event)
				}
			}
			for b.Loop() {
				event.ID = recorder.Start()
				recorder.Record(event)
			}
		})
	}
}

func BenchmarkSnapshotPublication(b *testing.B) {
	cfg, err := config.Parse(strings.NewReader("services: [{name: bank, route: /bank, upstream: 'http://localhost:9000'}]\n"))
	if err != nil {
		b.Fatal(err)
	}
	handler := proxy.New(cfg, telemetry.New(nil))
	defer handler.CloseIdleConnections()
	b.Run("publish", func(b *testing.B) {
		snapshot := handler.Prepare(cfg, 1)
		for b.Loop() {
			handler.Publish(snapshot)
		}
	})
	b.Run("prepare_and_publish", func(b *testing.B) {
		for b.Loop() {
			handler.Publish(handler.Prepare(cfg, 1))
		}
	})
}

func BenchmarkManagedCommit(b *testing.B) {
	dir := filepath.Join(b.TempDir(), "private")
	if err := os.Mkdir(dir, 0o700); err != nil {
		b.Fatal(err)
	}
	db, err := storage.Open(b.Context(), filepath.Join(dir, "catalog.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	doc, err := config.ParseDocument(strings.NewReader(`
services:
- {name: bank, route: /bank, upstream: 'http://127.0.0.1:9000'}
scenarios:
- name: faults
  service: bank
  seed: 42
  rules:
  - fault: {type: latency, duration: 5ms, probability: 0.3}
`))
	if err != nil {
		b.Fatal(err)
	}
	recent := &telemetry.Recent{}
	controller, handler, err := control.New(b.Context(), db, doc, telemetry.New(nil), recent)
	if err != nil {
		b.Fatal(err)
	}
	defer handler.CloseIdleConnections()
	for b.Loop() {
		rev := controller.View().Revision.ID
		_, err := controller.Mutate(b.Context(), rev, "scenario_toggled", "faults", func(doc *config.Document) error {
			doc.Scenarios[0].Enabled = !doc.Scenarios[0].Enabled
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}
