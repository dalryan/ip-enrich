package provider_test

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/dalryan/ip-enrich/internal/provider"
	"github.com/dalryan/ip-enrich/internal/providers"
	"github.com/google/go-cmp/cmp"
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
		wantData     any
		wantError    string
	}{
		{
			name:        "successful_lookup",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        `{"ip":"192.0.2.4","ports":[443]}`,
			wantOutcome: provider.OutcomeSuccess,
			wantData:    providers.ShodanResponse{IP: "192.0.2.4", Ports: []int{443}},
		},
		{
			name:        "body_at_limit",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        oversized[:provider.MaxBodySize],
			wantOutcome: provider.OutcomeSuccess,
			wantData:    providers.ShodanResponse{IP: "192.0.2.4"},
		},
		{
			name:        "body_one_byte_over_limit",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        oversized,
			wantOutcome: provider.OutcomeError,
			wantError:   fmt.Sprintf("response body exceeds %d bytes", provider.MaxBodySize),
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
			wantError:   "unexpected status code: 404",
		},
		{
			name:        "rate_limited",
			source:      providers.NewIPWhois(),
			status:      http.StatusTooManyRequests,
			wantOutcome: provider.OutcomeError,
			wantError:   "rate limit exceeded (HTTP 429)",
		},
		{
			name:        "shodan_null_response",
			source:      providers.NewShodan(),
			status:      http.StatusOK,
			body:        "null",
			wantOutcome: provider.OutcomeError,
			wantError:   "response missing IP address",
		},
		{
			name:        "greynoise_missing_ip",
			source:      providers.NewGreyNoise(),
			status:      http.StatusOK,
			body:        `{"noise":false}`,
			wantOutcome: provider.OutcomeError,
			wantError:   "response missing IP address",
		},
		{
			name:        "ipwhois_invalid_ip",
			source:      providers.NewIPWhois(),
			status:      http.StatusOK,
			body:        `{"success":true,"ip":"invalid"}`,
			wantOutcome: provider.OutcomeError,
			wantError:   "invalid IP address in response",
		},
		{
			name:        "stopforumspam_wrong_ip",
			source:      providers.NewStopForumSpam(),
			status:      http.StatusOK,
			body:        `{"success":1,"ip":{"value":"192.0.2.5","appears":0}}`,
			wantOutcome: provider.OutcomeError,
			wantError:   "response IP does not match requested IP",
		},
		{
			name:        "ipwhois_rejection",
			source:      providers.NewIPWhois(),
			status:      http.StatusOK,
			body:        `{"success":false,"message":"invalid key synthetic-token"}`,
			wantOutcome: provider.OutcomeError,
			wantError:   "provider rejected lookup",
		},
		{
			name:        "stopforumspam_rejection",
			source:      providers.NewStopForumSpam(),
			status:      http.StatusOK,
			body:        `{"success":0}`,
			wantOutcome: provider.OutcomeError,
			wantError:   "provider rejected lookup",
		},
		{
			name:        "malformed_json",
			source:      providers.NewGreyNoise(),
			status:      http.StatusOK,
			body:        "{",
			wantOutcome: provider.OutcomeError,
			wantError:   "failed to parse response",
		},
		{
			name:         "dns_failure",
			source:       providers.NewShodan(),
			transportErr: &net.DNSError{Name: "synthetic-proxy.invalid", Err: "no such host"},
			wantOutcome:  provider.OutcomeError,
			wantError:    "DNS lookup failed",
		},
		{
			name:         "connection_refused",
			source:       providers.NewShodan(),
			transportErr: &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED},
			wantOutcome:  provider.OutcomeError,
			wantError:    "connection refused",
		},
		{
			name:         "certificate_verification",
			source:       providers.NewShodan(),
			transportErr: &tls.CertificateVerificationError{Err: errors.New("synthetic certificate details")},
			wantOutcome:  provider.OutcomeError,
			wantError:    "TLS certificate verification failed",
		},
		{
			name:         "timeout",
			source:       providers.NewShodan(),
			transportErr: context.DeadlineExceeded,
			wantOutcome:  provider.OutcomeError,
			wantError:    "timeout exceeded",
		},
		{
			name:         "cancelled",
			source:       providers.NewShodan(),
			transportErr: context.Canceled,
			wantOutcome:  provider.OutcomeError,
			wantError:    "operation cancelled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			client := offlineClient(tt.status, tt.body, tt.transportErr)
			executor := provider.NewExecutor(provider.WithHTTPClient(client))
			results := executor.Execute(t.Context(), "192.0.2.4", []provider.Provider{tt.source})
			if len(results) != 1 {
				t.Fatalf("len(results) = %d, want 1", len(results))
			}
			got := results[0]
			want := &provider.Result{
				ProviderID:   tt.source.ID(),
				ProviderName: tt.source.Name(),
				StatusCode:   tt.status,
				Outcome:      tt.wantOutcome,
				Data:         tt.wantData,
				Error:        tt.wantError,
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("lookup mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestExecutor_RetryAfter(t *testing.T) {
	// The synctest clock starts at midnight UTC on 2000-01-01.
	tests := []struct {
		name       string
		status     int
		retryAfter string
		latency    time.Duration
		want       time.Time
	}{
		{
			name:       "delay_seconds",
			status:     http.StatusTooManyRequests,
			retryAfter: "120",
			want:       time.Date(2000, 1, 1, 0, 2, 0, 0, time.UTC),
		},
		{
			name:       "delay_rounds_up",
			status:     http.StatusTooManyRequests,
			retryAfter: "120",
			latency:    250 * time.Millisecond,
			want:       time.Date(2000, 1, 1, 0, 2, 1, 0, time.UTC),
		},
		{
			name:       "http_date",
			status:     http.StatusTooManyRequests,
			retryAfter: "Thu, 01 Jan 2026 10:30:00 GMT",
			want:       time.Date(2026, 1, 1, 10, 30, 0, 0, time.UTC),
		},
		{name: "invalid_delay", status: http.StatusTooManyRequests, retryAfter: "-1"},
		{name: "not_rate_limited", status: http.StatusServiceUnavailable, retryAfter: "120"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					time.Sleep(tt.latency)
					return &http.Response{
						StatusCode: tt.status,
						Header:     http.Header{"Retry-After": {tt.retryAfter}},
						Body:       http.NoBody,
					}, nil
				})}
				source := providers.NewIPWhois()
				executor := provider.NewExecutor(provider.WithHTTPClient(client))
				got := executor.Execute(t.Context(), "192.0.2.4", []provider.Provider{source})
				want := provider.NewErrorResult(source, tt.status)
				want.RetryAt = tt.want
				if diff := cmp.Diff([]*provider.Result{want}, got); diff != "" {
					t.Errorf("lookup mismatch (-want +got):\n%s", diff)
				}
			})
		})
	}
}

func TestExecutor_ProviderOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shodan := providers.NewShodan()
		greyNoise := providers.NewGreyNoise()
		var greyNoiseCalled bool
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			switch req.URL.Host {
			case "internetdb.shodan.io":
				// Hold Shodan until GreyNoise finishes and Execute is waiting for Shodan.
				synctest.Wait()
				if !greyNoiseCalled {
					t.Error("GreyNoise did not run while Shodan was waiting")
				}
			case "api.greynoise.io":
				greyNoiseCalled = true
			}
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		})}

		executor := provider.NewExecutor(provider.WithHTTPClient(client))
		got := executor.Execute(t.Context(), "192.0.2.4", []provider.Provider{shodan, greyNoise})
		want := []*provider.Result{
			provider.NewNotFoundResult(shodan, http.StatusNotFound),
			provider.NewNotFoundResult(greyNoise, http.StatusNotFound),
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("provider order mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestExecutor_RequestCredentials(t *testing.T) {
	key := url.QueryEscape("synthetic+key/123")
	tests := []struct {
		name        string
		urlTemplate string
		client      *http.Client
		wantStatus  int
		wantError   string
	}{
		{
			name:        "build_request",
			urlTemplate: "https://bad host/{ip}?key=" + key,
			client:      offlineClient(0, "", errors.New("unexpected request")),
			wantError:   "failed to build request",
		},
		{
			name:        "send_request",
			urlTemplate: "https://example.invalid/{ip}?key=" + key,
			client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				return nil, errors.New("rejected " + req.Header.Get("Authorization"))
			})},
			wantError: "request failed",
		},
		{
			name:        "read_body",
			urlTemplate: "https://example.invalid/{ip}?key=" + key,
			client: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				err := errors.New("read failed for " + req.URL.String())
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(iotest.ErrReader(err))}, nil
			})},
			wantStatus: http.StatusOK,
			wantError:  "failed to read response body",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := providers.NewIPWhois()
			source.URLTemplate = tt.urlTemplate
			source.Headers = map[string]string{"Authorization": "Bearer synthetic-token"}
			executor := provider.NewExecutor(provider.WithHTTPClient(tt.client))
			results := executor.Execute(t.Context(), "192.0.2.4", []provider.Provider{source})
			if len(results) != 1 {
				t.Fatalf("len(results) = %d, want 1", len(results))
			}
			want := &provider.Result{
				ProviderID:   source.ID(),
				ProviderName: source.Name(),
				StatusCode:   tt.wantStatus,
				Outcome:      provider.OutcomeError,
				Error:        tt.wantError,
			}
			if diff := cmp.Diff(want, results[0]); diff != "" {
				t.Errorf("lookup mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
