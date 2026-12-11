package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"time"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/management"
	"github.com/stresswire/stresswire/internal/resilience"
)

type connectionFlags struct {
	address   string
	tokenPath string
}

func (c *connectionFlags) bind(flags *flag.FlagSet) {
	flags.StringVar(&c.address, "management", "", "explicit numeric loopback management address, including port")
	flags.StringVar(&c.tokenPath, "token-file", "", "private operator token file of that instance")
}

type apiClient struct {
	base  string
	token string
	http  *http.Client
}

func (c connectionFlags) connect() (*apiClient, error) {
	if !management.LoopbackAddress(c.address) || c.tokenPath == "" {
		return nil, invalid(errors.New("--management requires a numeric loopback address and --token-file"))
	}
	token, err := management.ReadToken(c.tokenPath)
	if err != nil {
		return nil, invalid(err)
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	return &apiClient{
		base: "http://" + c.address, token: token,
		http: &http.Client{
			Transport:     &http.Transport{DialContext: dialer.DialContext, MaxIdleConnsPerHost: 1, IdleConnTimeout: 10 * time.Second},
			Timeout:       5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

type managementError struct{ status int }

func (e managementError) Error() string {
	switch e.status {
	case 401, 403:
		return "management authentication failed; check the address and token file"
	case 404:
		return "management resource unavailable; check the identifier and report retention"
	case 409:
		return "management operation conflicted with the current run or instance state"
	case 412:
		return "saved definition revision changed; retry after reviewing it"
	case 422:
		return "the running instance rejected the test definition or its references"
	default:
		return fmt.Sprintf("management request returned HTTP %d", e.status)
	}
}

func (c *apiClient) request(ctx context.Context, method, path, tag string) ([]byte, http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1"+path, nil)
	if err != nil {
		return nil, nil, errors.New("invalid management request")
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	if tag != "" {
		request.Header.Set("If-Match", tag)
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, errors.New("could not reach the configured management instance")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, nil, managementError{response.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, reportLimit+1))
	if err != nil || len(body) > reportLimit {
		return nil, nil, errors.New("could not read bounded management response")
	}
	return body, response.Header, nil
}

func responseData[T any](body []byte) (T, error) {
	var envelope struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope, config.JSONOptions(), json.RejectUnknownMembers(false)); err != nil {
		return envelope.Data, errors.New("management response did not match the expected JSON contract")
	}
	return envelope.Data, nil
}

type instanceStatus struct {
	Mode     string `json:"mode"`
	Revision uint64 `json:"revision"`
	Process  string `json:"process_id"`
	Uptime   uint64 `json:"uptime_seconds"`
}

func (c *apiClient) status(ctx context.Context) (instanceStatus, []byte, error) {
	body, _, err := c.request(ctx, http.MethodGet, "/status", "")
	if err != nil {
		return instanceStatus{}, nil, err
	}
	status, err := responseData[instanceStatus](body)
	process, decodeErr := hex.DecodeString(status.Process)
	if err == nil && (status.Mode != "managed" || decodeErr != nil || len(process) != 16 || status.Revision == 0) {
		err = errors.New("unexpected management status response")
	}
	return status, body, err
}

func manageCommand(ctx context.Context, name string, flags *flag.FlagSet, args []string, out, diag io.Writer) error {
	var connection connectionFlags
	connection.bind(flags)
	var asJSON, noOpen *bool
	var runID *uint64
	var format, destination *string
	switch name {
	case "status":
		asJSON = flags.Bool("json", false, "write the management status JSON")
	case "ui":
		noOpen = flags.Bool("no-open", false, "print the console URL and one-time code without opening a browser")
	case "report":
		runID = flags.Uint64("run", 0, "retained run ID")
		format = flags.String("format", "json", "json or junit")
		destination = flags.String("output", "-", "new report file, or - for stdout")
	}
	if parsed, err := parseFlags(flags, args); !parsed {
		return err
	}
	if name == "report" && (*runID == 0 || *format != "json" && *format != "junit" || *destination == "") {
		return invalid(errors.New("report requires --run, a json or junit format, and a valid output path"))
	}
	client, err := connection.connect()
	if err != nil {
		return err
	}
	defer client.http.CloseIdleConnections()
	switch name {
	case "status":
		status, body, err := client.status(ctx)
		if err != nil {
			return err
		}
		if *asJSON {
			_, err = out.Write(append(body, '\n'))
			return err
		}
		_, err = fmt.Fprintf(out, "Managed Stresswire at %s · revision %d · uptime %ds · process %s\n", client.base, status.Revision, status.Uptime, status.Process)
		return err
	case "ui":
		body, _, err := client.request(ctx, http.MethodPost, "/browser/bootstrap", "")
		if err != nil {
			return err
		}
		info, err := responseData[struct {
			Code    string    `json:"code"`
			Expires time.Time `json:"expires_at"`
		}](body)
		code, decodeErr := base64.RawURLEncoding.Strict().DecodeString(info.Code)
		if err != nil || decodeErr != nil || len(code) != 32 || !info.Expires.After(time.Now()) {
			return errors.New("management returned an invalid browser code")
		}
		address := client.base + "/app/"
		// Only the credential-free URL is sent to the OS launcher.
		if !*noOpen && openBrowser(ctx, address) != nil {
			fmt.Fprintln(diag, "Could not open a browser. Open the console URL manually.")
		}
		_, err = fmt.Fprintf(out, "Console: %s\nOne-time code (expires %s): %s\n", address, info.Expires.UTC().Format(time.RFC3339), info.Code)
		return err
	default:
		run, body, err := client.report(ctx, *runID)
		if err != nil {
			return err
		}
		return exportRun(out, *destination, *format, run, body)
	}
}

func openBrowser(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	switch runtime.GOOS {
	case "darwin":
		return exec.CommandContext(ctx, "open", address).Run()
	case "windows":
		return exec.CommandContext(ctx, "rundll32.exe", "url.dll,FileProtocolHandler", address).Run()
	default:
		return exec.CommandContext(ctx, "xdg-open", address).Run()
	}
}

func runAPIPath(id uint64) string { return "/test-runs/" + strconv.FormatUint(id, 10) }

func (c *apiClient) report(ctx context.Context, id uint64) (resilience.Run, []byte, error) {
	var run resilience.Run
	body, _, err := c.request(ctx, http.MethodGet, runAPIPath(id)+"/report", "")
	if err != nil {
		return run, nil, err
	}
	if json.Unmarshal(body, &run, config.JSONOptions()) != nil || run.ID != id || !terminal(run) {
		return run, nil, errors.New("management returned an invalid terminal report")
	}
	return run, body, nil
}
