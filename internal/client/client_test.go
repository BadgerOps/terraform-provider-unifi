package client

import (
	"testing"
	"time"
)

func TestNormalizeBaseURL(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		in   string
		want string
	}{
		{name: "root", in: "https://controller.example.com", want: "https://controller.example.com/integration"},
		{name: "with path", in: "https://controller.example.com/proxy/network", want: "https://controller.example.com/proxy/network/integration"},
		{name: "already integration", in: "https://controller.example.com/proxy/network/integration", want: "https://controller.example.com/proxy/network/integration"},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeBaseURL(testCase.in)
			if err != nil {
				t.Fatalf("normalizeBaseURL() error = %v", err)
			}

			if got.String() != testCase.want {
				t.Fatalf("normalizeBaseURL() = %q, want %q", got.String(), testCase.want)
			}
		})
	}
}

func TestNormalizeLegacyBaseURL(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		in   string
		want string
	}{
		{name: "root", in: "https://controller.example.com", want: "https://controller.example.com/proxy/network/api"},
		{name: "with proxy network path", in: "https://controller.example.com/proxy/network", want: "https://controller.example.com/proxy/network/api"},
		{name: "with proxy network api path", in: "https://controller.example.com/proxy/network/api", want: "https://controller.example.com/proxy/network/api"},
		{name: "from integration path", in: "https://controller.example.com/integration", want: "https://controller.example.com/proxy/network/api"},
		{name: "from proxy network integration path", in: "https://controller.example.com/proxy/network/integration", want: "https://controller.example.com/proxy/network/api"},
		{name: "with reverse proxy prefix", in: "https://controller.example.com/unifi/proxy/network", want: "https://controller.example.com/unifi/proxy/network/api"},
		{name: "with reverse proxy prefix from integration path", in: "https://controller.example.com/unifi/proxy/network/integration", want: "https://controller.example.com/unifi/proxy/network/api"},
		{name: "site manager cloud connector", in: "https://api.ui.com/v1/connector/consoles/CONSOLE-ID/network", want: "https://api.ui.com/v1/connector/consoles/CONSOLE-ID/network/api"},
		{name: "site manager cloud connector from integration path", in: "https://api.ui.com/v1/connector/consoles/CONSOLE-ID/network/integration", want: "https://api.ui.com/v1/connector/consoles/CONSOLE-ID/network/api"},
		{name: "site manager cloud connector with trailing slash", in: "https://api.ui.com/v1/connector/consoles/CONSOLE-ID/network/", want: "https://api.ui.com/v1/connector/consoles/CONSOLE-ID/network/api"},
		{name: "network path that is not a connector", in: "https://controller.example.com/network", want: "https://controller.example.com/network/proxy/network/api"},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeLegacyBaseURL(testCase.in)
			if err != nil {
				t.Fatalf("normalizeLegacyBaseURL() error = %v", err)
			}

			if got.String() != testCase.want {
				t.Fatalf("normalizeLegacyBaseURL() = %q, want %q", got.String(), testCase.want)
			}
		})
	}
}

func TestNewRequestTimeout(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name     string
		timeout  time.Duration
		expected time.Duration
		wantErr  bool
	}{
		{name: "zero selects default", timeout: 0, expected: DefaultRequestTimeout},
		{name: "explicit value is applied", timeout: 5 * time.Minute, expected: 5 * time.Minute},
		{name: "negative is rejected", timeout: -1 * time.Second, wantErr: true},
	}

	for _, testCase := range testCases {
		testCase := testCase
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			apiClient, err := New(Config{
				BaseURL:        "https://unifi.example.com",
				APIKey:         "key",
				RequestTimeout: testCase.timeout,
			})
			if testCase.wantErr {
				if err == nil {
					t.Fatal("New() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if apiClient.httpClient.Timeout != 0 {
				t.Fatalf("httpClient.Timeout = %v, want 0 (per-attempt timeout is enforced by retryRoundTripper)", apiClient.httpClient.Timeout)
			}
			rt, ok := apiClient.httpClient.Transport.(*retryRoundTripper)
			if !ok {
				t.Fatalf("httpClient.Transport = %T, want *retryRoundTripper", apiClient.httpClient.Transport)
			}
			if rt.attemptTimeout != testCase.expected {
				t.Fatalf("retryRoundTripper.attemptTimeout = %v, want %v", rt.attemptTimeout, testCase.expected)
			}
		})
	}
}

func TestNewRetryConfig(t *testing.T) {
	t.Parallel()

	intPtr := func(v int) *int { return &v }

	testCases := []struct {
		name           string
		maxRetries     *int
		minWait        time.Duration
		maxWait        time.Duration
		wantMaxRetries int
		wantMinWait    time.Duration
		wantMaxWait    time.Duration
		wantErr        bool
	}{
		{
			name:           "defaults",
			wantMaxRetries: DefaultMaxRetries,
			wantMinWait:    DefaultRetryMinWait,
			wantMaxWait:    DefaultRetryMaxWait,
		},
		{
			name:           "explicit zero retries disables retries",
			maxRetries:     intPtr(0),
			minWait:        2 * time.Second,
			maxWait:        10 * time.Second,
			wantMaxRetries: 0,
			wantMinWait:    2 * time.Second,
			wantMaxWait:    10 * time.Second,
		},
		{
			name:       "negative max_retries rejected",
			maxRetries: intPtr(-1),
			wantErr:    true,
		},
		{
			name:    "negative min_wait rejected",
			minWait: -time.Second,
			wantErr: true,
		},
		{
			name:    "negative max_wait rejected",
			maxWait: -time.Second,
			wantErr: true,
		},
		{
			name:    "min_wait greater than max_wait rejected",
			minWait: 10 * time.Second,
			maxWait: 5 * time.Second,
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			apiClient, err := New(Config{
				BaseURL:      "https://unifi.example.com",
				APIKey:       "key",
				MaxRetries:   tc.maxRetries,
				RetryMinWait: tc.minWait,
				RetryMaxWait: tc.maxWait,
			})
			if tc.wantErr {
				if err == nil {
					t.Fatal("New() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			rt, ok := apiClient.httpClient.Transport.(*retryRoundTripper)
			if !ok {
				t.Fatalf("httpClient.Transport = %T, want *retryRoundTripper", apiClient.httpClient.Transport)
			}
			if rt.maxRetries != tc.wantMaxRetries || rt.minWait != tc.wantMinWait || rt.maxWait != tc.wantMaxWait {
				t.Fatalf("retry config = (%d, %v, %v), want (%d, %v, %v)",
					rt.maxRetries, rt.minWait, rt.maxWait,
					tc.wantMaxRetries, tc.wantMinWait, tc.wantMaxWait)
			}
		})
	}
}
