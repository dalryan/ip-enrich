package provider

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// BaseProvider provides common functionality for providers.
// Embed this in your provider implementation to get sensible defaults.
type BaseProvider struct {
	ProviderName string
	ProviderID   string
	URLTemplate  string
	Headers      map[string]string
	Method       string
}

// Name returns the provider's display name.
func (b *BaseProvider) Name() string {
	return b.ProviderName
}

// ID returns the provider's unique identifier.
func (b *BaseProvider) ID() string {
	return b.ProviderID
}

// BuildRequest creates a basic HTTP request with the IP substituted into the URL template.
// Override this method if you need custom request building (POST body, auth, etc.).
func (b *BaseProvider) BuildRequest(ctx context.Context, ip string) (*http.Request, error) {
	url := strings.ReplaceAll(b.URLTemplate, "{ip}", ip)

	method := b.Method
	if method == "" {
		method = http.MethodGet
	}

	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	// TODO: make this use the actual version not just a hardcoded string
	req.Header.Set("User-Agent", "dalryan/ip-enrich")

	for k, v := range b.Headers {
		req.Header.Set(k, v)
	}

	return req, nil
}

// NewErrorResult describes a failed lookup without copying provider messages
// or request details into the report. Use HTTP 200 only when the provider
// explicitly rejected the lookup in an otherwise successful response.
func NewErrorResult(p Provider, statusCode int) *Result {
	switch statusCode {
	case 0:
		return newErrorResult(p, statusCode, "request failed")
	case http.StatusOK:
		return newErrorResult(p, statusCode, "provider rejected lookup")
	case http.StatusTooManyRequests:
		return newErrorResult(p, statusCode, "rate limit exceeded (HTTP 429)")
	default:
		return newErrorResult(p, statusCode, fmt.Sprintf("unexpected status code: %d", statusCode))
	}
}

func newErrorResult(p Provider, statusCode int, message string) *Result {
	return &Result{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		StatusCode:   statusCode,
		Outcome:      OutcomeError,
		Error:        message,
	}
}

// NewSuccessResult creates a successful Result with parsed provider data.
func NewSuccessResult(p Provider, statusCode int, data any) *Result {
	return &Result{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		StatusCode:   statusCode,
		Outcome:      OutcomeSuccess,
		Data:         data,
	}
}

// NewNotFoundResult records a completed lookup with no matching data.
func NewNotFoundResult(p Provider, statusCode int) *Result {
	return &Result{
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
		StatusCode:   statusCode,
		Outcome:      OutcomeNotFound,
	}
}
