package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/dalryan/ip-enrich/internal/output"
	"github.com/dalryan/ip-enrich/internal/provider"
	"github.com/google/go-cmp/cmp"
)

// TestMain runs the real entry point only in an isolated child process.
func TestMain(m *testing.M) {
	if os.Getenv("IP_ENRICH_TEST_CHILD") == "1" && len(os.Args) > 1 && os.Args[1] == "--" {
		http.DefaultTransport = offlineTransport{}
		os.Args = append(os.Args[:1], os.Args[2:]...)
		main()
		return
	}
	os.Exit(m.Run())
}

func TestCLI_ExitCodes(t *testing.T) {
	const ip = "192.0.2.4"
	tests := []struct {
		name         string
		args         []string
		wantCode     int
		wantOutcomes map[string]provider.Outcome
	}{
		{
			name:         "success",
			args:         []string{ip, "-p", "shodan"},
			wantCode:     0,
			wantOutcomes: map[string]provider.Outcome{"shodan": provider.OutcomeSuccess},
		},
		{
			name:     "partial_failure",
			args:     []string{ip, "-p", "shodan,ipwhois", "-o", "json"},
			wantCode: 0,
			wantOutcomes: map[string]provider.Outcome{
				"shodan":  provider.OutcomeSuccess,
				"ipwhois": provider.OutcomeError,
			},
		},
		{
			name:         "no_match",
			args:         []string{ip, "-p", "greynoise"},
			wantCode:     0,
			wantOutcomes: map[string]provider.Outcome{"greynoise": provider.OutcomeNotFound},
		},
		{
			name:     "all_failed",
			args:     []string{ip, "-p", "ipwhois,stopforumspam"},
			wantCode: 1,
			wantOutcomes: map[string]provider.Outcome{
				"ipwhois":       provider.OutcomeError,
				"stopforumspam": provider.OutcomeError,
			},
		},
		{
			name:     "invalid_input",
			args:     []string{"invalid"},
			wantCode: 2,
		},
		{
			name:         "interrupt",
			args:         []string{ip, "-p", "ipapi"},
			wantCode:     130,
			wantOutcomes: map[string]provider.Outcome{"ipapi": provider.OutcomeError},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "interrupt" && runtime.GOOS == "windows" {
				t.Skip("Windows cannot send os.Interrupt with Process.Signal")
			}
			code, stdout, stderr := runCLI(t, tt.args)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, tt.wantCode, stderr)
			}
			if want := tt.wantCode != 0; (stderr != "") != want {
				t.Errorf("stderr = %q, want diagnostics present = %t", stderr, want)
			}
			if tt.wantOutcomes == nil {
				if stdout != "" {
					t.Errorf("stdout = %q, want empty", stdout)
				}
				return
			}

			var report output.Report
			if err := json.Unmarshal([]byte(stdout), &report); err != nil {
				t.Fatalf("decode stdout %q: %v", stdout, err)
			}
			if report.IP != ip {
				t.Errorf("report.IP = %q, want %q", report.IP, ip)
			}
			if got, want := len(report.Results), len(tt.wantOutcomes); got != want {
				t.Errorf("len(report.Results) = %d, want %d", got, want)
			}
			outcomes := make(map[string]provider.Outcome)
			for _, result := range report.Results {
				outcomes[result.ProviderID] = result.Outcome
			}
			if diff := cmp.Diff(tt.wantOutcomes, outcomes); diff != "" {
				t.Errorf("provider outcomes mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func runCLI(t *testing.T, args []string) (code int, stdout, stderr string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	child := exec.CommandContext(ctx, os.Args[0], append([]string{"--"}, args...)...)
	child.Env = append(os.Environ(), "IP_ENRICH_TEST_CHILD=1")
	var out, diagnostics bytes.Buffer
	child.Stdout, child.Stderr = &out, &diagnostics
	err := child.Run()
	if ctx.Err() != nil {
		t.Fatalf("CLI %q: %v", args, ctx.Err())
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("start CLI: %v", err)
	}
	return child.ProcessState.ExitCode(), out.String(), diagnostics.String()
}

type offlineTransport struct{}

func (offlineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	status := http.StatusOK
	var body string
	switch req.URL.Host {
	case "internetdb.shodan.io":
		body = `{"ip":"192.0.2.4","ports":[443]}`
	case "api.greynoise.io":
		status = http.StatusNotFound
	case "ipwho.is":
		body = `{"success":false}`
	case "api.ipapi.is":
		// Signal only the child, after the scan has started.
		process, err := os.FindProcess(os.Getpid())
		if err != nil {
			return nil, err
		}
		if err := process.Signal(os.Interrupt); err != nil {
			return nil, err
		}
		<-req.Context().Done()
		return nil, req.Context().Err()
	default:
		return nil, errors.New("offline")
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}
