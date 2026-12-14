package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	maxErrorBodyBytes   = 1024
	redactedValue       = "[REDACTED]"
	truncatedBodySuffix = "...[truncated]"
)

var sensitiveKeySubstrings = []string{
	"passphrase",
	"password",
	"passwd",
	"secret",
	"token",
	"community",
	"private_key",
	"privatekey",
	"key_data",
	"keydata",
	"api_key",
	"apikey",
	"preshared_key",
	"presharedkey",
	"pre_shared_key",
	"authorization",
	"credential",
}

type Error struct {
	StatusCode int
	Code       string
	Message    string
	Body       string
}

func (e *Error) Error() string {
	switch {
	case e == nil:
		return ""
	case e.Code != "" && e.Message != "":
		return fmt.Sprintf("unifi API error: status=%d code=%s message=%s%s", e.StatusCode, e.Code, e.Message, e.bodySuffix())
	case e.Message != "":
		return fmt.Sprintf("unifi API error: status=%d message=%s%s", e.StatusCode, e.Message, e.bodySuffix())
	default:
		return fmt.Sprintf("unifi API error: status=%d body=%s", e.StatusCode, sanitizeErrorBody(e.Body))
	}
}

// bodySuffix keeps controller detail (for example a legacy validationError)
// visible in diagnostics when the body says more than the code and message.
func (e *Error) bodySuffix() string {
	if e.Body == "" || e.Body == e.Message {
		return ""
	}
	return " body=" + sanitizeErrorBody(e.Body)
}

// sanitizeErrorBody redacts sensitive JSON fields and caps the formatted body
// length so controller error responses cannot leak secrets or flood diagnostics.
func sanitizeErrorBody(raw string) string {
	if raw == "" {
		return ""
	}
	return truncateErrorBody(redactJSONBody(raw), maxErrorBodyBytes)
}

func redactJSONBody(raw string) string {
	if !json.Valid([]byte(raw)) {
		return raw
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return raw
	}
	redacted, changed := redactJSONValue(parsed)
	if !changed {
		return raw
	}
	encoded, err := json.Marshal(redacted)
	if err != nil {
		return raw
	}
	return string(encoded)
}

func redactJSONValue(v any) (any, bool) {
	switch typed := v.(type) {
	case map[string]any:
		changed := false
		for k, val := range typed {
			if isSensitiveKey(k) {
				typed[k] = redactedValue
				changed = true
				continue
			}
			next, childChanged := redactJSONValue(val)
			if childChanged {
				typed[k] = next
				changed = true
			}
		}
		return typed, changed
	case []any:
		changed := false
		for i, item := range typed {
			next, childChanged := redactJSONValue(item)
			if childChanged {
				typed[i] = next
				changed = true
			}
		}
		return typed, changed
	default:
		return v, false
	}
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, substr := range sensitiveKeySubstrings {
		if strings.Contains(lower, substr) {
			return true
		}
	}
	return false
}

func truncateErrorBody(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	if maxBytes <= len(truncatedBodySuffix) {
		return truncatedBodySuffix[:maxBytes]
	}
	limit := maxBytes - len(truncatedBodySuffix)
	for limit > 0 && !utf8.RuneStart(s[limit]) {
		limit--
	}
	return s[:limit] + truncatedBodySuffix
}

func IsNotFound(err error) bool {
	var clientErr *Error
	return errors.As(err, &clientErr) && clientErr.StatusCode == http.StatusNotFound
}

type MissingClientError struct {
	SiteID     string
	MACAddress string
}

func (e *MissingClientError) Error() string {
	if e == nil {
		return ""
	}

	return fmt.Sprintf(
		"client with MAC %s was not found in UniFi site %s; the legacy DHCP reservation API only accepts updates for clients that already exist in the controller database, so retry after the client appears",
		e.MACAddress,
		e.SiteID,
	)
}

func IsMissingClient(err error) bool {
	var missingClientErr *MissingClientError
	return errors.As(err, &missingClientErr)
}

// isRetryableStatusCode reports whether an HTTP status code represents a
// transient controller or proxy condition worth retrying. Permanent 4xx errors
// (400, 401, 403, 404, 409, 422) and 500 responses return false.
func isRetryableStatusCode(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// IsTransient reports whether err represents a transient HTTP status (429, 502,
// 503, 504) or transient transport failure (connection reset, unexpected EOF,
// or timeout). Caller cancellations and permanent API/TLS errors return false.
func IsTransient(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}

	var clientErr *Error
	if errors.As(err, &clientErr) {
		return isRetryableStatusCode(clientErr.StatusCode)
	}

	return isTransientTransportError(err)
}

func isTransientTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}

	// Never retry TLS/certificate verification failures.
	var (
		unknownAuthorityErr x509.UnknownAuthorityError
		certInvalidErr      x509.CertificateInvalidError
		hostnameErr         x509.HostnameError
		tlsRecordErr        tls.RecordHeaderError
	)
	if errors.As(err, &unknownAuthorityErr) ||
		errors.As(err, &certInvalidErr) ||
		errors.As(err, &hostnameErr) ||
		errors.As(err, &tlsRecordErr) {
		return false
	}

	if errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.Is(err, syscall.ETIMEDOUT) ||
		errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.EHOSTUNREACH) {
		return true
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	return false
}

// isPreSendDialError reports whether err is a transient failure that occurred
// while dialing the TCP connection, before any HTTP request bytes were sent.
// This allows safe retries of non-idempotent POST requests when the controller
// is unreachable during a restart or reprovisioning window.
func isPreSendDialError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}

	var opErr *net.OpError
	if !errors.As(err, &opErr) || opErr.Op != "dial" {
		return false
	}

	return isTransientTransportError(err)
}
