package client

import (
	"context"
	"encoding/json"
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
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, sample)
		})
		got, err := c.UpdateNetwork(context.Background(), testSiteID, testResourceID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("UpdateNetwork() = %#v, %v", got, err)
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
