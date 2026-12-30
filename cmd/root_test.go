package cmd

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dalryan/ip-enrich/internal/provider"
	"github.com/dalryan/ip-enrich/internal/version"
)

type recordingTransport struct {
	mu        sync.Mutex
	deadlines []time.Time
}

func (tr *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	deadline, _ := req.Context().Deadline()
	tr.mu.Lock()
	tr.deadlines = append(tr.deadlines, deadline)
	tr.mu.Unlock()
	return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
}

func TestRootCmd_Version(t *testing.T) {
	tag, commit, date := version.Version, version.Commit, version.Date
	t.Cleanup(func() {
		version.Version, version.Commit, version.Date = tag, commit, date
	})
	version.Version, version.Commit, version.Date = "v1.2.3", "abc1234", "2026-01-01T00:00:00Z"

	transport := &recordingTransport{}
	root := newRootCmd(transport)
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"--version"})

	if err := root.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	const want = "ip-enrich version v1.2.3 (commit abc1234, built 2026-01-01T00:00:00Z)\n"
	if got := stdout.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
	if got := len(transport.deadlines); got != 0 {
		t.Errorf("provider requests = %d, want 0", got)
	}
}

func TestRootCmd_InvalidArguments(t *testing.T) {
	const ip = "192.0.2.4"
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing_ip", args: []string{}},
		{name: "private_ipv4", args: []string{"10.0.0.1"}},
		{name: "unique_local_ipv6", args: []string{"fd00::1"}},
		{name: "cgnat_first", args: []string{"100.64.0.0"}},
		{name: "cgnat_last", args: []string{"100.127.255.255"}},
		{name: "mapped_cgnat", args: []string{"::ffff:100.64.0.1"}},
		{name: "unknown_flag", args: []string{ip, "--invalid"}},
		{name: "unknown_format", args: []string{ip, "-o", "invalid"}},
		{name: "zero_timeout", args: []string{ip, "-t", "0"}},
		{name: "empty_providers", args: []string{ip, "--providers="}},
		{name: "unknown_provider", args: []string{ip, "-p", "invalid"}},
		{name: "extra_list_argument", args: []string{"list", "invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			transport := &recordingTransport{}
			root := newRootCmd(transport)
			var stdout, stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs(tt.args)

			err := root.ExecuteContext(t.Context())
			if got := ExitCode(err); got != 2 {
				t.Errorf("ExitCode(%v) = %d, want 2", err, got)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout = %q, want empty", stdout.String())
			}
			if stderr.Len() == 0 {
				t.Error("stderr is empty, want a diagnostic")
			}
			if got := len(transport.deadlines); got != 0 {
				t.Errorf("provider requests = %d, want 0", got)
			}
		})
	}
}

func TestRootCmd_AllowedAddresses(t *testing.T) {
	tests := []struct {
		name string
		ip   string
	}{
		{name: "below_cgnat", ip: "100.63.255.255"},
		{name: "above_cgnat", ip: "100.128.0.0"},
		{name: "documentation_ipv4", ip: "192.0.2.4"},
		{name: "documentation_ipv6", ip: "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			transport := &recordingTransport{}
			root := newRootCmd(transport)
			root.SetArgs([]string{tt.ip, "-p", "shodan"})
			root.SetOut(io.Discard)

			if err := root.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := len(transport.deadlines); got != 1 {
				t.Errorf("provider requests = %d, want 1", got)
			}
		})
	}
}

func TestRootCmd_ScanOptions(t *testing.T) {
	const ip = "192.0.2.4"
	tests := []struct {
		name         string
		args         []string
		wantRequests int
		wantTimeout  time.Duration
	}{
		{
			name:         "defaults",
			args:         []string{ip},
			wantRequests: len(provider.All()),
			wantTimeout:  10 * time.Second,
		},
		{
			name:         "duplicate_provider",
			args:         []string{ip, "--providers", "shodan,shodan"},
			wantRequests: 1,
			wantTimeout:  10 * time.Second,
		},
		{
			name:         "short_timeout",
			args:         []string{ip, "-p", "shodan", "-t", "2"},
			wantRequests: 1,
			wantTimeout:  2 * time.Second,
		},
		{
			name:         "long_timeout",
			args:         []string{ip, "-p", "shodan", "--timeout", "30"},
			wantRequests: 1,
			wantTimeout:  30 * time.Second,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			transport := &recordingTransport{}
			root := newRootCmd(transport)
			root.SetArgs(tt.args)
			root.SetOut(io.Discard)

			start := time.Now()
			if err := root.ExecuteContext(t.Context()); err != nil {
				t.Fatal(err)
			}
			end := time.Now()
			if got := len(transport.deadlines); got != tt.wantRequests {
				t.Fatalf("provider requests = %d, want %d", got, tt.wantRequests)
			}
			for _, deadline := range transport.deadlines {
				if deadline.Before(start.Add(tt.wantTimeout)) || deadline.After(end.Add(tt.wantTimeout)) {
					t.Errorf("request deadline = %v, want %v after scan start", deadline, tt.wantTimeout)
				}
			}
		})
	}
}

type failTrailingNewline struct{}

func (failTrailingNewline) Write(p []byte) (int, error) {
	if len(p) > 0 && p[len(p)-1] == '\n' {
		return len(p) - 1, io.ErrShortWrite
	}
	return len(p), nil
}

func TestRootCmd_OutputWriteError(t *testing.T) {
	root := newRootCmd(&recordingTransport{})
	root.SetArgs([]string{"192.0.2.4", "-p", "shodan", "-o", "pretty"})
	root.SetOut(failTrailingNewline{})
	root.SetErr(io.Discard)

	err := root.ExecuteContext(t.Context())
	if !errors.Is(err, io.ErrShortWrite) {
		t.Errorf("ExecuteContext() error = %v, want %v", err, io.ErrShortWrite)
	}
	if got := ExitCode(err); got != 1 {
		t.Errorf("ExitCode(%v) = %d, want 1", err, got)
	}
}

type rejectedTransport struct{}

func (rejectedTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("invalid key synthetic+key/123 (?key=synthetic%2Bkey%2F123)")
}

func TestRootCmd_ProviderDiagnostics(t *testing.T) {
	for _, format := range []string{"json", "pretty"} {
		t.Run(format, func(t *testing.T) {
			root := newRootCmd(rejectedTransport{})
			var stdout, stderr bytes.Buffer
			root.SetOut(&stdout)
			root.SetErr(&stderr)
			root.SetArgs([]string{"192.0.2.4", "-p", "shodan", "-o", format})

			err := root.ExecuteContext(t.Context())
			if got := ExitCode(err); got != 1 {
				t.Fatalf("ExitCode(%v) = %d, want 1", err, got)
			}
			if stdout.Len() == 0 || stderr.Len() == 0 {
				t.Fatal("expected a report on stdout and a diagnostic on stderr")
			}
			for _, text := range []string{stdout.String(), stderr.String()} {
				if strings.Contains(text, "synthetic") || strings.Contains(text, "https://") {
					t.Errorf("provider request details in output %q", text)
				}
			}
		})
	}
}
