package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func newFastRetryClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	c, err := New(Config{
		BaseURL:      server.URL,
		APIKey:       testAPIKey,
		RetryMinWait: time.Millisecond,
		RetryMaxWait: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return c
}

func TestRetryRecoveryAcrossAPIsAndTransientStatuses(t *testing.T) {
	t.Parallel()

	statuses := []int{
		http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	}

	for _, status := range statuses {
		status := status
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			t.Run("integration", func(t *testing.T) {
				t.Parallel()
				var attempts atomic.Int32
				c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
					if attempts.Add(1) <= 2 {
						w.WriteHeader(status)
						_, _ = w.Write([]byte(`{"message":"transient"}`))
						return
					}
					writeJSON(t, w, http.StatusOK, map[string]any{
						"totalCount": 1,
						"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
					})
				})

				sites, err := c.ListSites(context.Background())
				if err != nil {
					t.Fatalf("ListSites() error = %v", err)
				}
				if len(sites) != 1 || sites[0].ID != testSiteID {
					t.Fatalf("ListSites() = %#v", sites)
				}
				if got := attempts.Load(); got != 3 {
					t.Fatalf("attempts = %d, want 3", got)
				}
			})

			t.Run("v2", func(t *testing.T) {
				t.Parallel()
				var v2Attempts atomic.Int32
				c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/integration/v1/sites" {
						writeJSON(t, w, http.StatusOK, map[string]any{
							"totalCount": 1,
							"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
						})
						return
					}
					if v2Attempts.Add(1) <= 2 {
						w.WriteHeader(status)
						_, _ = w.Write([]byte(`{"message":"transient"}`))
						return
					}
					writeJSON(t, w, http.StatusOK, []map[string]any{{"_id": "sla-1", "name": "Primary"}})
				})

				slas, err := c.ListWANSLAs(context.Background(), testSiteID)
				if err != nil {
					t.Fatalf("ListWANSLAs() error = %v", err)
				}
				if len(slas) != 1 || slas[0].ID != "sla-1" {
					t.Fatalf("ListWANSLAs() = %#v", slas)
				}
				if got := v2Attempts.Load(); got != 3 {
					t.Fatalf("v2 attempts = %d, want 3", got)
				}
			})

			t.Run("legacy", func(t *testing.T) {
				t.Parallel()
				var legacyAttempts atomic.Int32
				c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/integration/v1/sites" {
						writeJSON(t, w, http.StatusOK, map[string]any{
							"totalCount": 1,
							"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
						})
						return
					}
					if legacyAttempts.Add(1) <= 2 {
						w.WriteHeader(status)
						_, _ = w.Write([]byte(`{"meta":{"rc":"error"}}`))
						return
					}
					writeJSON(t, w, http.StatusOK, map[string]any{
						"meta": map[string]any{"rc": "ok"},
						"data": []map[string]any{{"_id": "c1", "mac": "02:00:00:00:00:01"}},
					})
				})

				reservations, err := c.ListDHCPReservations(context.Background(), testSiteID)
				if err != nil {
					t.Fatalf("ListDHCPReservations() error = %v", err)
				}
				if len(reservations) != 1 || reservations[0].ClientID != "c1" {
					t.Fatalf("ListDHCPReservations() = %#v", reservations)
				}
				if got := legacyAttempts.Load(); got != 3 {
					t.Fatalf("legacy attempts = %d, want 3", got)
				}
			})
		})
	}
}

func TestRetryRecoveryOnTransientTransportErrors(t *testing.T) {
	t.Parallel()

	transportErrors := []struct {
		name string
		err  error
	}{
		{name: "connection reset", err: &net.OpError{Op: "read", Err: syscall.ECONNRESET}},
		{name: "unexpected EOF", err: io.ErrUnexpectedEOF},
		{name: "connection refused", err: &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}},
	}

	for _, tc := range transportErrors {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var attempts atomic.Int32
			base := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if attempts.Add(1) <= 2 {
					return nil, tc.err
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"data":[],"totalCount":0}`)),
					Request:    req,
				}, nil
			})

			c, err := New(Config{
				BaseURL:      "https://unifi.example.com",
				APIKey:       testAPIKey,
				RetryMinWait: time.Millisecond,
				RetryMaxWait: 5 * time.Millisecond,
			})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			c.httpClient.Transport.(*retryRoundTripper).base = base

			if _, err := c.ListSites(context.Background()); err != nil {
				t.Fatalf("ListSites() error = %v", err)
			}
			if got := attempts.Load(); got != 3 {
				t.Fatalf("attempts = %d, want 3", got)
			}
		})
	}
}

func TestRetryDoesNotRetryPermanentErrorsOrLegacyMetaErrors(t *testing.T) {
	t.Parallel()

	permanentStatuses := []int{
		http.StatusBadRequest,
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusConflict,
		http.StatusUnprocessableEntity,
		http.StatusInternalServerError,
	}

	for _, status := range permanentStatuses {
		status := status
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			var attempts atomic.Int32
			c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				writeJSON(t, w, status, map[string]any{"code": "ERR", "message": "permanent"})
			})

			if _, err := c.ListSites(context.Background()); err == nil {
				t.Fatalf("expected error for status %d", status)
			}
			if got := attempts.Load(); got != 1 {
				t.Fatalf("attempts = %d, want 1 (no retries for status %d)", got, status)
			}
		})
	}

	t.Run("legacy HTTP 200 with meta.rc != ok", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			writeJSON(t, w, http.StatusOK, map[string]any{
				"meta": map[string]any{"rc": "error", "msg": "api.err.Invalid"},
				"data": []any{},
			})
		})

		err := c.doLegacyRequest(context.Background(), http.MethodGet, []string{"s", "default", "rest", "user"}, nil, nil)
		if err == nil {
			t.Fatal("expected legacy meta error")
		}
		if got := attempts.Load(); got != 1 {
			t.Fatalf("attempts = %d, want 1", got)
		}
	})
}

func TestRetryAfterHeaderParsingAndOverride(t *testing.T) {
	t.Parallel()

	fixedNow := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

	t.Run("parseRetryAfter formats", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			value  string
			want   time.Duration
			wantOK bool
		}{
			{value: "", wantOK: false},
			{value: "0", want: 0, wantOK: true},
			{value: " 15 ", want: 15 * time.Second, wantOK: true},
			{value: "-5", wantOK: false},
			{value: fixedNow.Add(12 * time.Second).Format(http.TimeFormat), want: 12 * time.Second, wantOK: true},
			{value: fixedNow.Add(-10 * time.Second).Format(http.TimeFormat), want: 0, wantOK: true},
			{value: "not-a-date", wantOK: false},
		}
		for _, tc := range cases {
			got, ok := parseRetryAfter(tc.value, fixedNow)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("parseRetryAfter(%q) = (%v, %v), want (%v, %v)", tc.value, got, ok, tc.want, tc.wantOK)
			}
		}
	})

	t.Run("Retry-After overrides default backoff and caps at maxWait", func(t *testing.T) {
		t.Parallel()
		rt := newRetryRoundTripper(http.DefaultTransport, retryConfig{
			maxRetries: 4,
			minWait:    1 * time.Second,
			maxWait:    10 * time.Second,
			now:        func() time.Time { return fixedNow },
			jitter:     func(ceiling time.Duration) time.Duration { return ceiling },
		})

		// Delta-seconds overrides 1s default backoff with 4s.
		if got := rt.retryDelay(0, "4"); got != 4*time.Second {
			t.Fatalf("retryDelay(0, 4) = %v, want 4s", got)
		}
		// HTTP-date overrides default backoff with 7s.
		if got := rt.retryDelay(0, fixedNow.Add(7*time.Second).Format(http.TimeFormat)); got != 7*time.Second {
			t.Fatalf("retryDelay(0, HTTP-date) = %v, want 7s", got)
		}
		// Capped by maxWait (10s).
		if got := rt.retryDelay(0, "60"); got != 10*time.Second {
			t.Fatalf("retryDelay(0, 60) = %v, want 10s cap", got)
		}
	})

	t.Run("end-to-end Retry-After waits at least requested duration", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if attempts.Add(1) == 1 {
				// Use Retry-After: 1s with maxWait capped to 60ms so test stays fast
				// while proving Retry-After overrides 1ms default minWait.
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			writeJSON(t, w, http.StatusOK, map[string]any{"data": []any{}, "totalCount": 0})
		}))
		t.Cleanup(server.Close)

		c, err := New(Config{
			BaseURL:      server.URL,
			APIKey:       testAPIKey,
			RetryMinWait: 1 * time.Millisecond,
			RetryMaxWait: 60 * time.Millisecond,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		start := time.Now()
		if _, err := c.ListSites(context.Background()); err != nil {
			t.Fatalf("ListSites() error = %v", err)
		}
		elapsed := time.Since(start)
		if elapsed < 50*time.Millisecond {
			t.Fatalf("elapsed = %v, want >= 50ms (Retry-After capped at 60ms overriding 1ms backoff)", elapsed)
		}
		if got := attempts.Load(); got != 2 {
			t.Fatalf("attempts = %d, want 2", got)
		}
	})
}

func TestRetryContextCancellationStopsWaitImmediately(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)

	c, err := New(Config{
		BaseURL:      server.URL,
		APIKey:       testAPIKey,
		RetryMinWait: 10 * time.Second,
		RetryMaxWait: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err = c.ListSites(ctx)
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ListSites() error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("elapsed = %v, expected immediate cancellation during retry wait", elapsed)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("attempts = %d, want 1", got)
	}
}

func TestRetryMethodSafetyForPOSTAndPUT(t *testing.T) {
	t.Parallel()

	t.Run("POST retries on 429 and 503 with rewound body", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
			status := status
			t.Run(http.StatusText(status), func(t *testing.T) {
				t.Parallel()
				var (
					mu     sync.Mutex
					bodies []string
				)
				c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
					body, _ := io.ReadAll(r.Body)
					mu.Lock()
					bodies = append(bodies, string(body))
					attempt := len(bodies)
					mu.Unlock()
					if attempt == 1 {
						w.WriteHeader(status)
						return
					}
					writeJSON(t, w, http.StatusCreated, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
				})

				err := c.doLegacyRequestWithExpectedStatus(
					context.Background(),
					http.MethodPost,
					[]string{"s", "default", "rest", "user"},
					map[string]string{"mac": "02:00:00:00:00:01"},
					nil,
					http.StatusCreated,
				)
				if err != nil {
					t.Fatalf("POST failed: %v", err)
				}
				if len(bodies) != 2 {
					t.Fatalf("attempts = %d, want 2", len(bodies))
				}
				if bodies[0] != bodies[1] || !strings.Contains(bodies[1], "02:00:00:00:00:01") {
					t.Fatalf("rewound body mismatch: attempt1=%q attempt2=%q", bodies[0], bodies[1])
				}
			})
		}
	})

	t.Run("POST does not retry on 502 or 504", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusBadGateway, http.StatusGatewayTimeout} {
			status := status
			t.Run(http.StatusText(status), func(t *testing.T) {
				t.Parallel()
				var attempts atomic.Int32
				c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
					attempts.Add(1)
					w.WriteHeader(status)
				})

				err := c.doLegacyRequestWithExpectedStatus(
					context.Background(),
					http.MethodPost,
					[]string{"s", "default", "rest", "user"},
					map[string]string{"mac": "02:00:00:00:00:01"},
					nil,
					http.StatusCreated,
				)
				if err == nil {
					t.Fatalf("expected error for POST %d", status)
				}
				if got := attempts.Load(); got != 1 {
					t.Fatalf("POST %d attempts = %d, want 1 (must not retry)", status, got)
				}
			})
		}
	})

	t.Run("POST retries on pre-send dial error but not post-connect read reset", func(t *testing.T) {
		t.Parallel()

		// Pre-send dial error -> retries.
		var dialAttempts atomic.Int32
		rtDial := newRetryRoundTripper(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if dialAttempts.Add(1) == 1 {
				return nil, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
			}
			body, _ := io.ReadAll(req.Body)
			if string(body) != `{"ok":true}` {
				t.Errorf("rewound POST body = %q, want {\"ok\":true}", string(body))
			}
			return &http.Response{StatusCode: http.StatusCreated, Body: http.NoBody, Request: req}, nil
		}), retryConfig{maxRetries: 2, minWait: time.Millisecond, maxWait: 5 * time.Millisecond})

		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://unifi.example.com/test", bytes.NewReader([]byte(`{"ok":true}`)))
		resp, err := rtDial.RoundTrip(req)
		if err != nil {
			t.Fatalf("POST dial retry error = %v", err)
		}
		_ = resp.Body.Close()
		if got := dialAttempts.Load(); got != 2 {
			t.Fatalf("dialAttempts = %d, want 2", got)
		}

		// Post-connect read reset -> does NOT retry.
		var readAttempts atomic.Int32
		rtRead := newRetryRoundTripper(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			readAttempts.Add(1)
			return nil, &net.OpError{Op: "read", Err: syscall.ECONNRESET}
		}), retryConfig{maxRetries: 2, minWait: time.Millisecond, maxWait: 5 * time.Millisecond})

		req2, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://unifi.example.com/test", bytes.NewReader([]byte(`{"ok":true}`)))
		if _, err := rtRead.RoundTrip(req2); err == nil {
			t.Fatal("expected read reset error")
		}
		if got := readAttempts.Load(); got != 1 {
			t.Fatalf("readAttempts = %d, want 1 (POST must not retry after connect)", got)
		}
	})

	t.Run("POST with non-rewindable body does not retry", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		rt := newRetryRoundTripper(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			attempts.Add(1)
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody, Request: req}, nil
		}), retryConfig{maxRetries: 2, minWait: time.Millisecond, maxWait: 5 * time.Millisecond})

		// io.NopCloser around a non-rewindable reader leaves req.GetBody == nil.
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://unifi.example.com/test", io.NopCloser(strings.NewReader("stream")))
		req.GetBody = nil
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip error = %v", err)
		}
		_ = resp.Body.Close()
		if got := attempts.Load(); got != 1 {
			t.Fatalf("attempts = %d, want 1 when GetBody is nil", got)
		}
	})

	t.Run("PUT retries on 502 and 504 with rewound body", func(t *testing.T) {
		t.Parallel()
		var (
			mu     sync.Mutex
			bodies []string
		)
		c := newFastRetryClient(t, func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			bodies = append(bodies, string(body))
			attempt := len(bodies)
			mu.Unlock()
			if attempt == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			if attempt == 2 {
				w.WriteHeader(http.StatusGatewayTimeout)
				return
			}
			writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
		})

		err := c.doLegacyRequest(context.Background(), http.MethodPut, []string{"s", "default", "rest", "user", "c1"}, map[string]bool{"use_fixedip": true}, nil)
		if err != nil {
			t.Fatalf("PUT failed: %v", err)
		}
		if len(bodies) != 3 {
			t.Fatalf("attempts = %d, want 3", len(bodies))
		}
		if bodies[0] != bodies[2] {
			t.Fatalf("PUT rewound body mismatch: %q vs %q", bodies[0], bodies[2])
		}
	})
}

func TestPerAttemptTimeoutAppliesPerAttemptNotTotal(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			// Stall longer than attemptTimeout on attempt 1.
			select {
			case <-r.Context().Done():
			case <-time.After(500 * time.Millisecond):
			}
			return
		}
		// Succeed quickly on attempt 2.
		writeJSON(t, w, http.StatusOK, map[string]any{"data": []any{}, "totalCount": 0})
	}))
	t.Cleanup(server.Close)

	c, err := New(Config{
		BaseURL:        server.URL,
		APIKey:         testAPIKey,
		RequestTimeout: 60 * time.Millisecond,
		RetryMinWait:   time.Millisecond,
		RetryMaxWait:   5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if _, err := c.ListSites(context.Background()); err != nil {
		t.Fatalf("ListSites() error = %v, want recovery after per-attempt timeout", err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("attempts = %d, want 2", got)
	}
}

type trackingReadCloser struct {
	data    *bytes.Reader
	drained atomic.Bool
	closed  atomic.Bool
}

func (t *trackingReadCloser) Read(p []byte) (int, error) {
	n, err := t.data.Read(p)
	if errors.Is(err, io.EOF) {
		t.drained.Store(true)
	}
	return n, err
}

func (t *trackingReadCloser) Close() error {
	t.closed.Store(true)
	return nil
}

func TestRetryDrainsAndClosesDiscardedBodyAndRespectsZeroMaxRetries(t *testing.T) {
	t.Parallel()

	t.Run("drains and closes discarded response body", func(t *testing.T) {
		t.Parallel()
		firstBody := &trackingReadCloser{data: bytes.NewReader([]byte("retry me"))}
		var attempts atomic.Int32
		rt := newRetryRoundTripper(roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if attempts.Add(1) == 1 {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: firstBody, Request: req}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: req}, nil
		}), retryConfig{maxRetries: 2, minWait: time.Millisecond, maxWait: 5 * time.Millisecond})

		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://unifi.example.com/test", nil)
		resp, err := rt.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip error = %v", err)
		}
		_ = resp.Body.Close()

		if !firstBody.drained.Load() || !firstBody.closed.Load() {
			t.Fatalf("discarded body drained=%v closed=%v, want both true", firstBody.drained.Load(), firstBody.closed.Load())
		}
	})

	t.Run("max_retries=0 disables retries", func(t *testing.T) {
		t.Parallel()
		var attempts atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		t.Cleanup(server.Close)

		zero := 0
		c, err := New(Config{
			BaseURL:    server.URL,
			APIKey:     testAPIKey,
			MaxRetries: &zero,
		})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}

		if _, err := c.ListSites(context.Background()); err == nil {
			t.Fatal("expected 503 error")
		}
		if got := attempts.Load(); got != 1 {
			t.Fatalf("attempts = %d, want 1 when max_retries=0", got)
		}
	})
}
