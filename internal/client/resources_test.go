package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"testing"
)

func TestNetworkCRUD(t *testing.T) {
	t.Parallel()

	sample := Network{
		ID:         testResourceID,
		Management: "GATEWAY",
		Name:       "Corp",
		Enabled:    true,
		VLANID:     10,
	}

	t.Run("CreateNetwork happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/networks" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			var body Network
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if body.Name != "Corp" || body.VLANID != 10 {
				t.Errorf("request body = %#v", body)
			}
			writeJSON(t, w, http.StatusCreated, sample)
		})
		got, err := c.CreateNetwork(context.Background(), testSiteID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("CreateNetwork() = %#v, %v", got, err)
		}
	})

	t.Run("GetNetwork happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, sample)
		})
		got, err := c.GetNetwork(context.Background(), testSiteID, testResourceID)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("GetNetwork() = %#v, %v", got, err)
		}
	})

	t.Run("UpdateNetwork happy path", func(t *testing.T) {
		t.Parallel()
		var methods []string
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			methods = append(methods, r.Method)
			switch r.Method {
			case http.MethodGet, http.MethodPut:
				writeJSON(t, w, http.StatusOK, sample)
			default:
				t.Errorf("unexpected method %s", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		})
		got, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("UpdateNetwork() = %#v, %v", got, err)
		}
		if !reflect.DeepEqual(methods, []string{http.MethodGet, http.MethodPut}) {
			t.Fatalf("request sequence = %v, want [GET PUT]", methods)
		}
	})

	t.Run("DeleteNetwork 200 and 204", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusOK, http.StatusNoContent} {
			status := status
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(status)
			})
			if err := c.DeleteNetwork(context.Background(), testSiteID, testResourceID); err != nil {
				t.Fatalf("DeleteNetwork(%d) error = %v", status, err)
			}
		}
	})

	t.Run("ListNetworks happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/networks" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []Network{sample}})
		})
		got, err := c.ListNetworks(context.Background(), testSiteID)
		if err != nil || len(got) != 1 || got[0].ID != testResourceID {
			t.Fatalf("ListNetworks() = %#v, %v", got, err)
		}
	})

	t.Run("invalid UUIDs, HTTP errors, and decode failures", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusBadRequest, map[string]any{"code": "INVALID", "message": "bad"})
		})
		if _, err := c.CreateNetwork(context.Background(), testInvalidUUID, sample); err == nil {
			t.Fatal("CreateNetwork(invalid site) error = nil")
		}
		if _, err := c.GetNetwork(context.Background(), testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetNetwork(invalid site) error = nil")
		}
		if _, err := c.GetNetwork(context.Background(), testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetNetwork(invalid id) error = nil")
		}
		if _, err := c.UpdateNetwork(context.Background(), testInvalidUUID, testResourceID, sample); err == nil {
			t.Fatal("UpdateNetwork(invalid site) error = nil")
		}
		if _, err := c.UpdateNetwork(context.Background(), testSiteID, testInvalidUUID, sample); err == nil {
			t.Fatal("UpdateNetwork(invalid id) error = nil")
		}
		if err := c.DeleteNetwork(context.Background(), testInvalidUUID, testResourceID); err == nil {
			t.Fatal("DeleteNetwork(invalid site) error = nil")
		}
		if err := c.DeleteNetwork(context.Background(), testSiteID, testInvalidUUID); err == nil {
			t.Fatal("DeleteNetwork(invalid id) error = nil")
		}
		if _, err := c.ListNetworks(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListNetworks(invalid site) error = nil")
		}

		if _, err := c.CreateNetwork(context.Background(), testSiteID, sample); err == nil {
			t.Fatal("CreateNetwork(400) error = nil")
		}
		if _, err := c.GetNetwork(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("GetNetwork(400) error = nil")
		}
		if _, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateNetwork(400) error = nil")
		}
		if err := c.DeleteNetwork(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("DeleteNetwork(400) error = nil")
		}
		if _, err := c.ListNetworks(context.Background(), testSiteID); err == nil {
			t.Fatal("ListNetworks(400) error = nil")
		}

		badJSON := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("{bad"))
		})
		if _, err := badJSON.CreateNetwork(context.Background(), testSiteID, sample); err == nil {
			t.Fatal("CreateNetwork(bad json) error = nil")
		}
		if _, err := badJSON.GetNetwork(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("GetNetwork(bad json) error = nil")
		}
		if _, err := badJSON.UpdateNetwork(context.Background(), testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateNetwork(bad json) error = nil")
		}
	})
}

func TestWifiBroadcastCRUD(t *testing.T) {
	t.Parallel()

	sample := WifiBroadcast{
		ID:      testResourceID,
		Type:    "STANDARD",
		Name:    "Corp-WiFi",
		Enabled: true,
	}

	t.Run("CRUD happy paths", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/wifi/broadcasts":
				writeJSON(t, w, http.StatusCreated, sample)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/wifi/broadcasts/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodPut && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/wifi/broadcasts/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodDelete && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/wifi/broadcasts/"+testResourceID:
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/wifi/broadcasts":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []WifiBroadcast{sample}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		ctx := context.Background()
		if got, err := c.CreateWifiBroadcast(ctx, testSiteID, sample); err != nil || got.Name != "Corp-WiFi" {
			t.Fatalf("CreateWifiBroadcast() = %#v, %v", got, err)
		}
		if got, err := c.GetWifiBroadcast(ctx, testSiteID, testResourceID); err != nil || got.ID != testResourceID {
			t.Fatalf("GetWifiBroadcast() = %#v, %v", got, err)
		}
		if got, err := c.UpdateWifiBroadcast(ctx, testSiteID, testResourceID, sample); err != nil || got.ID != testResourceID {
			t.Fatalf("UpdateWifiBroadcast() = %#v, %v", got, err)
		}
		if err := c.DeleteWifiBroadcast(ctx, testSiteID, testResourceID); err != nil {
			t.Fatalf("DeleteWifiBroadcast() error = %v", err)
		}
		if got, err := c.ListWifiBroadcasts(ctx, testSiteID); err != nil || len(got) != 1 || got[0].ID != testResourceID {
			t.Fatalf("ListWifiBroadcasts() = %#v, %v", got, err)
		}
	})

	t.Run("errors and decode failures", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"message": "err"})
		})
		ctx := context.Background()
		if _, err := c.CreateWifiBroadcast(ctx, testInvalidUUID, sample); err == nil {
			t.Fatal("CreateWifiBroadcast(invalid site) error = nil")
		}
		if _, err := c.GetWifiBroadcast(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetWifiBroadcast(invalid site) error = nil")
		}
		if _, err := c.GetWifiBroadcast(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetWifiBroadcast(invalid id) error = nil")
		}
		if _, err := c.UpdateWifiBroadcast(ctx, testInvalidUUID, testResourceID, sample); err == nil {
			t.Fatal("UpdateWifiBroadcast(invalid site) error = nil")
		}
		if _, err := c.UpdateWifiBroadcast(ctx, testSiteID, testInvalidUUID, sample); err == nil {
			t.Fatal("UpdateWifiBroadcast(invalid id) error = nil")
		}
		if err := c.DeleteWifiBroadcast(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("DeleteWifiBroadcast(invalid site) error = nil")
		}
		if err := c.DeleteWifiBroadcast(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("DeleteWifiBroadcast(invalid id) error = nil")
		}
		if _, err := c.ListWifiBroadcasts(ctx, testInvalidUUID); err == nil {
			t.Fatal("ListWifiBroadcasts(invalid site) error = nil")
		}

		if _, err := c.CreateWifiBroadcast(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateWifiBroadcast(500) error = nil")
		}
		if _, err := c.GetWifiBroadcast(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetWifiBroadcast(500) error = nil")
		}
		if _, err := c.UpdateWifiBroadcast(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateWifiBroadcast(500) error = nil")
		}
		if err := c.DeleteWifiBroadcast(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("DeleteWifiBroadcast(500) error = nil")
		}
		if _, err := c.ListWifiBroadcasts(ctx, testSiteID); err == nil {
			t.Fatal("ListWifiBroadcasts(500) error = nil")
		}

		badJSON := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("{bad"))
		})
		if _, err := badJSON.CreateWifiBroadcast(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateWifiBroadcast(bad json) error = nil")
		}
		if _, err := badJSON.GetWifiBroadcast(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetWifiBroadcast(bad json) error = nil")
		}
		if _, err := badJSON.UpdateWifiBroadcast(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateWifiBroadcast(bad json) error = nil")
		}
	})
}

func TestFirewallZoneCRUD(t *testing.T) {
	t.Parallel()

	sample := FirewallZone{
		ID:         testResourceID,
		Name:       "IoT",
		NetworkIDs: []string{testZoneID1},
	}

	t.Run("CRUD happy paths", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/zones":
				writeJSON(t, w, http.StatusCreated, sample)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/zones/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodPut && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/zones/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodDelete && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/zones/"+testResourceID:
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/zones":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []FirewallZone{sample}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		ctx := context.Background()
		if got, err := c.CreateFirewallZone(ctx, testSiteID, sample); err != nil || got.Name != "IoT" {
			t.Fatalf("CreateFirewallZone() = %#v, %v", got, err)
		}
		if got, err := c.GetFirewallZone(ctx, testSiteID, testResourceID); err != nil || got.ID != testResourceID {
			t.Fatalf("GetFirewallZone() = %#v, %v", got, err)
		}
		if got, err := c.UpdateFirewallZone(ctx, testSiteID, testResourceID, sample); err != nil || got.ID != testResourceID {
			t.Fatalf("UpdateFirewallZone() = %#v, %v", got, err)
		}
		if err := c.DeleteFirewallZone(ctx, testSiteID, testResourceID); err != nil {
			t.Fatalf("DeleteFirewallZone() error = %v", err)
		}
		if got, err := c.ListFirewallZones(ctx, testSiteID); err != nil || len(got) != 1 || got[0].ID != testResourceID {
			t.Fatalf("ListFirewallZones() = %#v, %v", got, err)
		}
	})

	t.Run("errors and empty response bodies", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusBadRequest, map[string]any{"code": "INVALID", "message": "bad"})
		})
		ctx := context.Background()
		if _, err := c.CreateFirewallZone(ctx, testInvalidUUID, sample); err == nil {
			t.Fatal("CreateFirewallZone(invalid site) error = nil")
		}
		if _, err := c.GetFirewallZone(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetFirewallZone(invalid site) error = nil")
		}
		if _, err := c.GetFirewallZone(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetFirewallZone(invalid id) error = nil")
		}
		if _, err := c.UpdateFirewallZone(ctx, testInvalidUUID, testResourceID, sample); err == nil {
			t.Fatal("UpdateFirewallZone(invalid site) error = nil")
		}
		if _, err := c.UpdateFirewallZone(ctx, testSiteID, testInvalidUUID, sample); err == nil {
			t.Fatal("UpdateFirewallZone(invalid id) error = nil")
		}
		if err := c.DeleteFirewallZone(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("DeleteFirewallZone(invalid site) error = nil")
		}
		if err := c.DeleteFirewallZone(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("DeleteFirewallZone(invalid id) error = nil")
		}
		if _, err := c.ListFirewallZones(ctx, testInvalidUUID); err == nil {
			t.Fatal("ListFirewallZones(invalid site) error = nil")
		}

		if _, err := c.CreateFirewallZone(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateFirewallZone(400) error = nil")
		}
		if _, err := c.GetFirewallZone(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetFirewallZone(400) error = nil")
		}
		if _, err := c.UpdateFirewallZone(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateFirewallZone(400) error = nil")
		}
		if err := c.DeleteFirewallZone(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("DeleteFirewallZone(400) error = nil")
		}
		if _, err := c.ListFirewallZones(ctx, testSiteID); err == nil {
			t.Fatal("ListFirewallZones(400) error = nil")
		}

		// Non-JSON 200/201 triggers requireJSON nil body error.
		emptyResp := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusOK)
			}
		})
		if _, err := emptyResp.CreateFirewallZone(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateFirewallZone(empty) error = nil")
		}
		if _, err := emptyResp.GetFirewallZone(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetFirewallZone(empty) error = nil")
		}
		if _, err := emptyResp.UpdateFirewallZone(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateFirewallZone(empty) error = nil")
		}
	})
}

func TestFirewallPolicyCRUD(t *testing.T) {
	t.Parallel()

	sample := FirewallPolicy{
		ID:      testResourceID,
		Enabled: true,
		Name:    "Allow LAN to WAN",
		Action:  &FirewallPolicyAction{Type: "ALLOW"},
		Source:  &FirewallPolicyEndpoint{ZoneID: testZoneID1},
		Destination: &FirewallPolicyEndpoint{
			ZoneID: testZoneID2,
		},
		IPProtocolScope: &FirewallPolicyIPProtocolScope{IPVersion: "IPV4"},
	}

	t.Run("CRUD happy paths", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/policies":
				writeJSON(t, w, http.StatusCreated, sample)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/policies/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodPut && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/policies/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodDelete && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/policies/"+testResourceID:
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/firewall/policies":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []FirewallPolicy{sample}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		ctx := context.Background()
		if got, err := c.CreateFirewallPolicy(ctx, testSiteID, sample); err != nil || got.Name != sample.Name {
			t.Fatalf("CreateFirewallPolicy() = %#v, %v", got, err)
		}
		if got, err := c.GetFirewallPolicy(ctx, testSiteID, testResourceID); err != nil || got.ID != testResourceID {
			t.Fatalf("GetFirewallPolicy() = %#v, %v", got, err)
		}
		if got, err := c.UpdateFirewallPolicy(ctx, testSiteID, testResourceID, sample); err != nil || got.ID != testResourceID {
			t.Fatalf("UpdateFirewallPolicy() = %#v, %v", got, err)
		}
		if err := c.DeleteFirewallPolicy(ctx, testSiteID, testResourceID); err != nil {
			t.Fatalf("DeleteFirewallPolicy() error = %v", err)
		}
		if got, err := c.ListFirewallPolicies(ctx, testSiteID); err != nil || len(got) != 1 || got[0].ID != testResourceID {
			t.Fatalf("ListFirewallPolicies() = %#v, %v", got, err)
		}
	})

	t.Run("errors and decode failures", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"message": "err"})
		})
		ctx := context.Background()
		if _, err := c.CreateFirewallPolicy(ctx, testInvalidUUID, sample); err == nil {
			t.Fatal("CreateFirewallPolicy(invalid site) error = nil")
		}
		if _, err := c.GetFirewallPolicy(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetFirewallPolicy(invalid site) error = nil")
		}
		if _, err := c.GetFirewallPolicy(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetFirewallPolicy(invalid id) error = nil")
		}
		if _, err := c.UpdateFirewallPolicy(ctx, testInvalidUUID, testResourceID, sample); err == nil {
			t.Fatal("UpdateFirewallPolicy(invalid site) error = nil")
		}
		if _, err := c.UpdateFirewallPolicy(ctx, testSiteID, testInvalidUUID, sample); err == nil {
			t.Fatal("UpdateFirewallPolicy(invalid id) error = nil")
		}
		if err := c.DeleteFirewallPolicy(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("DeleteFirewallPolicy(invalid site) error = nil")
		}
		if err := c.DeleteFirewallPolicy(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("DeleteFirewallPolicy(invalid id) error = nil")
		}
		if _, err := c.ListFirewallPolicies(ctx, testInvalidUUID); err == nil {
			t.Fatal("ListFirewallPolicies(invalid site) error = nil")
		}

		if _, err := c.CreateFirewallPolicy(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateFirewallPolicy(500) error = nil")
		}
		if _, err := c.GetFirewallPolicy(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetFirewallPolicy(500) error = nil")
		}
		if _, err := c.UpdateFirewallPolicy(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateFirewallPolicy(500) error = nil")
		}
		if err := c.DeleteFirewallPolicy(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("DeleteFirewallPolicy(500) error = nil")
		}
		if _, err := c.ListFirewallPolicies(ctx, testSiteID); err == nil {
			t.Fatal("ListFirewallPolicies(500) error = nil")
		}

		badJSON := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("{bad"))
		})
		if _, err := badJSON.CreateFirewallPolicy(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateFirewallPolicy(bad json) error = nil")
		}
		if _, err := badJSON.GetFirewallPolicy(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetFirewallPolicy(bad json) error = nil")
		}
		if _, err := badJSON.UpdateFirewallPolicy(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateFirewallPolicy(bad json) error = nil")
		}
		if _, err := badJSON.ListFirewallPolicies(ctx, testSiteID); err == nil {
			t.Fatal("ListFirewallPolicies(bad json) error = nil")
		}
	})
}

func TestTrafficMatchingListCRUD(t *testing.T) {
	t.Parallel()

	sample := TrafficMatchingList{
		ID:   testResourceID,
		Type: "PORTS",
		Name: "Web Ports",
		Items: []TrafficMatchingItem{
			{Type: "PORT_NUMBER", Value: float64(443)},
		},
	}

	t.Run("CRUD happy paths", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodPost && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/traffic-matching-lists":
				writeJSON(t, w, http.StatusCreated, sample)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/traffic-matching-lists/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodPut && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/traffic-matching-lists/"+testResourceID:
				writeJSON(t, w, http.StatusOK, sample)
			case r.Method == http.MethodDelete && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/traffic-matching-lists/"+testResourceID:
				w.WriteHeader(http.StatusNoContent)
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/traffic-matching-lists":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []TrafficMatchingList{sample}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		ctx := context.Background()
		if got, err := c.CreateTrafficMatchingList(ctx, testSiteID, sample); err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("CreateTrafficMatchingList() = %#v, %v", got, err)
		}
		if got, err := c.GetTrafficMatchingList(ctx, testSiteID, testResourceID); err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("GetTrafficMatchingList() = %#v, %v", got, err)
		}
		if got, err := c.UpdateTrafficMatchingList(ctx, testSiteID, testResourceID, sample); err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("UpdateTrafficMatchingList() = %#v, %v", got, err)
		}
		if err := c.DeleteTrafficMatchingList(ctx, testSiteID, testResourceID); err != nil {
			t.Fatalf("DeleteTrafficMatchingList() error = %v", err)
		}
		if got, err := c.ListTrafficMatchingLists(ctx, testSiteID); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], sample) {
			t.Fatalf("ListTrafficMatchingLists() = %#v, %v", got, err)
		}
	})

	t.Run("errors and decode failures", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"message": "err"})
		})
		ctx := context.Background()
		if _, err := c.CreateTrafficMatchingList(ctx, testInvalidUUID, sample); err == nil {
			t.Fatal("CreateTrafficMatchingList(invalid site) error = nil")
		}
		if _, err := c.GetTrafficMatchingList(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetTrafficMatchingList(invalid site) error = nil")
		}
		if _, err := c.GetTrafficMatchingList(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetTrafficMatchingList(invalid id) error = nil")
		}
		if _, err := c.UpdateTrafficMatchingList(ctx, testInvalidUUID, testResourceID, sample); err == nil {
			t.Fatal("UpdateTrafficMatchingList(invalid site) error = nil")
		}
		if _, err := c.UpdateTrafficMatchingList(ctx, testSiteID, testInvalidUUID, sample); err == nil {
			t.Fatal("UpdateTrafficMatchingList(invalid id) error = nil")
		}
		if err := c.DeleteTrafficMatchingList(ctx, testInvalidUUID, testResourceID); err == nil {
			t.Fatal("DeleteTrafficMatchingList(invalid site) error = nil")
		}
		if err := c.DeleteTrafficMatchingList(ctx, testSiteID, testInvalidUUID); err == nil {
			t.Fatal("DeleteTrafficMatchingList(invalid id) error = nil")
		}
		if _, err := c.ListTrafficMatchingLists(ctx, testInvalidUUID); err == nil {
			t.Fatal("ListTrafficMatchingLists(invalid site) error = nil")
		}

		if _, err := c.CreateTrafficMatchingList(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateTrafficMatchingList(500) error = nil")
		}
		if _, err := c.GetTrafficMatchingList(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetTrafficMatchingList(500) error = nil")
		}
		if _, err := c.UpdateTrafficMatchingList(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateTrafficMatchingList(500) error = nil")
		}
		if err := c.DeleteTrafficMatchingList(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("DeleteTrafficMatchingList(500) error = nil")
		}
		if _, err := c.ListTrafficMatchingLists(ctx, testSiteID); err == nil {
			t.Fatal("ListTrafficMatchingLists(500) error = nil")
		}

		badJSON := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("{bad"))
		})
		if _, err := badJSON.CreateTrafficMatchingList(ctx, testSiteID, sample); err == nil {
			t.Fatal("CreateTrafficMatchingList(bad json) error = nil")
		}
		if _, err := badJSON.GetTrafficMatchingList(ctx, testSiteID, testResourceID); err == nil {
			t.Fatal("GetTrafficMatchingList(bad json) error = nil")
		}
		if _, err := badJSON.UpdateTrafficMatchingList(ctx, testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateTrafficMatchingList(bad json) error = nil")
		}
		if _, err := badJSON.ListTrafficMatchingLists(ctx, testSiteID); err == nil {
			t.Fatal("ListTrafficMatchingLists(bad json) error = nil")
		}
	})
}

func assertRawJSONEqual(t *testing.T, rawMap map[string]json.RawMessage, key, want string) {
	t.Helper()
	got, ok := rawMap[key]
	if !ok {
		t.Fatalf("missing key %q in payload: %v", key, rawMap)
	}
	var gotCompact, wantCompact bytes.Buffer
	if err := json.Compact(&gotCompact, got); err != nil {
		t.Fatalf("compact got[%q]: %v", key, err)
	}
	if err := json.Compact(&wantCompact, []byte(want)); err != nil {
		t.Fatalf("compact want[%q]: %v", key, err)
	}
	if gotCompact.String() != wantCompact.String() {
		t.Errorf("key %q = %s, want %s", key, gotCompact.String(), wantCompact.String())
	}
}

func assertKeyAbsent(t *testing.T, rawMap map[string]json.RawMessage, key string) {
	t.Helper()
	if got, ok := rawMap[key]; ok {
		t.Errorf("expected key %q to be absent, got %s", key, string(got))
	}
}

func TestUpdateNetworkPreservesUnmodelledFields(t *testing.T) {
	t.Parallel()

	const existingNetworkJSON = `{
		"id": "` + testResourceID + `",
		"default": false,
		"metadata": {"origin": "USER_DEFINED"},
		"management": "GATEWAY",
		"name": "Corp",
		"enabled": true,
		"vlanId": 20,
		"isolationEnabled": false,
		"cellularBackupEnabled": false,
		"zoneId": "zone-old",
		"internetAccessEnabled": true,
		"mdnsForwardingEnabled": true,
		"dhcpGuarding": {"trustedDhcpServerIpAddresses": ["10.20.0.1"]},
		"ipv6Configuration": {
			"interfaceType": "PREFIX_DELEGATION",
			"prefixId": "0",
			"bigCounter": 9007199254740993
		},
		"futureTopLevelKey": {"ratio": 1.50, "id": 9007199254740995},
		"ipv4Configuration": {
			"autoScaleEnabled": false,
			"hostIpAddress": "10.20.0.1",
			"prefixLength": 24,
			"additionalHostIpSubnets": ["10.20.1.0/24"],
			"natOutboundIpAddressConfiguration": [
				{"type": "AUTO", "wanInterfaceId": "wan-1"}
			],
			"futureIpv4Key": true,
			"dhcpConfiguration": {
				"mode": "SERVER",
				"ipAddressRange": {"start": "10.20.0.100", "stop": "10.20.0.200"},
				"gatewayIpAddressOverride": "10.20.0.1",
				"dnsServerIpAddressesOverride": ["1.1.1.1"],
				"leaseTimeSeconds": 86400,
				"domainName": "corp.local",
				"pingConflictDetectionEnabled": false,
				"ntpServerIpAddresses": ["10.20.0.5", "10.20.0.6"],
				"pxeConfiguration": {"serverIpAddress": "10.20.0.10", "filename": "undionly.kpxe"},
				"option43Value": "01040a140001",
				"tftpServerAddress": "10.20.0.11",
				"timeOffsetSeconds": -28800,
				"wpadUrl": "http://wpad.corp.local/wpad.dat",
				"winsServerIpAddresses": ["10.20.0.12"],
				"futureDhcpKey": 9007199254740997
			}
		}
	}`

	t.Run("preserves all 9 unmodelled fields and unknown keys while clearing omitted modelled attributes", func(t *testing.T) {
		t.Parallel()
		var putBody []byte
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet:
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(existingNetworkJSON))
			case http.MethodPut:
				var err error
				putBody, err = io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read PUT body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(putBody)
			default:
				t.Errorf("unexpected method %s", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
			}
		})

		iso := false
		cell := false
		inet := true
		mdns := false
		lease := int64(3600)
		ping := true

		// Clear zoneId, dhcpGuarding, additionalHostIpSubnets, domainName, gatewayIpAddressOverride.
		req := Network{
			ID:                    testResourceID,
			Default:               true,
			Metadata:              map[string]any{"origin": "SHOULD_STRIP"},
			Management:            "GATEWAY",
			Name:                  "Corp-Updated",
			Enabled:               true,
			VLANID:                20,
			IsolationEnabled:      &iso,
			CellularBackupEnabled: &cell,
			InternetAccessEnabled: &inet,
			MDNSForwardingEnabled: &mdns,
			IPv4Configuration: &IPv4Configuration{
				AutoScaleEnabled: false,
				HostIPAddress:    "10.20.0.1",
				PrefixLength:     24,
				DHCPConfiguration: &IPv4DHCPConfiguration{
					Mode:                         "SERVER",
					IPAddressRange:               &IPAddressRange{Start: "10.20.0.100", Stop: "10.20.0.200"},
					DNSServerIPAddressesOverride: []string{"9.9.9.9"},
					LeaseTimeSeconds:             &lease,
					PingConflictDetectionEnabled: &ping,
				},
			},
		}

		if _, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, req); err != nil {
			t.Fatalf("UpdateNetwork() error = %v", err)
		}

		var sent map[string]json.RawMessage
		if err := json.Unmarshal(putBody, &sent); err != nil {
			t.Fatalf("unmarshal PUT body: %v", err)
		}

		// Read-only fields stripped.
		assertKeyAbsent(t, sent, "id")
		assertKeyAbsent(t, sent, "default")
		assertKeyAbsent(t, sent, "metadata")

		// Cleared optional modelled fields removed.
		assertKeyAbsent(t, sent, "zoneId")
		assertKeyAbsent(t, sent, "dhcpGuarding")

		// Updated modelled fields written.
		assertRawJSONEqual(t, sent, "name", `"Corp-Updated"`)
		assertRawJSONEqual(t, sent, "mdnsForwardingEnabled", `false`)

		// Top-level unmodelled + future unknown keys preserved with raw byte fidelity.
		assertRawJSONEqual(t, sent, "ipv6Configuration", `{"interfaceType":"PREFIX_DELEGATION","prefixId":"0","bigCounter":9007199254740993}`)
		assertRawJSONEqual(t, sent, "futureTopLevelKey", `{"ratio":1.50,"id":9007199254740995}`)

		var ipv4 map[string]json.RawMessage
		if err := json.Unmarshal(sent["ipv4Configuration"], &ipv4); err != nil {
			t.Fatalf("unmarshal ipv4Configuration: %v", err)
		}
		assertKeyAbsent(t, ipv4, "additionalHostIpSubnets")
		assertRawJSONEqual(t, ipv4, "natOutboundIpAddressConfiguration", `[{"type":"AUTO","wanInterfaceId":"wan-1"}]`)
		assertRawJSONEqual(t, ipv4, "futureIpv4Key", `true`)

		var dhcp map[string]json.RawMessage
		if err := json.Unmarshal(ipv4["dhcpConfiguration"], &dhcp); err != nil {
			t.Fatalf("unmarshal dhcpConfiguration: %v", err)
		}
		assertKeyAbsent(t, dhcp, "domainName")
		assertKeyAbsent(t, dhcp, "gatewayIpAddressOverride")
		assertRawJSONEqual(t, dhcp, "dnsServerIpAddressesOverride", `["9.9.9.9"]`)
		assertRawJSONEqual(t, dhcp, "leaseTimeSeconds", `3600`)
		assertRawJSONEqual(t, dhcp, "pingConflictDetectionEnabled", `true`)
		// All 7 unmodelled DHCP fields + future key preserved.
		assertRawJSONEqual(t, dhcp, "ntpServerIpAddresses", `["10.20.0.5","10.20.0.6"]`)
		assertRawJSONEqual(t, dhcp, "pxeConfiguration", `{"serverIpAddress":"10.20.0.10","filename":"undionly.kpxe"}`)
		assertRawJSONEqual(t, dhcp, "option43Value", `"01040a140001"`)
		assertRawJSONEqual(t, dhcp, "tftpServerAddress", `"10.20.0.11"`)
		assertRawJSONEqual(t, dhcp, "timeOffsetSeconds", `-28800`)
		assertRawJSONEqual(t, dhcp, "wpadUrl", `"http://wpad.corp.local/wpad.dat"`)
		assertRawJSONEqual(t, dhcp, "winsServerIpAddresses", `["10.20.0.12"]`)
		assertRawJSONEqual(t, dhcp, "futureDhcpKey", `9007199254740997`)
	})

	t.Run("drops gateway-only unmodelled keys when switching GATEWAY to UNMANAGED", func(t *testing.T) {
		t.Parallel()
		var putBody []byte
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(existingNetworkJSON))
				return
			}
			putBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write(putBody)
		})

		req := Network{
			Management: "UNMANAGED",
			Name:       "Corp",
			Enabled:    true,
			VLANID:     20,
		}
		if _, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, req); err != nil {
			t.Fatalf("UpdateNetwork() error = %v", err)
		}

		var sent map[string]json.RawMessage
		if err := json.Unmarshal(putBody, &sent); err != nil {
			t.Fatalf("unmarshal PUT body: %v", err)
		}
		assertRawJSONEqual(t, sent, "management", `"UNMANAGED"`)
		assertKeyAbsent(t, sent, "ipv6Configuration")
		assertKeyAbsent(t, sent, "ipv4Configuration")
		assertKeyAbsent(t, sent, "zoneId")
		assertKeyAbsent(t, sent, "isolationEnabled")
		assertKeyAbsent(t, sent, "internetAccessEnabled")
		assertKeyAbsent(t, sent, "mdnsForwardingEnabled")
		assertKeyAbsent(t, sent, "id")
		assertKeyAbsent(t, sent, "default")
		assertKeyAbsent(t, sent, "metadata")
	})

	t.Run("drops gateway-only unmodelled keys when switching GATEWAY to SWITCH", func(t *testing.T) {
		t.Parallel()
		var putBody []byte
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(existingNetworkJSON))
				return
			}
			putBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write(putBody)
		})

		deviceID := "switch-1"
		lease := int64(86400)
		req := Network{
			Management: "SWITCH",
			Name:       "Corp",
			Enabled:    true,
			VLANID:     20,
			DeviceID:   &deviceID,
			IPv4Configuration: &IPv4Configuration{
				AutoScaleEnabled: false,
				HostIPAddress:    "10.20.0.1",
				PrefixLength:     24,
				DHCPConfiguration: &IPv4DHCPConfiguration{
					Mode:             "SERVER",
					IPAddressRange:   &IPAddressRange{Start: "10.20.0.100", Stop: "10.20.0.200"},
					LeaseTimeSeconds: &lease,
				},
			},
		}
		if _, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, req); err != nil {
			t.Fatalf("UpdateNetwork() error = %v", err)
		}

		var sent map[string]json.RawMessage
		if err := json.Unmarshal(putBody, &sent); err != nil {
			t.Fatalf("unmarshal PUT body: %v", err)
		}
		assertKeyAbsent(t, sent, "ipv6Configuration")

		var ipv4 map[string]json.RawMessage
		if err := json.Unmarshal(sent["ipv4Configuration"], &ipv4); err != nil {
			t.Fatalf("unmarshal ipv4Configuration: %v", err)
		}
		assertKeyAbsent(t, ipv4, "natOutboundIpAddressConfiguration")

		var dhcp map[string]json.RawMessage
		if err := json.Unmarshal(ipv4["dhcpConfiguration"], &dhcp); err != nil {
			t.Fatalf("unmarshal dhcpConfiguration: %v", err)
		}
		for _, key := range networkGatewayDHCPServerOnlyKeys {
			assertKeyAbsent(t, dhcp, key)
		}
	})

	t.Run("drops DHCP server-only unmodelled keys when switching DHCP mode SERVER to RELAY", func(t *testing.T) {
		t.Parallel()
		var putBody []byte
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(existingNetworkJSON))
				return
			}
			putBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write(putBody)
		})

		req := Network{
			Management: "GATEWAY",
			Name:       "Corp",
			Enabled:    true,
			VLANID:     20,
			IPv4Configuration: &IPv4Configuration{
				AutoScaleEnabled: false,
				HostIPAddress:    "10.20.0.1",
				PrefixLength:     24,
				DHCPConfiguration: &IPv4DHCPConfiguration{
					Mode:                  "RELAY",
					DHCPServerIPAddresses: []string{"10.0.0.53"},
				},
			},
		}
		if _, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, req); err != nil {
			t.Fatalf("UpdateNetwork() error = %v", err)
		}

		var sent map[string]json.RawMessage
		if err := json.Unmarshal(putBody, &sent); err != nil {
			t.Fatalf("unmarshal PUT body: %v", err)
		}
		// Still GATEWAY, so IPv6 and outbound NAT stay preserved.
		assertRawJSONEqual(t, sent, "ipv6Configuration", `{"interfaceType":"PREFIX_DELEGATION","prefixId":"0","bigCounter":9007199254740993}`)

		var ipv4 map[string]json.RawMessage
		if err := json.Unmarshal(sent["ipv4Configuration"], &ipv4); err != nil {
			t.Fatalf("unmarshal ipv4Configuration: %v", err)
		}
		assertRawJSONEqual(t, ipv4, "natOutboundIpAddressConfiguration", `[{"type":"AUTO","wanInterfaceId":"wan-1"}]`)

		var dhcp map[string]json.RawMessage
		if err := json.Unmarshal(ipv4["dhcpConfiguration"], &dhcp); err != nil {
			t.Fatalf("unmarshal dhcpConfiguration: %v", err)
		}
		assertRawJSONEqual(t, dhcp, "mode", `"RELAY"`)
		assertRawJSONEqual(t, dhcp, "dhcpServerIpAddresses", `["10.0.0.53"]`)
		assertKeyAbsent(t, dhcp, "ipAddressRange")
		assertKeyAbsent(t, dhcp, "leaseTimeSeconds")
		assertKeyAbsent(t, dhcp, "pingConflictDetectionEnabled")
		for _, key := range networkGatewayDHCPServerOnlyKeys {
			assertKeyAbsent(t, dhcp, key)
		}
	})

	t.Run("error paths on empty, null, and PUT failure", func(t *testing.T) {
		t.Parallel()
		if _, err := mergeNetworkUpdate([]byte(""), Network{}); err == nil {
			t.Fatal("mergeNetworkUpdate(empty) error = nil")
		}
		if _, err := mergeNetworkUpdate([]byte("null"), Network{}); err == nil {
			t.Fatal("mergeNetworkUpdate(null) error = nil")
		}
		if got := decodeNestedRawObject(map[string]json.RawMessage{"ipv4Configuration": json.RawMessage("null")}, "ipv4Configuration"); len(got) != 0 {
			t.Fatalf("decodeNestedRawObject(null) = %v, want empty", got)
		}
		if got := decodeNestedRawObject(map[string]json.RawMessage{"ipv4Configuration": json.RawMessage(`"not-an-object"`)}, "ipv4Configuration"); len(got) != 0 {
			t.Fatalf("decodeNestedRawObject(string) = %v, want empty", got)
		}

		putFail := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(existingNetworkJSON))
				return
			}
			writeJSON(t, w, http.StatusBadRequest, map[string]any{"code": "INVALID", "message": "rejected"})
		})
		if _, err := putFail.UpdateNetwork(context.Background(), testSiteID, testResourceID, Network{Management: "GATEWAY", Name: "Corp", VLANID: 20}); err == nil {
			t.Fatal("UpdateNetwork(PUT 400) error = nil")
		}
	})
}

func TestUpdateWifiBroadcastPreservesUnmodelledFields(t *testing.T) {
	t.Parallel()

	const existingWifiJSON = `{
		"id": "` + testResourceID + `",
		"default": false,
		"metadata": {"origin": "USER_DEFINED"},
		"type": "STANDARD",
		"name": "Corp-WiFi",
		"enabled": true,
		"network": {"type": "NATIVE"},
		"securityConfiguration": {"type": "OPEN"},
		"clientIsolationEnabled": false,
		"hideName": false,
		"uapsdEnabled": true,
		"multicastToUnicastConversionEnabled": false,
		"broadcastingFrequenciesGHz": [2.4, 5],
		"bandSteeringEnabled": false,
		"broadcastingDeviceFilter": {"type": "DEVICE_TAGS", "deviceTagIds": ["tag-1"]},
		"dnsAssistanceConfiguration": {"mode": "AUTO"},
		"mdnsProxyConfiguration": {"mode": "CUSTOM", "policies": [{"name": "airplay"}]},
		"multicastFilteringPolicy": {"action": "ALLOW", "sourceMacAddressFilter": ["aa:bb:cc:dd:ee:ff"]},
		"basicDataRateKbpsByFrequencyGHz": {"2.4": 12000, "5": 24000},
		"clientFilteringPolicy": {"action": "BLOCK", "macAddressFilter": ["11:22:33:44:55:66"]},
		"blackoutScheduleConfiguration": {"days": [{"type": "ALL_DAY", "day": "SUNDAY"}]},
		"hotspotConfiguration": {"type": "CAPTIVE_PORTAL"},
		"mloEnabled": true,
		"dtimPeriodByFrequencyGHzOverride": {"2.4": 1, "5": 3},
		"handoffSuggestionsConfiguration": {"enabled": true, "rssiThreshold": -75},
		"futureWifiField": {"precision": 2.50, "bigId": 9007199254740993}
	}`

	t.Run("preserves all 9 unmodelled WiFi fields and unknown keys while clearing omitted modelled attributes", func(t *testing.T) {
		t.Parallel()
		var putBody []byte
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(existingWifiJSON))
				return
			}
			putBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write(putBody)
		})

		bandSteering := true
		// Clear dnsAssistanceConfiguration and broadcastingDeviceFilter.
		req := WifiBroadcast{
			ID:                                  testResourceID,
			Type:                                "STANDARD",
			Name:                                "Corp-WiFi",
			Enabled:                             true,
			Network:                             &WifiNetworkReference{Type: "NATIVE"},
			SecurityConfiguration:               &WifiSecurityConfiguration{Type: "OPEN"},
			ClientIsolationEnabled:              false,
			HideName:                            false,
			UAPSDEnabled:                        true,
			MulticastToUnicastConversionEnabled: false,
			BroadcastingFrequenciesGHz:          []float64{2.4, 5},
			BandSteeringEnabled:                 &bandSteering,
			Metadata:                            map[string]any{"origin": "SHOULD_STRIP"},
		}

		if _, err := c.UpdateWifiBroadcast(context.Background(), testSiteID, testResourceID, req); err != nil {
			t.Fatalf("UpdateWifiBroadcast() error = %v", err)
		}

		var sent map[string]json.RawMessage
		if err := json.Unmarshal(putBody, &sent); err != nil {
			t.Fatalf("unmarshal PUT body: %v", err)
		}

		// Read-only fields stripped.
		assertKeyAbsent(t, sent, "id")
		assertKeyAbsent(t, sent, "default")
		assertKeyAbsent(t, sent, "metadata")

		// Cleared modelled optional fields deleted.
		assertKeyAbsent(t, sent, "dnsAssistanceConfiguration")
		assertKeyAbsent(t, sent, "broadcastingDeviceFilter")

		// Updated modelled attribute written.
		assertRawJSONEqual(t, sent, "bandSteeringEnabled", `true`)

		// All 9 unmodelled WiFi fields + future unknown field preserved with byte fidelity.
		assertRawJSONEqual(t, sent, "mdnsProxyConfiguration", `{"mode":"CUSTOM","policies":[{"name":"airplay"}]}`)
		assertRawJSONEqual(t, sent, "multicastFilteringPolicy", `{"action":"ALLOW","sourceMacAddressFilter":["aa:bb:cc:dd:ee:ff"]}`)
		assertRawJSONEqual(t, sent, "basicDataRateKbpsByFrequencyGHz", `{"2.4":12000,"5":24000}`)
		assertRawJSONEqual(t, sent, "clientFilteringPolicy", `{"action":"BLOCK","macAddressFilter":["11:22:33:44:55:66"]}`)
		assertRawJSONEqual(t, sent, "blackoutScheduleConfiguration", `{"days":[{"type":"ALL_DAY","day":"SUNDAY"}]}`)
		assertRawJSONEqual(t, sent, "hotspotConfiguration", `{"type":"CAPTIVE_PORTAL"}`)
		assertRawJSONEqual(t, sent, "mloEnabled", `true`)
		assertRawJSONEqual(t, sent, "dtimPeriodByFrequencyGHzOverride", `{"2.4":1,"5":3}`)
		assertRawJSONEqual(t, sent, "handoffSuggestionsConfiguration", `{"enabled":true,"rssiThreshold":-75}`)
		assertRawJSONEqual(t, sent, "futureWifiField", `{"precision":2.50,"bigId":9007199254740993}`)
	})

	t.Run("drops STANDARD-only unmodelled keys when switching STANDARD to IOT_OPTIMIZED while keeping common keys", func(t *testing.T) {
		t.Parallel()
		var putBody []byte
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				_, _ = w.Write([]byte(existingWifiJSON))
				return
			}
			putBody, _ = io.ReadAll(r.Body)
			_, _ = w.Write(putBody)
		})

		req := WifiBroadcast{
			Type:                                "IOT_OPTIMIZED",
			Name:                                "Corp-IoT",
			Enabled:                             true,
			Network:                             &WifiNetworkReference{Type: "NATIVE"},
			SecurityConfiguration:               &WifiSecurityConfiguration{Type: "OPEN"},
			ClientIsolationEnabled:              false,
			HideName:                            false,
			UAPSDEnabled:                        true,
			MulticastToUnicastConversionEnabled: false,
		}

		if _, err := c.UpdateWifiBroadcast(context.Background(), testSiteID, testResourceID, req); err != nil {
			t.Fatalf("UpdateWifiBroadcast() error = %v", err)
		}

		var sent map[string]json.RawMessage
		if err := json.Unmarshal(putBody, &sent); err != nil {
			t.Fatalf("unmarshal PUT body: %v", err)
		}

		assertRawJSONEqual(t, sent, "type", `"IOT_OPTIMIZED"`)
		// STANDARD-only modelled & unmodelled keys removed.
		assertKeyAbsent(t, sent, "broadcastingFrequenciesGHz")
		assertKeyAbsent(t, sent, "bandSteeringEnabled")
		assertKeyAbsent(t, sent, "dnsAssistanceConfiguration")
		assertKeyAbsent(t, sent, "hotspotConfiguration")
		assertKeyAbsent(t, sent, "mloEnabled")
		assertKeyAbsent(t, sent, "dtimPeriodByFrequencyGHzOverride")
		assertKeyAbsent(t, sent, "handoffSuggestionsConfiguration")
		// Read-only keys stripped.
		assertKeyAbsent(t, sent, "id")
		assertKeyAbsent(t, sent, "default")
		assertKeyAbsent(t, sent, "metadata")
		// Common unmodelled keys preserved on IOT_OPTIMIZED.
		assertRawJSONEqual(t, sent, "mdnsProxyConfiguration", `{"mode":"CUSTOM","policies":[{"name":"airplay"}]}`)
		assertRawJSONEqual(t, sent, "multicastFilteringPolicy", `{"action":"ALLOW","sourceMacAddressFilter":["aa:bb:cc:dd:ee:ff"]}`)
		assertRawJSONEqual(t, sent, "basicDataRateKbpsByFrequencyGHz", `{"2.4":12000,"5":24000}`)
		assertRawJSONEqual(t, sent, "clientFilteringPolicy", `{"action":"BLOCK","macAddressFilter":["11:22:33:44:55:66"]}`)
		assertRawJSONEqual(t, sent, "blackoutScheduleConfiguration", `{"days":[{"type":"ALL_DAY","day":"SUNDAY"}]}`)
	})

	t.Run("error paths on empty, null, and PUT failure", func(t *testing.T) {
		t.Parallel()
		if _, err := mergeWifiBroadcastUpdate([]byte(""), WifiBroadcast{}); err == nil {
			t.Fatal("mergeWifiBroadcastUpdate(empty) error = nil")
		}
		if _, err := mergeWifiBroadcastUpdate([]byte("null"), WifiBroadcast{}); err == nil {
			t.Fatal("mergeWifiBroadcastUpdate(null) error = nil")
		}

		putFail := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(existingWifiJSON))
				return
			}
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"message": "boom"})
		})
		if _, err := putFail.UpdateWifiBroadcast(context.Background(), testSiteID, testResourceID, WifiBroadcast{Type: "STANDARD", Name: "Corp-WiFi"}); err == nil {
			t.Fatal("UpdateWifiBroadcast(PUT 500) error = nil")
		}
	})
}
