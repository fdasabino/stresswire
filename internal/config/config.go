package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/stresswire/stresswire/internal/faults"
	"github.com/stresswire/stresswire/internal/rules"
	"github.com/stresswire/stresswire/internal/security"
	"go.yaml.in/yaml/v3"
)

const MaxDocumentSize = 1 << 20

type Config struct {
	Server   Server
	Services []Service
	LogLevel string
}

type Server struct {
	Listen                string
	ReadHeaderTimeout     time.Duration
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	IdleTimeout           time.Duration
	ShutdownTimeout       time.Duration
	MaxConcurrentRequests int
}

type Service struct {
	Name     string
	Route    string
	Upstream url.URL
	Timeout  time.Duration
	Scenario *rules.Scenario
}

// Document contains operator-authored configuration, independent of runtime state.
type Document struct {
	Startup   `yaml:",inline"`
	Services  []ServiceDefinition  `yaml:"services" json:"services"`
	Scenarios []ScenarioDefinition `yaml:"scenarios,omitempty" json:"scenarios"`
}

type Startup struct {
	Server  ServerDefinition  `yaml:"server,omitempty" json:"server"`
	Logging LoggingDefinition `yaml:"logging,omitempty" json:"logging"`
}

type ServerDefinition struct {
	Listen                *string        `yaml:"listen,omitempty" json:"listen,omitempty"`
	ReadHeaderTimeout     *time.Duration `yaml:"read_header_timeout,omitempty" json:"read_header_timeout,omitempty"`
	ReadTimeout           *time.Duration `yaml:"read_timeout,omitempty" json:"read_timeout,omitempty"`
	WriteTimeout          *time.Duration `yaml:"write_timeout,omitempty" json:"write_timeout,omitempty"`
	IdleTimeout           *time.Duration `yaml:"idle_timeout,omitempty" json:"idle_timeout,omitempty"`
	ShutdownTimeout       *time.Duration `yaml:"shutdown_timeout,omitempty" json:"shutdown_timeout,omitempty"`
	MaxConcurrentRequests *int           `yaml:"max_concurrent_requests,omitempty" json:"max_concurrent_requests,omitempty"`
}

type LoggingDefinition struct {
	Level *string `yaml:"level,omitempty" json:"level,omitempty"`
}

type ServiceDefinition struct {
	Name     string         `yaml:"name" json:"name"`
	Route    string         `yaml:"route" json:"route"`
	Upstream string         `yaml:"upstream" json:"upstream"`
	Timeout  *time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty"`
}

type ScenarioDefinition struct {
	Name    string           `yaml:"name" json:"name"`
	Service string           `yaml:"service" json:"service"`
	Enabled bool             `yaml:"enabled,omitempty" json:"enabled"`
	Seed    *int64           `yaml:"seed,omitempty" json:"seed,omitempty,string"`
	Rules   []RuleDefinition `yaml:"rules" json:"rules"`
}

type RuleDefinition struct {
	Match rules.Match       `yaml:"match,omitempty" json:"match,omitempty"`
	Fault faults.Definition `yaml:"fault" json:"fault"`
}

var ErrActivationConflict = errors.New("scenario activation conflict")

func LoadDocument(path string) (Document, error) {
	file, err := os.Open(path)
	if err != nil {
		return Document{}, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()
	doc, err := ParseDocument(file)
	if err != nil {
		return Document{}, fmt.Errorf("config %q: %w", path, err)
	}
	return doc, nil
}

func Load(path string) (Config, error) {
	doc, err := LoadDocument(path)
	if err != nil {
		return Config{}, err
	}
	cfg, err := doc.Compile(false)
	if err != nil {
		return Config{}, fmt.Errorf("config %q: %w", path, err)
	}
	return cfg, nil
}

func Parse(r io.Reader) (Config, error) {
	doc, err := ParseDocument(r)
	if err != nil {
		return Config{}, err
	}
	return doc.Compile(false)
}

func ParseDocument(r io.Reader) (Document, error) {
	var doc Document
	err := DecodeYAML(r, MaxDocumentSize, &doc)
	return doc, err
}

// DecodeYAML parses one bounded mapping using the project YAML input rules.
func DecodeYAML(r io.Reader, limit int64, target any) error {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return fmt.Errorf("read YAML: %w", err)
	}
	if int64(len(data)) > limit {
		if limit == MaxDocumentSize {
			return errors.New("YAML must be at most 1 MiB")
		}
		return fmt.Errorf("YAML must be at most %d bytes", limit)
	}

	nodes := yaml.NewDecoder(bytes.NewReader(data))
	var root, extra yaml.Node
	if err := nodes.Decode(&root); err != nil {
		return fmt.Errorf("decode YAML: %w", err)
	}
	if len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("YAML document must be a mapping")
	}
	if err := validateNode(root.Content[0], 0); err != nil {
		return err
	}
	if err := nodes.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return fmt.Errorf("decode trailing YAML: %w", err)
		}
		return fmt.Errorf("expected exactly one YAML document")
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode YAML fields: %w", err)
	}
	return nil
}

func validateNode(node *yaml.Node, depth int) error {
	if depth > 32 {
		return fmt.Errorf("YAML line %d exceeds the maximum nesting depth of 32", node.Line)
	}
	if node.Anchor != "" || node.Kind == yaml.AliasNode || node.Tag == "!!merge" {
		return fmt.Errorf("YAML line %d uses an anchor, alias or merge key", node.Line)
	}
	if node.Tag == "!!null" {
		return fmt.Errorf("YAML line %d contains null; omit optional fields or provide a value", node.Line)
	}
	for _, child := range node.Content {
		if err := validateNode(child, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (d Startup) Compile() (Config, error) {
	server := Server{
		Listen:                valueOr(d.Server.Listen, "127.0.0.1:8080"),
		ReadHeaderTimeout:     valueOr(d.Server.ReadHeaderTimeout, 5*time.Second),
		ReadTimeout:           valueOr(d.Server.ReadTimeout, 30*time.Second),
		WriteTimeout:          valueOr(d.Server.WriteTimeout, 35*time.Second),
		IdleTimeout:           valueOr(d.Server.IdleTimeout, 60*time.Second),
		ShutdownTimeout:       valueOr(d.Server.ShutdownTimeout, 10*time.Second),
		MaxConcurrentRequests: valueOr(d.Server.MaxConcurrentRequests, 128),
	}
	if !security.ListenAddress(server.Listen) {
		return Config{}, fmt.Errorf("server.listen must be a numeric IP and port from 1 to 65535")
	}
	for _, field := range []struct {
		name  string
		value time.Duration
	}{
		{"read_header_timeout", server.ReadHeaderTimeout},
		{"read_timeout", server.ReadTimeout},
		{"write_timeout", server.WriteTimeout},
		{"idle_timeout", server.IdleTimeout},
		{"shutdown_timeout", server.ShutdownTimeout},
	} {
		if !validDuration(field.value) {
			return Config{}, fmt.Errorf("server.%s must be positive and at most 5m", field.name)
		}
	}
	if server.ReadHeaderTimeout > server.ReadTimeout {
		return Config{}, fmt.Errorf("server.read_header_timeout must be at most server.read_timeout")
	}
	if server.MaxConcurrentRequests < 1 || server.MaxConcurrentRequests > 1024 {
		return Config{}, fmt.Errorf("server.max_concurrent_requests must be between 1 and 1024")
	}
	cfg := Config{Server: server, LogLevel: valueOr(d.Logging.Level, "info")}
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return Config{}, fmt.Errorf("logging.level must be debug, info, warn or error")
	}
	return cfg, nil
}

func (d Document) Compile(managed bool) (Config, error) {
	cfg, err := d.Startup.Compile()
	if err != nil {
		return Config{}, err
	}
	if len(d.Services) == 0 && !managed {
		return Config{}, fmt.Errorf("services must contain between 1 and 128 entries")
	}
	if len(d.Services) > 128 {
		return Config{}, fmt.Errorf("services must contain between 1 and 128 entries")
	}
	if len(d.Scenarios) > 128 {
		return Config{}, fmt.Errorf("scenarios must contain at most 128 entries")
	}
	serviceIndex := make(map[string]int, len(d.Services))
	routes := make(map[string]bool, len(d.Services))
	for i, service := range d.Services {
		if !identifier(service.Name) {
			return Config{}, fmt.Errorf("services[%d].name must be a lowercase identifier", i)
		}
		if _, exists := serviceIndex[service.Name]; exists {
			return Config{}, fmt.Errorf("services[%d].name duplicates %q", i, service.Name)
		}
		if !canonicalPath(service.Route) || (service.Route != "/" && strings.HasSuffix(service.Route, "/")) {
			return Config{}, fmt.Errorf("services[%d].route must be a canonical absolute path with no trailing slash except for /", i)
		}
		if routes[service.Route] {
			return Config{}, fmt.Errorf("services[%d].route duplicates another route", i)
		}
		target, err := security.Upstream(service.Upstream)
		if err != nil {
			return Config{}, fmt.Errorf("services[%d].upstream: %w", i, err)
		}
		timeout := valueOr(service.Timeout, 10*time.Second)
		if !validDuration(timeout) {
			return Config{}, fmt.Errorf("services[%d].timeout must be positive and at most 5m", i)
		}
		cfg.Services = append(cfg.Services, Service{service.Name, service.Route, *target, timeout, nil})
		serviceIndex[service.Name] = i
		routes[service.Route] = true
	}

	names := make(map[string]bool, len(d.Scenarios))
	for i, scenario := range d.Scenarios {
		if !identifier(scenario.Name) {
			return Config{}, fmt.Errorf("scenarios[%d].name must be a lowercase identifier", i)
		}
		if names[scenario.Name] {
			return Config{}, fmt.Errorf("scenarios[%d].name duplicates %q", i, scenario.Name)
		}
		names[scenario.Name] = true
		index, exists := serviceIndex[scenario.Service]
		if !exists {
			return Config{}, fmt.Errorf("scenarios[%d].service must identify a configured service", i)
		}
		if scenario.Enabled && cfg.Services[index].Scenario != nil {
			return Config{}, fmt.Errorf("scenarios[%d].enabled conflicts with another enabled scenario for service %q: %w", i, scenario.Service, ErrActivationConflict)
		}
		if len(scenario.Rules) < 1 || len(scenario.Rules) > 256 {
			return Config{}, fmt.Errorf("scenarios[%d].rules must contain between 1 and 256 entries", i)
		}
		compiled := make([]rules.Rule, 0, len(scenario.Rules))
		for j, rule := range scenario.Rules {
			if !validMethod(rule.Match.Method) {
				return Config{}, fmt.Errorf("scenarios[%d].rules[%d].match.method must be an uppercase HTTP token", i, j)
			}
			if rule.Match.Path != "" && !security.SafePath(rule.Match.Path, "") {
				return Config{}, fmt.Errorf("scenarios[%d].rules[%d].match.path must be a safe decoded absolute path", i, j)
			}
			fault, err := faults.Compile(rule.Fault)
			if err != nil {
				return Config{}, fmt.Errorf("scenarios[%d].rules[%d].fault: %w", i, j, err)
			}
			compiled = append(compiled, rules.Rule{Match: rule.Match, Fault: fault})
		}
		if scenario.Enabled {
			cfg.Services[index].Scenario = rules.NewScenario(scenario.Name, scenario.Seed, compiled)
		}
	}
	return cfg, nil
}

func valueOr[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}

func validDuration(d time.Duration) bool {
	return d > 0 && d <= 5*time.Minute
}

func identifier(s string) bool {
	if len(s) == 0 || len(s) > 63 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func canonicalPath(path string) bool {
	if len(path) > 256 || !security.SafePath(path, path) {
		return false
	}
	for _, c := range path {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/-._~", c)) {
			return false
		}
	}
	return true
}

func validMethod(method string) bool {
	if len(method) > 32 {
		return false
	}
	for _, c := range method {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_`|~", c)) {
			return false
		}
	}
	return true
}

// YAML encodes a portable document within the same bound used by the parser.
func (d Document) YAML() ([]byte, error) {
	data, err := yaml.Marshal(d)
	if err != nil {
		return nil, fmt.Errorf("encode YAML: %w", err)
	}
	if len(data) > MaxDocumentSize {
		return nil, fmt.Errorf("encoded YAML must be at most 1 MiB")
	}
	return data, nil
}
