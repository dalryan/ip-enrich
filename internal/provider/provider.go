// Package provider defines the interface and types for IP enrichment data sources.
package provider

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Response validation errors use fixed messages that are safe to report.
var (
	ErrMissingIP  = errors.New("response missing IP address")
	ErrInvalidIP  = errors.New("invalid IP address in response")
	ErrIPMismatch = errors.New("response IP does not match requested IP")
)

// Provider defines the interface that all IP enrichment sources must implement.
type Provider interface {
	// Name returns a human-readable name (e.g., "Shodan")
	Name() string

	// ID returns a unique identifier (e.g., "shodan")
	ID() string

	// BuildRequest constructs an HTTP request for the given IP address.
	BuildRequest(ctx context.Context, ip string) (*http.Request, error)

	// ParseResponse parses the response and verifies that returned data belongs to the requested IP.
	// Use NewErrorResult for rejected lookups so provider messages stay out of reports.
	ParseResponse(ip string, body []byte, statusCode int) (*Result, error)
}

// Outcome describes the result of a lookup independently of its HTTP status.
type Outcome string

const (
	OutcomeSuccess  Outcome = "success"
	OutcomeNotFound Outcome = "not_found"
	OutcomeError    Outcome = "error"
)

// Result represents the normalized output from any provider.
type Result struct {
	// ProviderID is the unique identifier of the provider that produced this result
	ProviderID string `json:"provider_id"`

	// ProviderName is the human-readable name of the provider
	ProviderName string `json:"provider_name"`

	Outcome Outcome `json:"outcome"`

	// StatusCode is zero if no HTTP response was received.
	StatusCode int `json:"status_code"`

	// Error describes the failure when Outcome is OutcomeError.
	Error string `json:"error,omitempty"`

	// RetryAt is the UTC retry time from a rate-limited response, if available.
	RetryAt time.Time `json:"retry_at,omitzero"`

	// Data contains selected fields parsed from a successful provider response.
	Data any `json:"data,omitempty"`
}
