package client

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestFirewallReferences(t *testing.T) {
	t.Parallel()

	t.Run("ListWANs", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/wans" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"id": testResourceID, "name": "Primary WAN"},
				},
			})
		})

		got, err := c.ListWANs(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListWANs() error = %v", err)
		}
		want := []WAN{{ID: testResourceID, Name: "Primary WAN"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListWANs() = %#v, want %#v", got, want)
		}

		if _, err := c.ListWANs(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListWANs(invalid) error = nil, want error")
		}
	})

	t.Run("ListSwitchStacks preserves legacy members and 10.6 units", func(t *testing.T) {
		t.Parallel()
		role := "PRIMARY"
		order := int64(1)
		unitID := int64(1)
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/switching/switch-stacks" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			// Include both legacy "members" (controllers < 10.6) and "units"/"lags" (10.6+).
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 2,
				"data": []map[string]any{
					{
						"id":   testResourceID,
						"name": "Legacy Stack",
						"members": []map[string]any{
							{"deviceId": testZoneID1},
							{"deviceId": testZoneID2},
						},
					},
					{
						"id":   testResourceID2,
						"name": "Modern Stack",
						"units": []map[string]any{
							{"id": unitID, "macAddress": "0c:ea:14:00:00:01", "role": role, "order": order},
						},
						"lags": []map[string]any{
							{
								"id": testZoneID1,
								"members": []map[string]any{
									{"unitMacAddress": "0c:ea:14:00:00:01", "unitId": unitID, "portIdxs": []int64{1, 2}},
								},
							},
						},
					},
				},
			})
		})

		got, err := c.ListSwitchStacks(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListSwitchStacks() error = %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("len(ListSwitchStacks()) = %d, want 2", len(got))
		}
		wantMembers := []SwitchStackMember{{DeviceID: testZoneID1}, {DeviceID: testZoneID2}}
		if !reflect.DeepEqual(got[0].Members, wantMembers) {
			t.Fatalf("legacy stack members = %#v, want %#v", got[0].Members, wantMembers)
		}
		if len(got[1].Units) != 1 || got[1].Units[0].MacAddress != "0c:ea:14:00:00:01" || len(got[1].Lags) != 1 {
			t.Fatalf("modern stack = %#v", got[1])
		}

		if _, err := c.ListSwitchStacks(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListSwitchStacks(invalid) error = nil, want error")
		}
	})

	t.Run("GetLag happy path and errors", func(t *testing.T) {
		t.Parallel()
		stackID := testZoneID1
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/switching/lags/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, Lag{
				ID:            testResourceID,
				Type:          "SWITCH_STACK",
				SwitchStackID: &stackID,
				Members: []LagMember{
					{DeviceID: testZoneID2, PortIdxs: []int64{25, 26}},
				},
			})
		})

		got, err := c.GetLag(context.Background(), testSiteID, testResourceID)
		if err != nil {
			t.Fatalf("GetLag() error = %v", err)
		}
		if got.ID != testResourceID || got.Type != "SWITCH_STACK" || got.SwitchStackID == nil || *got.SwitchStackID != stackID {
			t.Fatalf("GetLag() = %#v", got)
		}

		if _, err := c.GetLag(context.Background(), testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetLag(invalid site) error = nil, want error")
		}
		if _, err := c.GetLag(context.Background(), testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetLag(invalid lag) error = nil, want error")
		}

		errClient := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusNotFound, map[string]any{"code": "NOT_FOUND", "message": "lag missing"})
		})
		if _, err := errClient.GetLag(context.Background(), testSiteID, testResourceID); !IsNotFound(err) {
			t.Fatalf("GetLag(404) error = %v, want not found", err)
		}

		badJSONClient := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("not-json"))
		})
		if _, err := badJSONClient.GetLag(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("GetLag(bad json) error = nil, want error")
		}
	})

	t.Run("ListMcLagDomains", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/switching/mc-lag-domains" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{
						"id":   testResourceID,
						"name": "Core MC-LAG",
						"peers": []map[string]any{
							{"role": "PRIMARY", "deviceId": testZoneID1, "linkPortIdxs": []int64{49, 50}},
						},
					},
				},
			})
		})

		got, err := c.ListMcLagDomains(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListMcLagDomains() error = %v", err)
		}
		if len(got) != 1 || got[0].ID != testResourceID || got[0].Name != "Core MC-LAG" || len(got[0].Peers) != 1 {
			t.Fatalf("ListMcLagDomains() = %#v", got)
		}

		if _, err := c.ListMcLagDomains(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListMcLagDomains(invalid) error = nil, want error")
		}
	})

	t.Run("ListLags", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/switching/lags" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{
						"id":            testResourceID,
						"type":          "MC_LAG",
						"mcLagDomainId": testZoneID1,
						"members": []map[string]any{
							{"deviceId": testZoneID2, "portIdxs": []int64{1, 2}},
						},
					},
				},
			})
		})

		got, err := c.ListLags(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListLags() error = %v", err)
		}
		if len(got) != 1 || got[0].ID != testResourceID || got[0].Type != "MC_LAG" {
			t.Fatalf("ListLags() = %#v", got)
		}

		if _, err := c.ListLags(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListLags(invalid) error = nil, want error")
		}
	})
}
