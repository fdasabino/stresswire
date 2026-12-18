package storage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/proxy"
	"github.com/fdasabino/stresswire/internal/resilience"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

const crashExit = 77

func TestStorageRecoveryAfterProcessExit(t *testing.T) {
	for _, test := range []struct {
		phase    string
		revision uint64
		route    string
	}{
		{"uncommitted", 1, "/before"},
		{"committed", 2, "/after"},
		{"queued-run", 1, "/before"},
		{"interrupted-run", 1, "/before"},
	} {
		t.Run(test.phase, func(t *testing.T) {
			path := filepath.Join(privateDir(t), "crash.db")
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			child := exec.CommandContext(ctx, exe, "-test.run=^TestStorageCrashFixture$")
			child.Env = append(os.Environ(), "STRESSWIRE_CRASH_DATABASE="+path, "STRESSWIRE_CRASH_PHASE="+test.phase)
			output, err := child.CombinedOutput()
			var exited *exec.ExitError
			if !errors.As(err, &exited) || exited.ExitCode() != crashExit {
				t.Fatalf("fixture did not reach its crash boundary: %v\n%s", err, output)
			}
			store := openTestStore(t, path)
			defer store.Close()
			doc, revision, err := store.Load(t.Context())
			if err != nil || revision.ID != test.revision || len(doc.Services) != 1 || doc.Services[0].Route != test.route {
				t.Fatalf("restored wrong catalog: revision=%d services=%d error=%v", revision.ID, len(doc.Services), err)
			}
			if test.phase == "interrupted-run" || test.phase == "queued-run" {
				if err := store.RecoverRuns(t.Context()); err != nil {
					t.Fatal(err)
				}
				run, err := store.Run(t.Context(), 1)
				if err != nil || run.State != resilience.ExecutionError || run.Cleanup != "released_on_restart" ||
					run.Reason != "process_interrupted" {
					t.Fatalf("invalid interrupted-run recovery: %+v %v", run, err)
				}
				suite, err := store.Suite(t.Context(), run.Suite)
				if err != nil {
					t.Fatal(err)
				}
				next := newStoredRun(suite)
				if err := store.EnqueueRun(t.Context(), &next); err != nil || next.ID != 2 {
					t.Fatalf("recovered slot: id=%d err=%v", next.ID, err)
				}
			}
		})
	}
}

func TestStorageCrashFixture(t *testing.T) {
	path := os.Getenv("STRESSWIRE_CRASH_DATABASE")
	if path == "" {
		return
	}
	store := openTestStore(t, path)
	// Hold actual forwards across each crash boundary. The child exits without
	// draining them, leaving SQLite to recover the acknowledged state.
	const workers = 16
	entered := make(chan struct{}, workers)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-r.Context().Done()
	}))
	defer upstream.Close()
	doc := config.Document{Services: []config.ServiceDefinition{{Name: "synthetic", Route: "/before", Upstream: upstream.URL}}}
	now := time.Now().UTC()
	if err := store.Commit(t.Context(), 0, doc, Revision{ID: 1, ChangedAt: now, Action: "initialised"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := doc.Compile(true)
	if err != nil {
		t.Fatal(err)
	}
	handler := proxy.New(cfg, telemetry.New(nil))
	handler.Publish(handler.Prepare(cfg, 1))
	live := httptest.NewServer(handler)
	defer live.CloseClientConnections()
	for range workers {
		go func() {
			if resp, err := live.Client().Get(live.URL + "/before"); err == nil {
				resp.Body.Close()
			}
		}()
	}
	deadline := time.After(5 * time.Second)
	for range workers {
		select {
		case <-entered:
		case <-deadline:
			t.Fatal("proxy did not dispatch the crash workload")
		}
	}
	phase := os.Getenv("STRESSWIRE_CRASH_PHASE")
	switch phase {
	case "uncommitted":
		tx, err := store.db.BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.ExecContext(t.Context(), "UPDATE services SET route = '/uncommitted'"); err != nil {
			t.Fatal(err)
		}
	case "committed":
		doc.Services[0].Route = "/after"
		next, err := doc.Compile(true)
		if err != nil {
			t.Fatal(err)
		}
		handler.Prepare(next, 2) // Deliberately exit between Commit and Publish.
		if err := store.Commit(t.Context(), 1, doc, Revision{ID: 2, ChangedAt: now, Action: "imported"}); err != nil {
			t.Fatal(err)
		}
	case "queued-run", "interrupted-run":
		suite, err := store.WriteSuite(t.Context(), resilience.Suite{Version: 1, ID: "synthetic"}, 0)
		if err != nil {
			t.Fatal(err)
		}
		run := newStoredRun(suite)
		if err := store.EnqueueRun(t.Context(), &run); err != nil {
			t.Fatal(err)
		}
		if phase == "queued-run" {
			break
		}
		run.State, run.StartedAt = resilience.Running, now
		if err := store.SaveRun(t.Context(), run); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("unknown synthetic crash boundary")
	}
	os.Exit(crashExit)
}
