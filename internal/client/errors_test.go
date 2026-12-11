package client

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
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
