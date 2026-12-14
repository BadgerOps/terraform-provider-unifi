package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"
	"unicode/utf8"
)

func TestErrorFormattingAndHelpers(t *testing.T) {
	t.Parallel()

	var nilErr *Error
	testCases := []struct {
		name string
		err  *Error
		want string
	}{
		{
			name: "nil error",
			err:  nilErr,
			want: "",
		},
		{
			name: "code and message with distinct body",
			err: &Error{
				StatusCode: http.StatusBadRequest,
				Code:       "INVALID",
				Message:    "bad request",
				Body:       `{"code":"INVALID","message":"bad request"}`,
			},
			want: `unifi API error: status=400 code=INVALID message=bad request body={"code":"INVALID","message":"bad request"}`,
		},
		{
			name: "code and message without body",
			err: &Error{
				StatusCode: http.StatusForbidden,
				Code:       "FORBIDDEN",
				Message:    "access denied",
			},
			want: "unifi API error: status=403 code=FORBIDDEN message=access denied",
		},
		{
			name: "message only with identical body omits duplicate body suffix",
			err: &Error{
				StatusCode: http.StatusNotFound,
				Message:    "not found",
				Body:       "not found",
			},
			want: "unifi API error: status=404 message=not found",
		},
		{
			name: "message only with extra body",
			err: &Error{
				StatusCode: http.StatusConflict,
				Message:    "conflict",
				Body:       `{"detail":"duplicate"}`,
			},
			want: `unifi API error: status=409 message=conflict body={"detail":"duplicate"}`,
		},
		{
			name: "status and raw body only",
			err: &Error{
				StatusCode: http.StatusInternalServerError,
				Body:       "upstream failure",
			},
			want: "unifi API error: status=500 body=upstream failure",
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.err.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("IsNotFound", func(t *testing.T) {
		t.Parallel()
		if !IsNotFound(&Error{StatusCode: http.StatusNotFound}) {
			t.Fatal("expected 404 Error to match IsNotFound")
		}
		if !IsNotFound(fmt.Errorf("wrapped: %w", &Error{StatusCode: http.StatusNotFound})) {
			t.Fatal("expected wrapped 404 Error to match IsNotFound")
		}
		if IsNotFound(&Error{StatusCode: http.StatusBadRequest}) {
			t.Fatal("expected 400 Error not to match IsNotFound")
		}
		if IsNotFound(errors.New("other")) {
			t.Fatal("expected plain error not to match IsNotFound")
		}
	})
}

func TestMissingClientError(t *testing.T) {
	t.Parallel()

	var nilErr *MissingClientError
	if got := nilErr.Error(); got != "" {
		t.Fatalf("(*MissingClientError)(nil).Error() = %q, want empty string", got)
	}

	err := &MissingClientError{
		SiteID:     testSiteID,
		MACAddress: "aa:bb:cc:dd:ee:ff",
	}
	msg := err.Error()
	if !strings.Contains(msg, "aa:bb:cc:dd:ee:ff") || !strings.Contains(msg, testSiteID) {
		t.Fatalf("MissingClientError.Error() = %q, want MAC and site ID", msg)
	}
	if !IsMissingClient(err) {
		t.Fatal("expected IsMissingClient to return true")
	}
	if !IsMissingClient(fmt.Errorf("wrap: %w", err)) {
		t.Fatal("expected IsMissingClient to unwrap errors")
	}
	if IsMissingClient(errors.New("other")) {
		t.Fatal("expected IsMissingClient to return false for unrelated error")
	}
}

type fakeTimeoutError struct{}

func (fakeTimeoutError) Error() string   { return "i/o timeout" }
func (fakeTimeoutError) Timeout() bool   { return true }
func (fakeTimeoutError) Temporary() bool { return true }

func TestIsTransientAndPreSendDialError(t *testing.T) {
	t.Parallel()

	transientCases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "context canceled", err: context.Canceled, want: false},
		{name: "429", err: &Error{StatusCode: http.StatusTooManyRequests}, want: true},
		{name: "502", err: &Error{StatusCode: http.StatusBadGateway}, want: true},
		{name: "503", err: &Error{StatusCode: http.StatusServiceUnavailable}, want: true},
		{name: "504", err: &Error{StatusCode: http.StatusGatewayTimeout}, want: true},
		{name: "wrapped 503", err: fmt.Errorf("wrap: %w", &Error{StatusCode: http.StatusServiceUnavailable}), want: true},
		{name: "400 permanent", err: &Error{StatusCode: http.StatusBadRequest}, want: false},
		{name: "401 permanent", err: &Error{StatusCode: http.StatusUnauthorized}, want: false},
		{name: "403 permanent", err: &Error{StatusCode: http.StatusForbidden}, want: false},
		{name: "404 permanent", err: &Error{StatusCode: http.StatusNotFound}, want: false},
		{name: "409 permanent", err: &Error{StatusCode: http.StatusConflict}, want: false},
		{name: "422 permanent", err: &Error{StatusCode: http.StatusUnprocessableEntity}, want: false},
		{name: "500 non-retryable", err: &Error{StatusCode: http.StatusInternalServerError}, want: false},
		{name: "connection reset", err: &net.OpError{Op: "read", Err: syscall.ECONNRESET}, want: true},
		{name: "unexpected EOF", err: io.ErrUnexpectedEOF, want: true},
		{name: "EOF", err: io.EOF, want: true},
		{name: "deadline exceeded", err: context.DeadlineExceeded, want: true},
		{name: "net timeout", err: fakeTimeoutError{}, want: true},
		{name: "x509 unknown authority", err: x509.UnknownAuthorityError{}, want: false},
		{name: "tls record error", err: tls.RecordHeaderError{}, want: false},
		{name: "plain error", err: errors.New("boom"), want: false},
	}

	for _, tc := range transientCases {
		tc := tc
		t.Run("IsTransient/"+tc.name, func(t *testing.T) {
			t.Parallel()
			if got := IsTransient(tc.err); got != tc.want {
				t.Fatalf("IsTransient(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}

	dialCases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", err: nil, want: false},
		{name: "dial connection refused", err: &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, want: true},
		{name: "dial timeout", err: &net.OpError{Op: "dial", Err: fakeTimeoutError{}}, want: true},
		{name: "dial canceled", err: &net.OpError{Op: "dial", Err: context.Canceled}, want: false},
		{name: "read reset", err: &net.OpError{Op: "read", Err: syscall.ECONNRESET}, want: false},
		{name: "write broken pipe", err: &net.OpError{Op: "write", Err: syscall.EPIPE}, want: false},
		{name: "unexpected EOF", err: io.ErrUnexpectedEOF, want: false},
	}

	for _, tc := range dialCases {
		tc := tc
		t.Run("isPreSendDialError/"+tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isPreSendDialError(tc.err); got != tc.want {
				t.Fatalf("isPreSendDialError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestErrorRedactsSensitiveFields(t *testing.T) {
	t.Parallel()

	secrets := []string{
		"SECRET_SSH_PW",
		"SECRET_SHA512_PW",
		"SECRET_API_TOKEN",
		"SECRET_SNMP_COMMUNITY",
		"SECRET_WIFI_PASS",
		"SECRET_X_PASSPHRASE",
		"SECRET_GENERIC_PASSWORD",
		"SECRET_RADIUS_SECRET",
		"SECRET_ACCESS_TOKEN",
		"SECRET_PRIVATE_KEY",
		"SECRET_KEY_DATA",
		"SECRET_PSK_ENTRY",
		"SECRET_MIXED_CASE",
	}

	body := `{` +
		`"meta":{"rc":"error","msg":"api.err.Invalid","mac":"aa:bb:cc:dd:ee:ff","validationError":{"field":"dst_port","pattern":"port"}},` +
		`"detail":"controller diagnostic",` +
		`"data":[{` +
		`"key":"mgmt",` +
		`"x_ssh_password":"SECRET_SSH_PW",` +
		`"x_ssh_sha512passwd":"SECRET_SHA512_PW",` +
		`"x_api_token":"SECRET_API_TOKEN",` +
		`"community":"SECRET_SNMP_COMMUNITY",` +
		`"passphrase":"SECRET_WIFI_PASS",` +
		`"x_passphrase":"SECRET_X_PASSPHRASE",` +
		`"password":"SECRET_GENERIC_PASSWORD",` +
		`"secret":"SECRET_RADIUS_SECRET",` +
		`"token":"SECRET_ACCESS_TOKEN",` +
		`"private_key":"SECRET_PRIVATE_KEY",` +
		`"key_data":"SECRET_KEY_DATA",` +
		`"preshared_keys":[{"passphrase":"SECRET_PSK_ENTRY"}],` +
		`"PassPhrase":"SECRET_MIXED_CASE"` +
		`}]}`

	cases := []struct {
		name string
		err  *Error
	}{
		{
			name: "code and message",
			err: &Error{
				StatusCode: http.StatusBadRequest,
				Code:       "error",
				Message:    "api.err.Invalid",
				Body:       body,
			},
		},
		{
			name: "message only",
			err: &Error{
				StatusCode: http.StatusBadRequest,
				Message:    "api.err.Invalid",
				Body:       body,
			},
		},
		{
			name: "raw body only",
			err: &Error{
				StatusCode: http.StatusBadRequest,
				Body:       body,
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.err.Error()
			for _, secret := range secrets {
				if strings.Contains(got, secret) {
					t.Fatalf("Error() leaked secret %q in %q", secret, got)
				}
			}
			if !strings.Contains(got, redactedValue) {
				t.Fatalf("Error() = %q, want %q", got, redactedValue)
			}
			for _, preserved := range []string{
				`"key":"mgmt"`,
				`"mac":"aa:bb:cc:dd:ee:ff"`,
				`"field":"dst_port"`,
				`"detail":"controller diagnostic"`,
			} {
				if !strings.Contains(got, preserved) {
					t.Fatalf("Error() = %q, missing non-sensitive diagnostic %q", got, preserved)
				}
			}
		})
	}
}

func TestErrorBodyTruncation(t *testing.T) {
	t.Parallel()

	t.Run("oversized plain text", func(t *testing.T) {
		t.Parallel()
		raw := strings.Repeat("a", maxErrorBodyBytes+500)
		got := sanitizeErrorBody(raw)
		if len(got) > maxErrorBodyBytes {
			t.Fatalf("len(sanitizeErrorBody) = %d, want <= %d", len(got), maxErrorBodyBytes)
		}
		if !strings.HasSuffix(got, truncatedBodySuffix) {
			t.Fatalf("sanitizeErrorBody() = %q, want suffix %q", got, truncatedBodySuffix)
		}
	})

	t.Run("oversized HTML body", func(t *testing.T) {
		t.Parallel()
		raw := "<html><body><h1>502 Bad Gateway</h1><p>" + strings.Repeat("error ", 400) + "</p></body></html>"
		err := &Error{StatusCode: http.StatusBadGateway, Body: raw}
		got := err.Error()
		if !strings.Contains(got, "<html><body><h1>502 Bad Gateway</h1>") || !strings.HasSuffix(got, truncatedBodySuffix) {
			t.Fatalf("Error() = %q, want HTML prefix and truncation suffix", got)
		}
	})

	t.Run("oversized JSON redacts before truncation", func(t *testing.T) {
		t.Parallel()
		raw := `{"passphrase":"MARKER_EARLY_SECRET","zzz_padding":"` + strings.Repeat("z", maxErrorBodyBytes+500) + `"}`
		got := sanitizeErrorBody(raw)
		if strings.Contains(got, "MARKER_EARLY_SECRET") {
			t.Fatalf("sanitizeErrorBody leaked secret before truncation: %q", got)
		}
		if !strings.Contains(got, redactedValue) {
			t.Fatalf("sanitizeErrorBody() = %q, want %q", got, redactedValue)
		}
		if len(got) > maxErrorBodyBytes || !strings.HasSuffix(got, truncatedBodySuffix) {
			t.Fatalf("sanitizeErrorBody() len=%d, want <= %d with truncation suffix", len(got), maxErrorBodyBytes)
		}
	})

	t.Run("multi-byte UTF-8 boundary", func(t *testing.T) {
		t.Parallel()
		// 3-byte UTF-8 rune repeated to cross the truncation boundary mid-rune.
		raw := strings.Repeat("→", maxErrorBodyBytes)
		got := sanitizeErrorBody(raw)
		if !utf8.ValidString(got) {
			t.Fatalf("sanitizeErrorBody produced invalid UTF-8")
		}
		if len(got) > maxErrorBodyBytes || !strings.HasSuffix(got, truncatedBodySuffix) {
			t.Fatalf("sanitizeErrorBody() len=%d, want <= %d with truncation suffix", len(got), maxErrorBodyBytes)
		}
	})

	t.Run("small truncation limit", func(t *testing.T) {
		t.Parallel()
		if got := truncateErrorBody("hello world", 5); got != truncatedBodySuffix[:5] {
			t.Fatalf("truncateErrorBody() = %q, want %q", got, truncatedBodySuffix[:5])
		}
	})
}

func TestClientErrorBodyRedactionEndToEnd(t *testing.T) {
	t.Parallel()

	t.Run("UpdateSiteSetting redacts SSH password and API token on HTTP 400", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				_, _ = fmt.Fprint(w, `{"data":[{"id":"`+testSiteID+`","internalReference":"default","name":"Default"}],"totalCount":1}`)
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/get/setting/mgmt":
				_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[{"key":"mgmt","x_ssh_enabled":false}]}`)
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/set/setting/mgmt":
				w.WriteHeader(http.StatusBadRequest)
				_, _ = fmt.Fprint(w, `{"meta":{"rc":"error","msg":"api.err.Invalid"},"data":[{"key":"mgmt","x_ssh_password":"MARKER_SSH_SECRET_VALUE","x_api_token":"MARKER_API_TOKEN_VALUE"}]}`)
			default:
				http.NotFound(w, r)
			}
		}))
		defer server.Close()

		c, err := New(Config{BaseURL: server.URL, APIKey: "test-key"})
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		_, err = c.UpdateSiteSetting(context.Background(), testSiteID, "mgmt", map[string]any{"x_ssh_enabled": true})
		if err == nil {
			t.Fatal("UpdateSiteSetting() error = nil, want error")
		}
		msg := err.Error()
		for _, leaked := range []string{"MARKER_SSH_SECRET_VALUE", "MARKER_API_TOKEN_VALUE"} {
			if strings.Contains(msg, leaked) {
				t.Fatalf("UpdateSiteSetting() error leaked %q: %s", leaked, msg)
			}
		}
		if !strings.Contains(msg, redactedValue) || !strings.Contains(msg, "api.err.Invalid") || !strings.Contains(msg, `"key":"mgmt"`) {
			t.Fatalf("UpdateSiteSetting() error = %q, want redacted value and diagnostic detail", msg)
		}
	})

	for _, tc := range []struct {
		name   string
		status int
		marker string
	}{
		{name: "CreateWifiBroadcast HTTP 400", status: http.StatusBadRequest, marker: "MARKER_WIFI_PASSPHRASE_400"},
		{name: "CreateWifiBroadcast unexpected HTTP 200", status: http.StatusOK, marker: "MARKER_WIFI_PASSPHRASE_200"},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodPost && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/wifi/broadcasts" {
					w.WriteHeader(tc.status)
					_, _ = fmt.Fprintf(w, `{"securityConfiguration":{"passphrase":%q}}`, tc.marker)
					return
				}
				http.NotFound(w, r)
			}))
			defer server.Close()

			c, err := New(Config{BaseURL: server.URL, APIKey: "test-key"})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			_, err = c.CreateWifiBroadcast(context.Background(), testSiteID, WifiBroadcast{Name: "test-ssid", Enabled: true})
			if err == nil {
				t.Fatal("CreateWifiBroadcast() error = nil, want error")
			}
			msg := err.Error()
			if strings.Contains(msg, tc.marker) {
				t.Fatalf("CreateWifiBroadcast() error leaked %q: %s", tc.marker, msg)
			}
			if !strings.Contains(msg, redactedValue) {
				t.Fatalf("CreateWifiBroadcast() error = %q, want %q", msg, redactedValue)
			}
		})
	}
}
