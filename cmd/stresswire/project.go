package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/resilience"
)

const starterConfig = `server: {listen: "127.0.0.1:8080"}
services:
  - {name: bank, route: /bank, upstream: "http://127.0.0.1:8092"}
scenarios:
  - name: banking-outage
    service: bank
    rules:
      - match: {method: GET, path: /balance}
        fault: {type: http_error, status: 503}
`

const starterTargets = `version: 1
targets:
  - {id: account-application, base_url: "http://127.0.0.1:8091"}
`

const starterSuite = `version: 1
id: account-resilience
tests:
  - id: fallback-and-recovery
    target: account-application
    scenario: banking-outage
    timeout: 5s
    steps:
      - kind: baseline
        method: GET
        path: /balance
        timeout: 1s
        assertions: [{type: status_equals, status: 200}]
      - kind: activate
      - kind: request
        method: GET
        path: /balance
        timeout: 1s
        observe_for: 30ms
        assertions:
          - {type: fault_injected, service: bank, fault: http_error}
          - {type: header_equals, header: X-Test-Mode, value: fallback}
      - kind: deactivate
      - kind: verify
        method: GET
        path: /balance
        timeout: 1s
        observe_for: 30ms
        assertions: [{type: recovered, statuses: [200]}]
`

func initialize(flags *flag.FlagSet, args []string, out io.Writer) error {
	dir := flags.String("dir", ".", "output directory")
	if parsed, err := parseFlags(flags, args); !parsed {
		return err
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return fmt.Errorf("create project directory: %w", err)
	}
	files := []struct{ name, content string }{
		{"stresswire.yaml", starterConfig},
		{"targets.yaml", starterTargets},
		{"suite.yaml", starterSuite},
	}
	for i, entry := range files {
		path := filepath.Join(*dir, entry.name)
		if err := createFile(path, []byte(entry.content)); err != nil {
			for _, written := range files[:i] {
				err = errors.Join(err, os.Remove(filepath.Join(*dir, written.name)))
			}
			if errors.Is(err, os.ErrExist) {
				return invalid(err)
			}
			return err
		}
	}
	_, err := fmt.Fprintf(out, "Created stresswire.yaml, targets.yaml and suite.yaml in %s\n", *dir)
	return err
}

type projectFlags struct {
	configPath  string
	targetsPath string
	suitePath   string
}

func (p *projectFlags) bind(flags *flag.FlagSet) {
	flags.StringVar(&p.configPath, "config", "", "proxy and scenario YAML")
	flags.StringVar(&p.targetsPath, "targets", "", "startup application target allowlist YAML")
	flags.StringVar(&p.suitePath, "suite-file", "", "portable resilience suite YAML")
}

func loadSuite(path string) (resilience.Suite, error) {
	file, err := os.Open(path)
	if err != nil {
		return resilience.Suite{}, fmt.Errorf("open suite: %w", err)
	}
	defer file.Close()
	return resilience.ParseSuite(file)
}

func validate(flags *flag.FlagSet, args []string, out io.Writer) error {
	var paths projectFlags
	paths.bind(flags)
	managed := flags.Bool("managed", false, "validate an initial managed catalog, which may have no services")
	if parsed, err := parseFlags(flags, args); !parsed {
		return err
	}
	if paths.configPath == "" && paths.targetsPath == "" && paths.suitePath == "" {
		return invalid(errors.New("specify --config, --targets or --suite-file"))
	}
	var document config.Document
	if paths.configPath != "" {
		var err error
		document, err = config.LoadDocument(paths.configPath)
		if err != nil {
			return invalid(err)
		}
		if _, err := document.Compile(*managed); err != nil {
			return invalid(err)
		}
	}
	var targets map[string]url.URL
	if paths.targetsPath != "" {
		var err error
		targets, err = resilience.LoadTargets(paths.targetsPath)
		if err != nil {
			return invalid(err)
		}
	}
	if paths.suitePath != "" {
		suite, err := loadSuite(paths.suitePath)
		if err != nil {
			return invalid(err)
		}
		if paths.configPath != "" && paths.targetsPath != "" {
			if err := resilience.ValidateSuite(suite, document, targets); err != nil {
				return invalid(err)
			}
		}
	}
	_, err := fmt.Fprintln(out, "Validation passed.")
	return err
}

func createFile(path string, contents []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(contents)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
