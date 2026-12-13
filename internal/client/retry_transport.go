package client

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultMaxRetries   = 4
	DefaultRetryMinWait = 1 * time.Second
	DefaultRetryMaxWait = 30 * time.Second

	// maxDrainBytes bounds how much of a discarded error response body we read
	// before closing it so persistent HTTP/1.1 connections can be reused safely.
	maxDrainBytes = 1 << 20
)

type retryConfig struct {
	maxRetries     int
	minWait        time.Duration
	maxWait        time.Duration
	attemptTimeout time.Duration
	now            func() time.Time
	jitter         func(time.Duration) time.Duration
}

// retryRoundTripper wraps an http.RoundTripper with per-attempt timeouts,
// Retry-After handling, exponential backoff with full jitter, and HTTP method
// safety rules so Integration, v2, and legacy requests share one retry policy.
type retryRoundTripper struct {
	base           http.RoundTripper
	maxRetries     int
	minWait        time.Duration
	maxWait        time.Duration
	attemptTimeout time.Duration
	now            func() time.Time
	jitter         func(time.Duration) time.Duration
}

func newRetryRoundTripper(base http.RoundTripper, cfg retryConfig) *retryRoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	nowFn := cfg.now
	if nowFn == nil {
		nowFn = time.Now
	}
	jitterFn := cfg.jitter
	if jitterFn == nil {
		jitterFn = fullJitter
	}
	return &retryRoundTripper{
		base:           base,
		maxRetries:     cfg.maxRetries,
		minWait:        cfg.minWait,
		maxWait:        cfg.maxWait,
		attemptTimeout: cfg.attemptTimeout,
		now:            nowFn,
		jitter:         jitterFn,
	}
}

func (r *retryRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	callerCtx := req.Context()
	hasBody := req.Body != nil && req.Body != http.NoBody
	bodyRewindable := !hasBody || req.GetBody != nil

	for attempt := 0; ; attempt++ {
		if err := callerCtx.Err(); err != nil {
			return nil, err
		}

		attemptCtx := callerCtx
		var cancel context.CancelFunc
		if r.attemptTimeout > 0 {
			attemptCtx, cancel = context.WithTimeout(callerCtx, r.attemptTimeout)
		}

		attemptReq := req.Clone(attemptCtx)
		if attempt > 0 && hasBody {
			body, err := req.GetBody()
			if err != nil {
				if cancel != nil {
					cancel()
				}
				return nil, err
			}
			attemptReq.Body = body
		}

		resp, err := r.base.RoundTrip(attemptReq)
		if err != nil {
			attemptTimedOut := cancel != nil && errors.Is(attemptCtx.Err(), context.DeadlineExceeded) && callerCtx.Err() == nil
			if cancel != nil {
				cancel()
			}

			if attempt >= r.maxRetries || !bodyRewindable || callerCtx.Err() != nil {
				return nil, err
			}
			if !shouldRetryError(req.Method, err, attemptTimedOut) {
				return nil, err
			}

			if waitErr := sleepWithContext(callerCtx, r.backoffDelay(attempt)); waitErr != nil {
				return nil, waitErr
			}
			continue
		}

		if attempt >= r.maxRetries || !bodyRewindable || !shouldRetryStatus(req.Method, resp.StatusCode) {
			return wrapResponseBodyCancel(resp, cancel), nil
		}

		delay := r.retryDelay(attempt, resp.Header.Get("Retry-After"))
		drainAndClose(resp.Body)
		if cancel != nil {
			cancel()
		}

		if waitErr := sleepWithContext(callerCtx, delay); waitErr != nil {
			return nil, waitErr
		}
	}
}

func isIdempotentMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	default:
		return false
	}
}

func shouldRetryStatus(method string, statusCode int) bool {
	if isIdempotentMethod(method) {
		return isRetryableStatusCode(statusCode)
	}
	if method == http.MethodPost {
		return statusCode == http.StatusTooManyRequests || statusCode == http.StatusServiceUnavailable
	}
	return false
}

func shouldRetryError(method string, err error, attemptTimedOut bool) bool {
	if isIdempotentMethod(method) {
		return attemptTimedOut || isTransientTransportError(err)
	}
	if method == http.MethodPost {
		return isPreSendDialError(err)
	}
	return false
}

func (r *retryRoundTripper) retryDelay(attempt int, retryAfterHeader string) time.Duration {
	if retryAfter, ok := parseRetryAfter(retryAfterHeader, r.now()); ok {
		if r.maxWait > 0 && retryAfter > r.maxWait {
			return r.maxWait
		}
		return retryAfter
	}
	return r.backoffDelay(attempt)
}

func (r *retryRoundTripper) backoffDelay(attempt int) time.Duration {
	if r.minWait <= 0 {
		return 0
	}
	ceiling := r.minWait
	for range attempt {
		if r.maxWait > 0 && ceiling >= r.maxWait {
			ceiling = r.maxWait
			break
		}
		if ceiling > (1<<62)/2 {
			ceiling = r.maxWait
			break
		}
		ceiling *= 2
	}
	if r.maxWait > 0 && ceiling > r.maxWait {
		ceiling = r.maxWait
	}
	if ceiling <= 0 {
		return 0
	}
	return r.jitter(ceiling)
}

func fullJitter(ceiling time.Duration) time.Duration {
	if ceiling <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(ceiling)))
}

// parseRetryAfter parses an HTTP Retry-After header in either delta-seconds or
// HTTP-date format. Past HTTP-dates clamp to zero.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(trimmed); err == nil {
		if seconds < 0 {
			return 0, false
		}
		return time.Duration(seconds) * time.Second, true
	}
	if when, err := http.ParseTime(trimmed); err == nil {
		delay := when.Sub(now)
		if delay < 0 {
			delay = 0
		}
		return delay, true
	}
	return 0, false
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func drainAndClose(body io.ReadCloser) {
	if body == nil || body == http.NoBody {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxDrainBytes))
	_ = body.Close()
}

type cancelOnCloseReadCloser struct {
	io.ReadCloser
	once   sync.Once
	cancel context.CancelFunc
}

func (c *cancelOnCloseReadCloser) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if errors.Is(err, io.EOF) {
		c.once.Do(c.cancel)
	}
	return n, err
}

func (c *cancelOnCloseReadCloser) Close() error {
	err := c.ReadCloser.Close()
	c.once.Do(c.cancel)
	return err
}

func wrapResponseBodyCancel(resp *http.Response, cancel context.CancelFunc) *http.Response {
	if cancel == nil {
		return resp
	}
	if resp == nil || resp.Body == nil || resp.Body == http.NoBody {
		cancel()
		return resp
	}
	resp.Body = &cancelOnCloseReadCloser{
		ReadCloser: resp.Body,
		cancel:     cancel,
	}
	return resp
}
