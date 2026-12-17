package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"runtime"
	"runtime/debug"
	"strings"
)

type exitCode int

// Release archives embed the reviewed version and source identity independently of buildvcs.
var buildVersion string
var buildRevision string
var buildModified string

const (
	ok              exitCode = 0
	assertionFailed exitCode = 1
	invalidInput    exitCode = 2
	inconclusive    exitCode = 3
	executionError  exitCode = 4
	cleanupError    exitCode = 5
	timedOut        exitCode = 124
	cancelled       exitCode = 130
)

type cliError struct {
	code exitCode
	err  error
}

func (e cliError) Error() string { return e.err.Error() }
func (e cliError) Unwrap() error { return e.err }

func invalid(err error) error { return cliError{invalidInput, err} }

const help = `Usage: stresswire <command> [flags]

  demo      Run a self-contained local banking resilience experiment
  init      Write a starter configuration, targets and resilience suite
  start     Start the proxy in file or managed mode
  status    Query an authenticated local managed instance
  ui        Issue a one-time console code and open the local console
  validate  Validate proxy configuration and optional test definitions offline
  test      Run a standalone YAML suite or an existing managed suite
  report    Export a retained run as JSON or JUnit XML
  version   Show available build metadata

Run stresswire <command> --help for flags. Output uses no ANSI colour.
Legacy stresswire -config and -db invocations still start the proxy.
`

func cli(ctx context.Context, args []string, out, diag io.Writer) exitCode {
	code, err := dispatch(ctx, args, out, diag)
	if err != nil {
		fmt.Fprintln(diag, "stresswire:", err)
		var explicit cliError
		switch {
		case errors.As(err, &explicit):
			return explicit.code
		case errors.Is(err, context.DeadlineExceeded):
			return timedOut
		case errors.Is(err, context.Canceled):
			return cancelled
		case code != ok:
			return code
		default:
			return executionError
		}
	}
	return code
}

func dispatch(ctx context.Context, args []string, out, diag io.Writer) (exitCode, error) {
	if len(args) == 0 || len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		_, err := io.WriteString(out, help)
		return ok, err
	}
	if len(args) == 2 && args[0] == "help" {
		args = []string{args[1], "--help"}
	}
	if args[0] == "--version" || args[0] == "-version" {
		args = append([]string{"version"}, args[1:]...)
	}
	if strings.HasPrefix(args[0], "-") {
		args = append([]string{"start"}, args...)
	}
	name, rest := args[0], args[1:]
	flags := flag.NewFlagSet("stresswire "+name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Usage = func() {
		fmt.Fprintf(out, "Usage: %s [flags]\n", flags.Name())
		flags.SetOutput(out)
		flags.PrintDefaults()
		flags.SetOutput(io.Discard)
	}
	switch name {
	case "start":
		if len(rest) == 1 && (rest[0] == "-h" || rest[0] == "--help" || rest[0] == "-help") {
			return ok, run(ctx, rest, out)
		}
		return ok, run(ctx, rest, diag)
	case "init":
		return ok, initialize(flags, rest, out)
	case "validate":
		return ok, validate(flags, rest, out)
	case "status", "ui", "report":
		return ok, manageCommand(ctx, name, flags, rest, out, diag)
	case "demo":
		return demoCommand(ctx, flags, rest, out, diag)
	case "test":
		return testCommand(ctx, flags, rest, out, diag)
	case "version":
		asJSON := flags.Bool("json", false, "write JSON")
		if parsed, err := parseFlags(flags, rest); !parsed {
			return ok, err
		}
		return ok, printVersion(out, *asJSON)
	default:
		return invalidInput, invalid(fmt.Errorf("unknown command %q; run stresswire --help", name))
	}
}

func parseFlags(flags *flag.FlagSet, args []string) (bool, error) {
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return false, nil
		}
		return false, invalid(err)
	}
	if flags.NArg() != 0 {
		return false, invalid(errors.New("unexpected positional arguments; see command --help"))
	}
	return true, nil
}

func executableVersion(info *debug.BuildInfo) string {
	if buildVersion != "" {
		return buildVersion
	}
	if info != nil && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return ""
}

func printVersion(out io.Writer, asJSON bool) error {
	type version struct {
		Version  string `json:"version,omitempty"`
		Go       string `json:"go"`
		Platform string `json:"platform"`
		Revision string `json:"revision,omitempty"`
		Dirty    *bool  `json:"modified,omitempty"`
	}
	info, _ := debug.ReadBuildInfo()
	value := version{Version: executableVersion(info), Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if info != nil {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				value.Revision = setting.Value
			case "vcs.modified":
				dirty := setting.Value == "true"
				value.Dirty = &dirty
			}
		}
	}
	if buildRevision != "" {
		value.Revision = buildRevision
		dirty := buildModified == "true"
		value.Dirty = &dirty
	}
	if asJSON {
		return writeJSON(out, value)
	}
	fmtVersion := value.Version
	if fmtVersion == "" {
		fmtVersion = "development build"
	}
	if value.Revision != "" {
		fmtVersion += " " + value.Revision
		if value.Dirty != nil && *value.Dirty {
			fmtVersion += " (modified)"
		}
	}
	_, err := fmt.Fprintf(out, "Stresswire %s · %s · %s\n", fmtVersion, value.Go, value.Platform)
	return err
}
