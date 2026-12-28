package cmd

import (
	"bytes"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/dalryan/ip-enrich/internal/provider"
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

func TestRootCmd_InvalidArguments(t *testing.T) {
	const ip = "192.0.2.4"
	tests := []struct {
		name string
		args []string
	}{
		{name: "missing_ip", args: []string{}},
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
