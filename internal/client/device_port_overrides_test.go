package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// lagAPI serves one switch whose port 1 shows a PUT only after staleReads
// more device reads, like a controller that is still provisioning the switch.
type lagAPI struct {
	mu         sync.Mutex
	shown      string
	pending    string
	staleReads int
	reads      int
}

func newLagClient(t *testing.T, staleReads int, applies bool) (*Client, *lagAPI) {
	t.Helper()
	api := &lagAPI{shown: "Port 3", staleReads: staleReads}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		switch {
		case r.URL.Path == "/integration/v1/sites":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":[{"id":"`+ipsSuppressionTestSite+`","internalReference":"default","name":"Default"}],"totalCount":1}`)
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/stat/device":
			api.reads++
			if api.pending != "" {
				if api.staleReads == 0 && applies {
					api.shown, api.pending = api.pending, ""
				} else {
					api.staleReads--
				}
			}
			_, _ = fmt.Fprintf(w, `{"meta":{"rc":"ok"},"data":[{"_id":"d1","mac":"0c:00:00:00:00:09","port_overrides":[{"port_idx":3,"name":%q}]}]}`, api.shown)
		case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/device/d1":
			api.pending = "Media player"
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[]}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	c, err := New(Config{BaseURL: server.URL, APIKey: "fake-api-key"})
	if err != nil {
		t.Fatal(err)
	}
	c.portSettleInterval = time.Millisecond
	c.portSettleTimeout = 2 * time.Second
	return c, api
}

// A controller that shows the change only after a few reads: the write returns
// the new value instead of the stale one.
func TestSetDevicePortOverrideWaitsForTheController(t *testing.T) {
	c, api := newLagClient(t, 3, true)
	stored, err := c.SetDevicePortOverride(context.Background(), ipsSuppressionTestSite, "0c:00:00:00:00:09", PortOverride{PortIdx: 3, Name: portName("Media player")})
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name == nil || *stored.Name != "Media player" {
		t.Fatalf("name = %v, want Media player", stored.Name)
	}
	// One read before the PUT, three stale ones, then the new value.
	if api.reads != 5 {
		t.Fatalf("device reads = %d, want 5", api.reads)
	}
}

// A controller that never applies the change: after the timeout the last read
// comes back, so Terraform still reports the difference.
func TestSetDevicePortOverrideReturnsTheLastReadAfterTheTimeout(t *testing.T) {
	c, _ := newLagClient(t, 0, false)
	c.portSettleTimeout = 20 * time.Millisecond
	stored, err := c.SetDevicePortOverride(context.Background(), ipsSuppressionTestSite, "0c:00:00:00:00:09", PortOverride{PortIdx: 3, Name: portName("Media player")})
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name == nil || *stored.Name != "Port 3" {
		t.Fatalf("name = %v, want the controller's Port 3", stored.Name)
	}
}

func TestSetDevicePortOverrideStopsWithTheContext(t *testing.T) {
	c, _ := newLagClient(t, 0, false)
	c.portSettleInterval = 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, err := c.SetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:00:00:00:00:09", PortOverride{PortIdx: 3, Name: portName("Media player")}); err == nil {
		t.Fatal("want the context's error")
	}
}

func TestPortOverrideShows(t *testing.T) {
	stored := &PortOverride{PortIdx: 3, Name: portName("Media player"), NativeNetworkconfID: "net-b", TaggedVLANMgmt: "custom", ExcludedNetworkconfIDs: []string{"b", "a"}}
	for _, tc := range []struct {
		name    string
		written PortOverride
		want    bool
	}{
		{"all fields, exclusions in another order", PortOverride{Name: portName("Media player"), NativeNetworkconfID: "net-b", TaggedVLANMgmt: "custom", ExcludedNetworkconfIDs: []string{"a", "b"}}, true},
		{"unsent fields aren't compared", PortOverride{Name: portName("Media player")}, true},
		{"other name", PortOverride{Name: portName("Port 3")}, false},
		{"other network", PortOverride{NativeNetworkconfID: "lab"}, false},
		{"other tagged mode", PortOverride{TaggedVLANMgmt: "block_all"}, false},
		{"other exclusions", PortOverride{ExcludedNetworkconfIDs: []string{"a"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := portOverrideShows(stored, tc.written); got != tc.want {
				t.Fatalf("portOverrideShows = %v, want %v", got, tc.want)
			}
		})
	}
}

func portName(name string) *string { return &name }

func TestPortOverrideShowsNoStoredName(t *testing.T) {
	if portOverrideShows(&PortOverride{PortIdx: 3}, PortOverride{PortIdx: 3, Name: portName("Media player")}) {
		t.Fatal("a written name must not match a port without one")
	}
}
