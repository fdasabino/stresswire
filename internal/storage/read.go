package storage

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/stresswire/stresswire/internal/config"
)

// Load reads the catalog at startup, before management traffic is admitted.
func (s *Store) Load(ctx context.Context) (config.Document, Revision, error) {
	history, err := s.History(ctx, 0, 1)
	if err != nil || len(history) == 0 {
		return config.Document{}, Revision{}, err
	}
	services, err := readRows(ctx, s.db, "SELECT name, route, upstream, timeout_ns FROM services ORDER BY ordinal", scanService)
	if err != nil {
		return config.Document{}, Revision{}, fmt.Errorf("load services: %w", err)
	}
	scenarios, err := readRows(ctx, s.db, "SELECT name, service, enabled, seed FROM scenarios ORDER BY ordinal", scanScenario)
	if err != nil {
		return config.Document{}, Revision{}, fmt.Errorf("load scenarios: %w", err)
	}
	rules, err := readRows(ctx, s.db, "SELECT scenario, method, path, fault FROM fault_rules ORDER BY scenario, ordinal", scanRule)
	if err != nil {
		return config.Document{}, Revision{}, fmt.Errorf("load rules: %w", err)
	}
	byName := make(map[string][]config.RuleDefinition, len(scenarios))
	for _, rule := range rules {
		byName[rule.scenario] = append(byName[rule.scenario], rule.definition)
	}
	for i := range scenarios {
		scenarios[i].Rules = byName[scenarios[i].Name]
	}
	return config.Document{Services: services, Scenarios: scenarios}, history[0], nil
}

func (s *Store) History(ctx context.Context, before uint64, limit int) ([]Revision, error) {
	if before == 0 {
		before = MaxRevision + 1
	}
	revisions, err := readRows(ctx, s.db, "SELECT id, changed_at, action, resource FROM revisions WHERE id < ? ORDER BY id DESC LIMIT ?", scanRevision, before, limit)
	if err != nil {
		return nil, fmt.Errorf("load revisions: %w", err)
	}
	return revisions, nil
}

func readRows[T any](ctx context.Context, db *sql.DB, query string, scan func(*sql.Rows) (T, error), args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func scanService(rows *sql.Rows) (config.ServiceDefinition, error) {
	var service config.ServiceDefinition
	err := rows.Scan(&service.Name, &service.Route, &service.Upstream, &service.Timeout)
	return service, err
}

func scanScenario(rows *sql.Rows) (config.ScenarioDefinition, error) {
	var scenario config.ScenarioDefinition
	err := rows.Scan(&scenario.Name, &scenario.Service, &scenario.Enabled, &scenario.Seed)
	return scenario, err
}

type storedRule struct {
	scenario   string
	definition config.RuleDefinition
}

func scanRule(rows *sql.Rows) (storedRule, error) {
	var rule storedRule
	var fault string
	if err := rows.Scan(&rule.scenario, &rule.definition.Match.Method, &rule.definition.Match.Path, &fault); err != nil {
		return rule, err
	}
	err := json.Unmarshal([]byte(fault), &rule.definition.Fault, config.JSONOptions())
	return rule, err
}

func scanRevision(rows *sql.Rows) (Revision, error) {
	var rev Revision
	var changed string
	if err := rows.Scan(&rev.ID, &changed, &rev.Action, &rev.Resource); err != nil {
		return rev, err
	}
	var err error
	rev.ChangedAt, err = time.Parse(time.RFC3339Nano, changed)
	return rev, err
}
