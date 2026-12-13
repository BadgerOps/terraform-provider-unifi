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
	"strings"
	"syscall"
	"testing"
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
