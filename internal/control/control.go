// Package control owns validation, persistence and publication of managed configuration.
package control

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync/atomic"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/proxy"
	"github.com/stresswire/stresswire/internal/rules"
	"github.com/stresswire/stresswire/internal/storage"
	"github.com/stresswire/stresswire/internal/telemetry"
)

var (
	ErrInvalid  = errors.New("invalid configuration")
	ErrConflict = errors.New("configuration conflict")
	ErrNotFound = errors.New("resource not found")
	ErrStorage  = errors.New("configuration storage failed")
)

// State and everything reachable from it are read-only after publication.
type State struct {
	Document config.Document
	Revision storage.Revision
	YAML     []byte
	runtime  config.Config
}

type Control struct {
	store   *storage.Store
	proxy   *proxy.Handler
	recent  *telemetry.Recent
	startup config.Startup
	state   atomic.Pointer[State]
	writer  chan struct{}
	fatal   chan struct{}
}

func New(ctx context.Context, store *storage.Store, bootstrap config.Document, recorder *telemetry.Recorder, recent *telemetry.Recent) (*Control, *proxy.Handler, error) {
	doc, revision, err := store.Load(ctx)
	if err != nil {
		return nil, nil, err
	}
	startup, err := bootstrap.Startup.Compile()
	if err != nil {
		return nil, nil, err
	}
	c := &Control{store: store, recent: recent, startup: effectiveStartup(startup), writer: make(chan struct{}, 1), fatal: make(chan struct{})}
	initialise := revision.ID == 0
	if initialise {
		doc = bootstrap
		revision = storage.Revision{ID: 1, ChangedAt: time.Now().UTC(), Action: "initialised"}
	}
	next, err := c.prepare(doc, revision, nil)
	if err != nil {
		return nil, nil, err
	}
	c.proxy = proxy.New(startup, recorder)
	snapshot := c.proxy.Prepare(next.runtime, revision.ID)
	if initialise {
		if err := store.Commit(ctx, 0, next.Document, revision); err != nil {
			return nil, nil, err
		}
	}
	c.proxy.Publish(snapshot)
	c.state.Store(next)
	return c, c.proxy, nil
}

func effectiveStartup(cfg config.Config) config.Startup {
	return config.Startup{
		Server: config.ServerDefinition{
			Listen:                new(cfg.Server.Listen),
			ReadHeaderTimeout:     new(cfg.Server.ReadHeaderTimeout),
			ReadTimeout:           new(cfg.Server.ReadTimeout),
			WriteTimeout:          new(cfg.Server.WriteTimeout),
			IdleTimeout:           new(cfg.Server.IdleTimeout),
			ShutdownTimeout:       new(cfg.Server.ShutdownTimeout),
			MaxConcurrentRequests: new(cfg.Server.MaxConcurrentRequests),
		},
		Logging: config.LoggingDefinition{Level: new(cfg.LogLevel)},
	}
}

func (c *Control) View() *State {
	return c.state.Load()
}

// Fatal closes when the durable revision cannot be determined. The process
// must stop and reconstruct its runtime snapshot from SQLite on restart.
func (c *Control) Fatal() <-chan struct{} {
	return c.fatal
}

func (c *Control) History(ctx context.Context, before uint64, limit int) ([]storage.Revision, error) {
	// Pin the query to the published revision. A committed, unpublished
	// revision must not be visible to management readers.
	if afterPublished := c.View().Revision.ID + 1; before == 0 || before > afterPublished {
		before = afterPublished
	}
	revisions, err := c.store.History(ctx, before, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	return revisions, nil
}

// ValidateImport verifies that the document can be published with these startup settings.
func (c *Control) ValidateImport(doc config.Document) error {
	if err := c.checkStartup(doc.Startup); err != nil {
		return err
	}
	_, err := c.prepare(doc, storage.Revision{}, nil)
	return err
}

func (c *Control) Import(ctx context.Context, expected uint64, doc config.Document) (*State, error) {
	return c.Mutate(ctx, expected, "imported", "", func(next *config.Document) error {
		if err := c.checkStartup(doc.Startup); err != nil {
			return err
		}
		next.Services, next.Scenarios = doc.Services, doc.Scenarios
		return nil
	})
}

func (c *Control) checkStartup(requested config.Startup) error {
	actual, err := c.startup.Compile()
	if err != nil {
		return invalid(err)
	}
	supplied, err := requested.Compile()
	if err != nil {
		return invalid(err)
	}
	if (requested.Server != (config.ServerDefinition{}) && supplied.Server != actual.Server) ||
		(requested.Logging.Level != nil && supplied.LogLevel != actual.LogLevel) {
		return fmt.Errorf("%w: startup settings require a process restart", ErrInvalid)
	}
	return nil
}

// Mutate serialises edits and allows waiting writers to abandon the operation.
// The supplied edit can change the top-level catalog by replacing whole resources.
func (c *Control) Mutate(ctx context.Context, expected uint64, action, resource string, edit func(*config.Document) error) (*State, error) {
	select {
	case c.writer <- struct{}{}:
		defer func() { <-c.writer }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-c.fatal:
		return nil, ErrStorage
	default:
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	current := c.View()
	if expected != current.Revision.ID {
		return nil, storage.ErrRevision
	}
	doc := config.Document{
		Services:  slices.Clone(current.Document.Services),
		Scenarios: slices.Clone(current.Document.Scenarios),
	}
	if err := edit(&doc); err != nil {
		return nil, err
	}
	if slices.EqualFunc(doc.Services, current.Document.Services, same[config.ServiceDefinition]) &&
		slices.EqualFunc(doc.Scenarios, current.Document.Scenarios, same[config.ScenarioDefinition]) {
		return current, nil
	}
	if expected >= storage.MaxRevision {
		return nil, fmt.Errorf("%w: revision limit reached", ErrConflict)
	}
	revision := storage.Revision{ID: expected + 1, ChangedAt: time.Now().UTC(), Action: action, Resource: resource}
	next, err := c.prepare(doc, revision, current)
	if err != nil {
		return nil, err
	}
	snapshot := c.proxy.Prepare(next.runtime, revision.ID)
	if err := c.store.Commit(ctx, expected, next.Document, revision); err != nil {
		if errors.Is(err, storage.ErrRevision) {
			return nil, err
		}
		if errors.Is(err, storage.ErrUnknownCommit) {
			close(c.fatal)
		}
		return nil, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	// Always publish after a successful commit, even if the caller disconnected.
	c.proxy.Publish(snapshot)
	c.state.Store(next)
	c.recent.RecordChange(telemetry.Change{Revision: revision.ID, Action: revision.Action, Resource: revision.Resource})
	return next, nil
}

func (c *Control) prepare(doc config.Document, revision storage.Revision, previous *State) (*State, error) {
	doc.Startup = c.startup
	cfg, err := doc.Compile(true)
	if err != nil {
		if errors.Is(err, config.ErrActivationConflict) {
			return nil, fmt.Errorf("%w: %w", ErrConflict, err)
		}
		return nil, invalid(err)
	}
	if _, err := json.Marshal(doc, config.JSONOptions()); err != nil {
		return nil, fmt.Errorf("%w: managed configuration must be representable as UTF-8 JSON", ErrInvalid)
	}
	yaml, err := doc.YAML()
	if err != nil {
		return nil, invalid(err)
	}
	if previous != nil {
		preserveStreams(&cfg, doc, previous)
	}
	return &State{Document: doc, Revision: revision, YAML: yaml, runtime: cfg}, nil
}

func preserveStreams(cfg *config.Config, doc config.Document, previous *State) {
	oldDefs := make(map[string]config.ScenarioDefinition)
	oldRuntime := make(map[string]*rules.Scenario)
	for _, scenario := range previous.Document.Scenarios {
		if scenario.Enabled {
			oldDefs[scenario.Name] = scenario
		}
	}
	for _, service := range previous.runtime.Services {
		if service.Scenario != nil {
			oldRuntime[service.Scenario.Name] = service.Scenario
		}
	}
	for i, service := range cfg.Services {
		if service.Scenario == nil {
			continue
		}
		name := service.Scenario.Name
		next := slices.IndexFunc(doc.Scenarios, func(s config.ScenarioDefinition) bool { return s.Name == name })
		if next >= 0 && same(oldDefs[name], doc.Scenarios[next]) {
			cfg.Services[i].Scenario = oldRuntime[name]
		}
	}
}

func invalid(err error) error {
	return fmt.Errorf("%w: %w", ErrInvalid, err)
}

func same[T any](a, b T) bool {
	return reflect.DeepEqual(a, b)
}
