package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
)

const (
	testAPIKey      = "test-api-key"
	testSiteID      = "11111111-1111-1111-1111-111111111111"
	testResourceID  = "22222222-2222-2222-2222-222222222222"
	testResourceID2 = "33333333-3333-3333-3333-333333333333"
	testZoneID1     = "44444444-4444-4444-4444-444444444444"
	testZoneID2     = "55555555-5555-5555-5555-555555555555"
	testInvalidUUID = "not-a-uuid"
)

// newTestClient creates a Client backed by an httptest.Server that verifies
// the standard integration API headers on every request before delegating to
// handler.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-API-KEY"); got != testAPIKey {
			t.Errorf("X-API-KEY = %q, want %q", got, testAPIKey)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want %q", got, "application/json")
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	c, err := New(Config{
		BaseURL: server.URL,
		APIKey:  testAPIKey,
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return c
}

func writeJSON(t *testing.T, w http.ResponseWriter, status int, payload any) {
	t.Helper()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		t.Errorf("encode JSON response: %v", err)
	}
}

type paginatedPage struct {
	Data       []map[string]any `json:"data"`
	Offset     int              `json:"offset"`
	Limit      int              `json:"limit"`
	Count      int              `json:"count"`
	TotalCount int64            `json:"totalCount"`
}

// paginatedServer serves pages keyed by the requested offset query parameter,
// recording every offset and limit observed. If failAtOffset >= 0 and the
// request offset matches, it responds with HTTP 500.
type paginatedServer struct {
	mu           sync.Mutex
	wantPath     string
	pages        map[int][]map[string]any
	totalCount   int64
	failAtOffset int
	offsets      []int
	limits       []int
}

func newPaginatedServer(wantPath string, pages map[int][]map[string]any, totalCount int64) *paginatedServer {
	return &paginatedServer{
		wantPath:     wantPath,
		pages:        pages,
		totalCount:   totalCount,
		failAtOffset: -1,
	}
}

func (p *paginatedServer) handler(t *testing.T) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != p.wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, p.wantPath)
		}

		offset, err := strconv.Atoi(r.URL.Query().Get("offset"))
		if err != nil {
			t.Errorf("invalid offset %q: %v", r.URL.Query().Get("offset"), err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
		if err != nil {
			t.Errorf("invalid limit %q: %v", r.URL.Query().Get("limit"), err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		p.mu.Lock()
		p.offsets = append(p.offsets, offset)
		p.limits = append(p.limits, limit)
		fail := p.failAtOffset >= 0 && offset == p.failAtOffset
		items := p.pages[offset]
		total := p.totalCount
		p.mu.Unlock()

		if fail {
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{
				"code":    "INTERNAL_ERROR",
				"message": "page fetch failed",
			})
			return
		}

		if items == nil {
			items = []map[string]any{}
		}
		writeJSON(t, w, http.StatusOK, paginatedPage{
			Data:       items,
			Offset:     offset,
			Limit:      limit,
			Count:      len(items),
			TotalCount: total,
		})
	}
}

func (p *paginatedServer) recordedOffsets() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]int, len(p.offsets))
	copy(out, p.offsets)
	return out
}

func (p *paginatedServer) recordedLimits() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]int, len(p.limits))
	copy(out, p.limits)
	return out
}
