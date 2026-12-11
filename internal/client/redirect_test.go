package client

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

const canaryAPIKey = "canary-api-key-marker-01"

func callAPI(ctx context.Context, c *Client, api string) error {
	if api == "integration" {
		_, err := c.ListSites(ctx)
		return err
	}
	return c.doLegacyRequest(ctx, http.MethodGet, []string{"s", "default", "rest", "user"}, nil, nil)
}

func newSinkServer(t *testing.T, useTLS bool, cert *tls.Certificate) (*httptest.Server, *atomic.Int32, *atomic.Bool) {
	t.Helper()
	var requests atomic.Int32
	var observedKey atomic.Bool
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("X-API-KEY") != "" {
			observedKey.Store(true)
		}
		w.WriteHeader(http.StatusOK)
	})
	if !useTLS {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		return server, &requests, &observedKey
	}
	if cert != nil {
		server := httptest.NewUnstartedServer(handler)
		server.TLS = &tls.Config{Certificates: []tls.Certificate{*cert}}
		server.StartTLS()
		t.Cleanup(server.Close)
		return server, &requests, &observedKey
	}
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return server, &requests, &observedKey
}

func TestRedirectPolicyBlocksCrossOriginAndDowngrades(t *testing.T) {
	t.Parallel()

	apis := []string{"integration", "legacy"}

	t.Run("default config http cross-origin", func(t *testing.T) {
		t.Parallel()
		for _, api := range apis {
			api := api
			t.Run(api, func(t *testing.T) {
				t.Parallel()
				sink, sinkRequests, observedKey := newSinkServer(t, false, nil)
				origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, sink.URL+"/capture", http.StatusFound)
				}))
				t.Cleanup(origin.Close)

				c, err := New(Config{BaseURL: origin.URL, APIKey: canaryAPIKey})
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				err = callAPI(context.Background(), c, api)
				if err == nil || !strings.Contains(err.Error(), "refusing cross-origin redirect") {
					t.Fatalf("expected cross-origin redirect error, got %v", err)
				}
				if got := sinkRequests.Load(); got != 0 {
					t.Fatalf("sink received %d requests, want 0", got)
				}
				if observedKey.Load() {
					t.Fatal("sink observed X-API-KEY")
				}
			})
		}
	})

	t.Run("allow_insecure https downgrade to http", func(t *testing.T) {
		t.Parallel()
		for _, api := range apis {
			api := api
			t.Run(api, func(t *testing.T) {
				t.Parallel()
				sink, sinkRequests, observedKey := newSinkServer(t, false, nil)
				origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, sink.URL+"/capture", http.StatusFound)
				}))
				t.Cleanup(origin.Close)

				c, err := New(Config{BaseURL: origin.URL, APIKey: canaryAPIKey, AllowInsecure: true})
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				err = callAPI(context.Background(), c, api)
				if err == nil || !strings.Contains(err.Error(), "refusing redirect scheme downgrade") {
					t.Fatalf("expected scheme downgrade error, got %v", err)
				}
				if got := sinkRequests.Load(); got != 0 {
					t.Fatalf("sink received %d requests, want 0", got)
				}
				if observedKey.Load() {
					t.Fatal("sink observed X-API-KEY")
				}
			})
		}
	})

	t.Run("allow_insecure https cross-origin port", func(t *testing.T) {
		t.Parallel()
		for _, api := range apis {
			api := api
			t.Run(api, func(t *testing.T) {
				t.Parallel()
				sink, sinkRequests, observedKey := newSinkServer(t, true, nil)
				origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, sink.URL+"/capture", http.StatusFound)
				}))
				t.Cleanup(origin.Close)

				c, err := New(Config{BaseURL: origin.URL, APIKey: canaryAPIKey, AllowInsecure: true})
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				err = callAPI(context.Background(), c, api)
				if err == nil || !strings.Contains(err.Error(), "refusing cross-origin redirect") {
					t.Fatalf("expected cross-origin redirect error, got %v", err)
				}
				if got := sinkRequests.Load(); got != 0 {
					t.Fatalf("sink received %d requests, want 0", got)
				}
				if observedKey.Load() {
					t.Fatal("sink observed X-API-KEY")
				}
			})
		}
	})

	t.Run("tls_certificate_sha256 cross-origin second port sharing cert", func(t *testing.T) {
		t.Parallel()
		for _, api := range apis {
			api := api
			t.Run(api, func(t *testing.T) {
				t.Parallel()
				var sink *httptest.Server
				var sinkRequests *atomic.Int32
				var observedKey *atomic.Bool

				origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					http.Redirect(w, r, sink.URL+"/capture", http.StatusFound)
				}))
				t.Cleanup(origin.Close)

				// Share the exact same certificate on a second port to verify
				// cross-origin port redirects are blocked even when the pin matches.
				sharedCert := origin.TLS.Certificates[0]
				sink, sinkRequests, observedKey = newSinkServer(t, true, &sharedCert)

				sum := sha256.Sum256(origin.Certificate().Raw)
				c, err := New(Config{
					BaseURL:              origin.URL,
					APIKey:               canaryAPIKey,
					TLSCertificateSHA256: hex.EncodeToString(sum[:]),
				})
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				err = callAPI(context.Background(), c, api)
				if err == nil || !strings.Contains(err.Error(), "refusing cross-origin redirect") {
					t.Fatalf("expected cross-origin redirect error, got %v", err)
				}
				if got := sinkRequests.Load(); got != 0 {
					t.Fatalf("sink received %d requests, want 0", got)
				}
				if observedKey.Load() {
					t.Fatal("sink observed X-API-KEY")
				}
			})
		}
	})
}

func TestRedirectPolicyAllowsSameOriginAndEnforcesHopLimit(t *testing.T) {
	t.Parallel()

	modes := []string{"default_http", "allow_insecure", "tls_pin"}
	apis := []string{"integration", "legacy"}

	for _, mode := range modes {
		mode := mode
		for _, api := range apis {
			api := api
			t.Run(mode+"/"+api+"/same-origin", func(t *testing.T) {
				t.Parallel()
				var finalRequests atomic.Int32
				var server *httptest.Server
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("X-API-KEY") != canaryAPIKey {
						t.Errorf("missing or wrong X-API-KEY on %s", r.URL.Path)
					}
					if r.URL.Path == "/final" {
						finalRequests.Add(1)
						w.Header().Set("Content-Type", "application/json")
						_, _ = w.Write([]byte(`{"data":[],"totalCount":0}`))
						return
					}
					http.Redirect(w, r, server.URL+"/final", http.StatusFound)
				})
				if mode == "default_http" {
					server = httptest.NewServer(handler)
				} else {
					server = httptest.NewTLSServer(handler)
				}
				t.Cleanup(server.Close)

				cfg := Config{BaseURL: server.URL, APIKey: canaryAPIKey}
				switch mode {
				case "allow_insecure":
					cfg.AllowInsecure = true
				case "tls_pin":
					sum := sha256.Sum256(server.Certificate().Raw)
					cfg.TLSCertificateSHA256 = hex.EncodeToString(sum[:])
				}

				c, err := New(cfg)
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				if err := callAPI(context.Background(), c, api); err != nil {
					t.Fatalf("same-origin redirect failed: %v", err)
				}
				if got := finalRequests.Load(); got != 1 {
					t.Fatalf("finalRequests = %d, want 1", got)
				}
			})

			t.Run(mode+"/"+api+"/loop", func(t *testing.T) {
				t.Parallel()
				var redirects atomic.Int32
				var server *httptest.Server
				handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					redirects.Add(1)
					http.Redirect(w, r, server.URL+"/loop", http.StatusFound)
				})
				if mode == "default_http" {
					server = httptest.NewServer(handler)
				} else {
					server = httptest.NewTLSServer(handler)
				}
				t.Cleanup(server.Close)

				cfg := Config{BaseURL: server.URL, APIKey: canaryAPIKey}
				switch mode {
				case "allow_insecure":
					cfg.AllowInsecure = true
				case "tls_pin":
					sum := sha256.Sum256(server.Certificate().Raw)
					cfg.TLSCertificateSHA256 = hex.EncodeToString(sum[:])
				}

				c, err := New(cfg)
				if err != nil {
					t.Fatalf("New() error = %v", err)
				}
				err = callAPI(context.Background(), c, api)
				if err == nil || !strings.Contains(err.Error(), "stopped after 10 redirects") {
					t.Fatalf("expected hop limit error, got %v", err)
				}
				if got := redirects.Load(); got != 10 {
					t.Fatalf("redirects = %d, want 10", got)
				}
			})
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestRedirectPolicyAllowsSameHostHTTPToHTTPSUpgrade(t *testing.T) {
	t.Parallel()

	apis := []string{"integration", "legacy"}
	for _, api := range apis {
		api := api
		t.Run(api, func(t *testing.T) {
			t.Parallel()
			c, err := New(Config{
				BaseURL: "http://192.0.2.1",
				APIKey:  canaryAPIKey,
			})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}

			var httpRequests, httpsRequests atomic.Int32
			c.httpClient.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("X-API-KEY") != canaryAPIKey {
					t.Errorf("missing or wrong X-API-KEY on %s", req.URL.String())
				}
				if req.URL.Scheme == "http" {
					httpRequests.Add(1)
					upgraded := *req.URL
					upgraded.Scheme = "https"
					return &http.Response{
						StatusCode: http.StatusMovedPermanently,
						Header:     http.Header{"Location": []string{upgraded.String()}},
						Body:       http.NoBody,
						Request:    req,
					}, nil
				}
				if req.URL.Scheme != "https" {
					t.Fatalf("unexpected scheme %q", req.URL.Scheme)
				}
				httpsRequests.Add(1)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"data":[],"totalCount":0}`)),
					Request:    req,
				}, nil
			})

			if err := callAPI(context.Background(), c, api); err != nil {
				t.Fatalf("same-host http->https upgrade failed: %v", err)
			}
			if got := httpRequests.Load(); got != 1 {
				t.Fatalf("httpRequests = %d, want 1", got)
			}
			if got := httpsRequests.Load(); got != 1 {
				t.Fatalf("httpsRequests = %d, want 1", got)
			}
		})
	}
}

func TestSameOriginAndRedirectPolicyRules(t *testing.T) {
	t.Parallel()

	sameOriginCases := []struct {
		name   string
		origin string
		target string
		want   bool
	}{
		{name: "exact match", origin: "https://unifi.example.com/a", target: "https://unifi.example.com/b", want: true},
		{name: "case insensitive scheme and host", origin: "HTTPS://UniFi.Example.COM/a", target: "https://unifi.example.com/b", want: true},
		{name: "implicit https 443", origin: "https://unifi.example.com/a", target: "https://unifi.example.com:443/b", want: true},
		{name: "explicit https 443 to implicit", origin: "https://unifi.example.com:443/a", target: "https://unifi.example.com/b", want: true},
		{name: "implicit http 80", origin: "http://unifi.example.com/a", target: "http://unifi.example.com:80/b", want: true},
		{name: "ipv6 implicit 443", origin: "https://[::1]/a", target: "https://[::1]:443/b", want: true},
		{name: "different port", origin: "https://unifi.example.com:8443/a", target: "https://unifi.example.com:8444/b", want: false},
		{name: "default vs non-default port", origin: "https://unifi.example.com/a", target: "https://unifi.example.com:8443/b", want: false},
		{name: "different host", origin: "https://unifi.example.com/a", target: "https://evil.example.com/b", want: false},
		{name: "different scheme", origin: "http://unifi.example.com:8443/a", target: "https://unifi.example.com:8443/b", want: false},
	}

	for _, tc := range sameOriginCases {
		tc := tc
		t.Run("sameOrigin/"+tc.name, func(t *testing.T) {
			t.Parallel()
			originURL, err := url.Parse(tc.origin)
			if err != nil {
				t.Fatalf("parse origin: %v", err)
			}
			targetURL, err := url.Parse(tc.target)
			if err != nil {
				t.Fatalf("parse target: %v", err)
			}
			if got := sameOrigin(originURL, targetURL); got != tc.want {
				t.Fatalf("sameOrigin(%q, %q) = %v, want %v", tc.origin, tc.target, got, tc.want)
			}
		})
	}

	policyCases := []struct {
		name        string
		pinRequired bool
		via         []string
		target      string
		wantErr     string
	}{
		{
			name:   "http to https default port upgrade",
			via:    []string{"http://192.0.2.1/a"},
			target: "https://192.0.2.1/b",
		},
		{
			name:   "http explicit 80 to https explicit 443 upgrade",
			via:    []string{"http://192.0.2.1:80/a"},
			target: "https://192.0.2.1:443/b",
		},
		{
			name:   "http to https case-insensitive host upgrade",
			via:    []string{"HTTP://UniFi.Example.COM/a"},
			target: "HTTPS://unifi.example.com:443/b",
		},
		{
			name:   "http to https ipv6 default port upgrade",
			via:    []string{"http://[::1]/a"},
			target: "https://[::1]:443/b",
		},
		{
			name:   "http to https same explicit port upgrade",
			via:    []string{"http://192.0.2.1:8443/a"},
			target: "https://192.0.2.1:8443/b",
		},
		{
			name:   "http to https then https same host",
			via:    []string{"http://192.0.2.1/a", "https://192.0.2.1/b"},
			target: "https://192.0.2.1/c",
		},
		{
			name:    "http default port to https non-443 rejected",
			via:     []string{"http://192.0.2.1/a"},
			target:  "https://192.0.2.1:8443/b",
			wantErr: "refusing cross-origin redirect",
		},
		{
			name:    "http non-default port to https 443 rejected",
			via:     []string{"http://192.0.2.1:8080/a"},
			target:  "https://192.0.2.1/b",
			wantErr: "refusing cross-origin redirect",
		},
		{
			name:    "http to https different host rejected",
			via:     []string{"http://192.0.2.1/a"},
			target:  "https://evil.example.com/b",
			wantErr: "refusing cross-origin redirect",
		},
		{
			name:    "https to http downgrade rejected",
			via:     []string{"https://192.0.2.1/a"},
			target:  "http://192.0.2.1/b",
			wantErr: "refusing redirect scheme downgrade",
		},
		{
			name:    "http upgraded to https then downgraded to http rejected",
			via:     []string{"http://192.0.2.1/a", "https://192.0.2.1/b"},
			target:  "http://192.0.2.1/c",
			wantErr: "refusing redirect scheme downgrade",
		},
		{
			name:        "pin non-https rejected with pin error",
			pinRequired: true,
			via:         []string{"https://unifi.example.com/a"},
			target:      "http://unifi.example.com/b",
			wantErr:     "tls_certificate_sha256 requires HTTPS redirects",
		},
	}

	for _, tc := range policyCases {
		tc := tc
		t.Run("policy/"+tc.name, func(t *testing.T) {
			t.Parallel()
			via := make([]*http.Request, len(tc.via))
			for i, raw := range tc.via {
				req, err := http.NewRequest(http.MethodGet, raw, nil)
				if err != nil {
					t.Fatalf("new via[%d] req: %v", i, err)
				}
				via[i] = req
			}
			targetReq, err := http.NewRequest(http.MethodGet, tc.target, nil)
			if err != nil {
				t.Fatalf("new target req: %v", err)
			}

			err = checkRedirectPolicy(tc.pinRequired)(targetReq, via)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("policy() unexpected error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("policy() error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
