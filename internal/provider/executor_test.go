package provider_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/dalryan/ip-enrich/internal/provider"
	"github.com/dalryan/ip-enrich/internal/providers"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestExecutor_Execute(t *testing.T) {
	// Padding with whitespace keeps the JSON valid even if the executor truncates it.
	const payload = `{"ip":"192.0.2.4"}`
	oversized := payload + strings.Repeat(" ", provider.MaxBodySize+1-len(payload))

	tests := []struct {
		name         string
		source       provider.Provider
		status       int
		body         string
		transportErr error
		wantOutcome  provider.Outcome
		wantRaw      any
		wantErrPart  string
	}{
		{
			name:        "successful_lookup",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        `{"ip":"192.0.2.4","ports":[443]}`,
			wantOutcome: provider.OutcomeSuccess,
			wantRaw:     providers.ShodanResponse{IP: "192.0.2.4", Ports: []int{443}},
		},
		{
			name:        "body_at_limit",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        oversized[:provider.MaxBodySize],
			wantOutcome: provider.OutcomeSuccess,
			wantRaw:     providers.ShodanResponse{IP: "192.0.2.4"},
		},
		{
			name:        "body_one_byte_over_limit",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        oversized,
			wantOutcome: provider.OutcomeError,
			wantErrPart: "response body exceeds",
		},
		{
			name:        "shodan_not_found",
			source:      providers.NewShodan(),
			status:      http.StatusNotFound,
			wantOutcome: provider.OutcomeNotFound,
		},
		{
			name:        "greynoise_not_found",
			source:      providers.NewGreyNoise(),
			status:      http.StatusNotFound,
			wantOutcome: provider.OutcomeNotFound,
		},
		{
			name:        "unexpected_404",
			source:      providers.NewIPWhois(),
			status:      http.StatusNotFound,
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "shodan_null_response",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        "null",
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "greynoise_missing_ip",
			source:      providers.NewGreyNoise(),
			status:      http.StatusOK,
			body:        `{"noise":false}`,
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "ipwhois_invalid_ip",
			source:      providers.NewIPWhois(),
			status:      http.StatusOK,
			body:        `{"success":true,"ip":"invalid"}`,
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "stopforumspam_wrong_ip",
			source:      providers.NewStopForumSpam(),
			status:      http.StatusOK,
			body:        `{"success":1,"ip":{"value":"192.0.2.5","appears":0}}`,
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "ipwhois_rejection",
			source:      providers.NewIPWhois(),
			status:      http.StatusOK,
			body:        `{"success":false}`,
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "stopforumspam_rejection",
			source:      providers.NewStopForumSpam(),
			status:      http.StatusOK,
			body:        `{"success":0}`,
			wantOutcome: provider.OutcomeError,
		},
		{
			name:        "malformed_json",
			source:      providers.NewGreyNoise(),
			status:      http.StatusOK,
			body:        "{",
			wantOutcome: provider.OutcomeError,
		},
		{
			name:         "transport_failure",
			source:       providers.NewShodan(),
			transportErr: errors.New("offline"),
			wantOutcome:  provider.OutcomeError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := offlineClient(tt.status, tt.body, tt.transportErr)
			executor := provider.NewExecutor(provider.WithHTTPClient(client))
			results := executor.Execute(t.Context(), "192.0.2.4", []provider.Provider{tt.source}, nil)
			if len(results) != 1 {
				t.Fatalf("len(results) = %d, want 1", len(results))
			}
			got := results[0]
			want := &provider.Result{
				ProviderID:   tt.source.ID(),
				ProviderName: tt.source.Name(),
				StatusCode:   tt.status,
				Outcome:      tt.wantOutcome,
				Raw:          tt.wantRaw,
			}
			// Exact diagnostic text can vary by transport and Go version.
			if diff := cmp.Diff(want, got, cmpopts.IgnoreFields(provider.Result{}, "Error")); diff != "" {
				t.Fatalf("lookup mismatch (-want +got):\n%s", diff)
			}
			if wantErr := tt.wantOutcome == provider.OutcomeError; (got.Error != "") != wantErr {
				t.Errorf("Error = %q, want error present = %t", got.Error, wantErr)
			}
			if tt.wantErrPart != "" && !strings.Contains(got.Error, tt.wantErrPart) {
				t.Errorf("Error = %q, want substring %q", got.Error, tt.wantErrPart)
			}
		})
	}
}
