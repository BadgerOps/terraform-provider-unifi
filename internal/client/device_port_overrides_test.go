package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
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

func TestPortOverrideJSONPreservesRawFields(t *testing.T) {
	t.Parallel()

	var override PortOverride
	if err := json.Unmarshal([]byte(`{"port_idx":4,"name":"Uplink","poe_mode":"auto","native_networkconf_id":"net-1","tagged_vlan_mgmt":"custom","excluded_networkconf_ids":["net-2"]}`), &override); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	override.Name = portName("Core Uplink")
	override.NativeNetworkconfID = "net-3"
	override.TaggedVLANMgmt = "block_all"
	override.ExcludedNetworkconfIDs = []string{}

	raw, err := json.Marshal(override)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("Unmarshal(out) error = %v", err)
	}
	if out["poe_mode"] != "auto" || out["name"] != "Core Uplink" || out["native_networkconf_id"] != "net-3" || out["tagged_vlan_mgmt"] != "block_all" {
		t.Fatalf("marshaled port override = %#v", out)
	}
	if !reflect.DeepEqual(out["excluded_networkconf_ids"], []any{}) {
		t.Fatalf("excluded_networkconf_ids = %#v, want []", out["excluded_networkconf_ids"])
	}

	var invalid PortOverride
	if err := json.Unmarshal([]byte(`"not-an-object"`), &invalid); err == nil {
		t.Fatal("expected unmarshal error for non-object JSON")
	}
}

func TestLegacyNetworkIDsAndDeviceManagementNetwork(t *testing.T) {
	t.Parallel()

	const deviceMAC = "0c:ea:14:00:00:05"

	t.Run("LegacyNetworkIDs skips entries without external_id and handles errors", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/networkconf":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{
						{"_id": "legacy-corp", "external_id": testResourceID},
						{"_id": "legacy-no-ext", "external_id": ""},
					},
				})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})

		got, err := c.LegacyNetworkIDs(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("LegacyNetworkIDs() error = %v", err)
		}
		want := map[string]string{testResourceID: "legacy-corp"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("LegacyNetworkIDs() = %#v, want %#v", got, want)
		}

		errClient := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/integration/v1/sites" {
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
				return
			}
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"meta": map[string]any{"rc": "error", "msg": "fail"}})
		})
		if _, err := errClient.LegacyNetworkIDs(context.Background(), testSiteID); err == nil {
			t.Fatal("LegacyNetworkIDs(500) error = nil, want error")
		}
	})

	t.Run("SetDeviceManagementNetwork happy path and error cases", func(t *testing.T) {
		t.Parallel()
		var (
			mu       sync.Mutex
			mgmtNet  = "legacy-old"
			putBody  map[string]any
			failPut  bool
			failRead bool
		)
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/stat/device":
				if failRead {
					writeJSON(t, w, http.StatusInternalServerError, map[string]any{"meta": map[string]any{"rc": "error", "msg": "read fail"}})
					return
				}
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{
						{"_id": "dev-1", "mac": deviceMAC, "mgmt_network_id": mgmtNet},
					},
				})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/device/dev-1":
				if failPut {
					writeJSON(t, w, http.StatusInternalServerError, map[string]any{"meta": map[string]any{"rc": "error", "msg": "put fail"}})
					return
				}
				if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
					t.Errorf("decode put body: %v", err)
				}
				if next, ok := putBody["mgmt_network_id"].(string); ok {
					mgmtNet = next
				}
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})

		ctx := context.Background()
		got, err := c.SetDeviceManagementNetwork(ctx, testSiteID, deviceMAC, "legacy-mgmt")
		if err != nil {
			t.Fatalf("SetDeviceManagementNetwork() error = %v", err)
		}
		if got != "legacy-mgmt" || putBody["mgmt_network_id"] != "legacy-mgmt" {
			t.Fatalf("SetDeviceManagementNetwork() = %q (put=%#v), want legacy-mgmt", got, putBody)
		}

		// Unknown site
		if _, err := c.SetDeviceManagementNetwork(ctx, testResourceID, deviceMAC, "legacy-mgmt"); err == nil {
			t.Fatal("SetDeviceManagementNetwork(unknown site) error = nil")
		}
		// Unknown device
		if _, err := c.SetDeviceManagementNetwork(ctx, testSiteID, "ff:ff:ff:ff:ff:ff", "legacy-mgmt"); !IsNotFound(err) {
			t.Fatalf("SetDeviceManagementNetwork(unknown device) error = %v, want not found", err)
		}
		// PUT error
		mu.Lock()
		failPut = true
		mu.Unlock()
		if _, err := c.SetDeviceManagementNetwork(ctx, testSiteID, deviceMAC, "legacy-next"); err == nil {
			t.Fatal("SetDeviceManagementNetwork(put 500) error = nil")
		}
		// Read error
		mu.Lock()
		failPut = false
		failRead = true
		mu.Unlock()
		if _, err := c.GetDeviceManagementNetwork(ctx, testSiteID, deviceMAC); err == nil {
			t.Fatal("GetDeviceManagementNetwork(read 500) error = nil")
		}
	})
}
