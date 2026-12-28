package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/dalryan/ip-enrich/internal/provider"
)

type countingTransport struct {
	calls atomic.Int32
}

func (tr *countingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	tr.calls.Add(1)
	return nil, errors.New("unexpected request")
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
		{name: "unknown_provider", args: []string{ip, "-p", "invalid"}},
		{name: "extra_list_argument", args: []string{"list", "invalid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			transport := &countingTransport{}
			client := &http.Client{Transport: transport}
			root := newRootCmd(provider.NewExecutor(provider.WithHTTPClient(client)))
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
			if got := transport.calls.Load(); got != 0 {
				t.Errorf("provider requests = %d, want 0", got)
			}
		})
	}
}
