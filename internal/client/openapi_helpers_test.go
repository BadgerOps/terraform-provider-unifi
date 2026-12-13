package client

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestParseUUID(t *testing.T) {
	t.Parallel()

	parsed, err := parseUUID(testSiteID)
	if err != nil {
		t.Fatalf("parseUUID(%q) error = %v", testSiteID, err)
	}
	if parsed.String() != testSiteID {
		t.Fatalf("parseUUID() = %q, want %q", parsed.String(), testSiteID)
	}

	if _, err := parseUUID(testInvalidUUID); err == nil {
		t.Fatal("parseUUID(invalid) error = nil, want error")
	}
}

func TestRequireStatusAndJSON(t *testing.T) {
	t.Parallel()

	t.Run("requireStatus expected status", func(t *testing.T) {
		t.Parallel()
		if err := requireStatus(http.StatusCreated, nil, http.StatusOK, http.StatusCreated); err != nil {
			t.Fatalf("requireStatus() error = %v", err)
		}
	})

	t.Run("requireStatus structured API error", func(t *testing.T) {
		t.Parallel()
		err := requireStatus(http.StatusBadRequest, []byte(`{"code":"BAD_REQ","message":"invalid field"}`), http.StatusOK)
		if err == nil {
			t.Fatal("requireStatus() error = nil, want error")
		}
		if got := err.Error(); !strings.Contains(got, "BAD_REQ") || !strings.Contains(got, "invalid field") {
			t.Fatalf("error = %q, want code and message", got)
		}
	})

	t.Run("requireStatus raw 500 error", func(t *testing.T) {
		t.Parallel()
		err := requireStatus(http.StatusInternalServerError, []byte("plain failure"), http.StatusOK)
		if err == nil || !strings.Contains(err.Error(), "plain failure") {
			t.Fatalf("error = %v, want raw body", err)
		}
	})

	t.Run("requireStatus unexpected 2xx status", func(t *testing.T) {
		t.Parallel()
		err := requireStatus(http.StatusAccepted, []byte("queued"), http.StatusOK)
		if err == nil || !strings.Contains(err.Error(), "unexpected response status=202") {
			t.Fatalf("error = %v, want unexpected status error", err)
		}
	})

	t.Run("requireStatus 4xx JSON error redacts passphrase", func(t *testing.T) {
		t.Parallel()
		body := []byte(`{"code":"INVALID","message":"bad wifi config","securityConfiguration":{"passphrase":"SECRET_400_VALUE"}}`)
		err := requireStatus(http.StatusBadRequest, body, http.StatusCreated)
		if err == nil {
			t.Fatal("requireStatus() error = nil, want error")
		}
		got := err.Error()
		if strings.Contains(got, "SECRET_400_VALUE") {
			t.Fatalf("error leaked secret: %s", got)
		}
		if !strings.Contains(got, redactedValue) || !strings.Contains(got, "bad wifi config") {
			t.Fatalf("error = %q, want redacted marker and message", got)
		}
	})

	t.Run("requireStatus unexpected 200 status redacts passphrase", func(t *testing.T) {
		t.Parallel()
		body := []byte(`{"securityConfiguration":{"passphrase":"SECRET_200_VALUE"}}`)
		err := requireStatus(http.StatusOK, body, http.StatusCreated)
		if err == nil {
			t.Fatal("requireStatus() error = nil, want error")
		}
		got := err.Error()
		if strings.Contains(got, "SECRET_200_VALUE") {
			t.Fatalf("error leaked secret: %s", got)
		}
		if !strings.Contains(got, "unexpected response status=200") || !strings.Contains(got, redactedValue) {
			t.Fatalf("error = %q, want unexpected status and redacted marker", got)
		}
	})

	t.Run("requireStatus unexpected 2xx status truncates oversized body", func(t *testing.T) {
		t.Parallel()
		body := []byte(strings.Repeat("x", maxErrorBodyBytes+500))
		err := requireStatus(http.StatusAccepted, body, http.StatusOK)
		if err == nil {
			t.Fatal("requireStatus() error = nil, want error")
		}
		got := err.Error()
		if !strings.Contains(got, truncatedBodySuffix) {
			t.Fatalf("error = %q, want truncation suffix", got)
		}
		if len(got) > maxErrorBodyBytes+len("unexpected response status=202 body=") {
			t.Fatalf("error length = %d, exceeds expected bound", len(got))
		}
	})

	t.Run("requireJSON success and errors", func(t *testing.T) {
		t.Parallel()
		val := 42
		got, err := requireJSON(http.StatusOK, []byte(`42`), &val, http.StatusOK)
		if err != nil || got == nil || *got != 42 {
			t.Fatalf("requireJSON() = %v, %v; want 42, nil", got, err)
		}

		if _, err := requireJSON[int](http.StatusOK, []byte(""), nil, http.StatusOK); err == nil || !strings.Contains(err.Error(), "unexpected empty response body") {
			t.Fatalf("requireJSON(nil) error = %v, want empty body error", err)
		}

		if _, err := requireJSON[int](http.StatusNotFound, []byte(`{"message":"missing"}`), nil, http.StatusOK); !IsNotFound(err) {
			t.Fatalf("requireJSON(404) error = %v, want not found", err)
		}
	})
}

func TestTranscode(t *testing.T) {
	t.Parallel()

	type target struct {
		Name string `json:"name"`
	}

	t.Run("valid struct conversion", func(t *testing.T) {
		t.Parallel()
		got, err := transcode[target](map[string]any{"name": "lan"})
		if err != nil || got.Name != "lan" {
			t.Fatalf("transcode() = %#v, %v; want name=lan", got, err)
		}
	})

	t.Run("nil interface and typed nil pointer", func(t *testing.T) {
		t.Parallel()
		got, err := transcode[target](nil)
		if err != nil || got != (target{}) {
			t.Fatalf("transcode(nil) = %#v, %v; want zero value", got, err)
		}

		var nilPtr *target
		got, err = transcode[target](nilPtr)
		if err != nil || got != (target{}) {
			t.Fatalf("transcode(typed nil) = %#v, %v; want zero value", got, err)
		}
	})

	t.Run("marshal error", func(t *testing.T) {
		t.Parallel()
		if _, err := transcode[target](make(chan int)); err == nil || !strings.Contains(err.Error(), "marshal value") {
			t.Fatalf("transcode(chan) error = %v, want marshal error", err)
		}
	})

	t.Run("unmarshal type mismatch error", func(t *testing.T) {
		t.Parallel()
		if _, err := transcode[target](map[string]any{"name": 12345}); err == nil || !strings.Contains(err.Error(), "unmarshal value") {
			t.Fatalf("transcode(mismatch) error = %v, want unmarshal error", err)
		}
	})
}

func TestJSONBodyReader(t *testing.T) {
	t.Parallel()

	reader, err := jsonBodyReader(map[string]string{"name": "wan"})
	if err != nil {
		t.Fatalf("jsonBodyReader() error = %v", err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	if string(raw) != `{"name":"wan"}` {
		t.Fatalf("body = %q, want %q", string(raw), `{"name":"wan"}`)
	}

	if _, err := jsonBodyReader(func() {}); err == nil || !strings.Contains(err.Error(), "marshal request body") {
		t.Fatalf("jsonBodyReader(func) error = %v, want marshal error", err)
	}
}

func TestDecodeBody(t *testing.T) {
	t.Parallel()

	type sample struct {
		ID string `json:"id"`
	}

	got, err := decodeBody[sample]([]byte(`{"id":"abc"}`))
	if err != nil || got == nil || got.ID != "abc" {
		t.Fatalf("decodeBody() = %#v, %v; want id=abc", got, err)
	}

	if _, err := decodeBody[sample](nil); err == nil || !strings.Contains(err.Error(), "unexpected empty response body") {
		t.Fatalf("decodeBody(nil) error = %v, want empty body error", err)
	}

	if _, err := decodeBody[sample]([]byte("{invalid")); err == nil || !strings.Contains(err.Error(), "decode response body") {
		t.Fatalf("decodeBody(invalid) error = %v, want decode error", err)
	}
}

func TestIsNilValue(t *testing.T) {
	t.Parallel()

	var (
		nilPtr   *int
		nilSlice []string
		nilMap   map[string]string
		nilChan  chan int
		nilFunc  func()
		nonNil   = 5
	)

	testCases := []struct {
		name string
		in   any
		want bool
	}{
		{name: "untyped nil", in: nil, want: true},
		{name: "nil pointer", in: nilPtr, want: true},
		{name: "nil slice", in: nilSlice, want: true},
		{name: "nil map", in: nilMap, want: true},
		{name: "nil chan", in: nilChan, want: true},
		{name: "nil func", in: nilFunc, want: true},
		{name: "non-nil pointer", in: &nonNil, want: false},
		{name: "non-nil slice", in: []string{}, want: false},
		{name: "non-nil struct", in: struct{ A int }{A: 1}, want: false},
		{name: "primitive int", in: 42, want: false},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isNilValue(tc.in); got != tc.want {
				t.Fatalf("isNilValue(%#v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}
