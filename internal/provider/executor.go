package provider

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// MaxBodySize is the largest response body accepted from a provider (5 MiB).
const MaxBodySize = 5 * 1024 * 1024

// Executor runs providers concurrently and collects results.
type Executor struct {
	client  *http.Client
	timeout time.Duration
}

// ExecutorOption configures an Executor.
type ExecutorOption func(*Executor)

// WithTimeout sets the HTTP client timeout.
func WithTimeout(d time.Duration) ExecutorOption {
	return func(e *Executor) {
		e.timeout = d
	}
}

// WithHTTPClient sets a custom HTTP client.
func WithHTTPClient(c *http.Client) ExecutorOption {
	return func(e *Executor) {
		e.client = c
	}
}

// NewExecutor creates a new provider executor.
func NewExecutor(opts ...ExecutorOption) *Executor {
	e := &Executor{
		timeout: 10 * time.Second,
	}

	for _, opt := range opts {
		opt(e)
	}

	if e.client == nil {
		e.client = &http.Client{
			Timeout: e.timeout,
		}
	}

	return e
}

// Execute runs providers concurrently and returns results in the supplied order.
func (e *Executor) Execute(ctx context.Context, ip string, providers []Provider) []*Result {
	results := make([]*Result, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Go(func() {
			results[i] = e.executeOne(ctx, ip, p)
		})
	}

	wg.Wait()
	return results
}

// executeOne runs a single provider and returns the result.
func (e *Executor) executeOne(ctx context.Context, ip string, p Provider) *Result {
	req, err := p.BuildRequest(ctx, ip)
	if err != nil {
		return newErrorResult(p, 0, "failed to build request")
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return requestFailure(ctx, p, 0, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode == http.StatusTooManyRequests {
		result := NewErrorResult(p, resp.StatusCode)
		result.RetryAt = retryAt(resp.Header.Get("Retry-After"))
		return result
	}

	// Read one extra byte to distinguish an exact fit from a truncated response.
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodySize+1))
	if err != nil {
		return requestFailure(ctx, p, resp.StatusCode, err)
	}
	if len(body) > MaxBodySize {
		return newErrorResult(p, resp.StatusCode, fmt.Sprintf("response body exceeds %d bytes", MaxBodySize))
	}

	result, err := p.ParseResponse(ip, body, resp.StatusCode)
	if err != nil {
		for _, known := range []error{ErrMissingIP, ErrInvalidIP, ErrIPMismatch} {
			if errors.Is(err, known) {
				return newErrorResult(p, resp.StatusCode, known.Error())
			}
		}
		return newErrorResult(p, resp.StatusCode, "failed to parse response")
	}

	return result
}

// Retry-After can be a delay in seconds or an absolute HTTP date.
func retryAt(value string) time.Time {
	// A 32-bit delay fits in a time.Duration after conversion to nanoseconds.
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		at := time.Now().UTC().Add(time.Duration(seconds) * time.Second)
		// Match the report's whole-second precision without shortening the delay.
		if at.Nanosecond() != 0 {
			return at.Truncate(time.Second).Add(time.Second)
		}
		return at
	}
	at, err := http.ParseTime(value)
	if err != nil {
		return time.Time{}
	}
	return at.UTC()
}

// HTTP errors can include the full request URL and credentials. Only report
// the failure category, even when the transport wraps the original error.
func requestFailure(ctx context.Context, p Provider, statusCode int, err error) *Result {
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	// Winsock reports a different error code from Go's syscall.ECONNREFUSED.
	const wsaConnRefused = syscall.Errno(10061)
	var networkErr net.Error
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	switch {
	case errors.Is(err, context.Canceled):
		return newErrorResult(p, statusCode, "operation cancelled")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &networkErr) && networkErr.Timeout():
		return newErrorResult(p, statusCode, "timeout exceeded")
	case errors.As(err, &dnsErr):
		return newErrorResult(p, statusCode, "DNS lookup failed")
	case errors.Is(err, syscall.ECONNREFUSED), runtime.GOOS == "windows" && errors.Is(err, wsaConnRefused):
		return newErrorResult(p, statusCode, "connection refused")
	case errors.As(err, &certErr):
		return newErrorResult(p, statusCode, "TLS certificate verification failed")
	case statusCode != 0:
		return newErrorResult(p, statusCode, "failed to read response body")
	default:
		return NewErrorResult(p, statusCode)
	}
}
