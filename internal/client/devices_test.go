package client

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestListDevices(t *testing.T) {
	t.Parallel()

	t.Run("happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/devices" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"offset":     0,
				"limit":      defaultPageLimit,
				"count":      1,
				"totalCount": 1,
				"data": []map[string]any{
					{
						"id":                testResourceID,
						"name":              "Core Switch",
						"model":             "USW-Pro-24",
						"macAddress":        "0c:ea:14:00:00:01",
						"ipAddress":         "192.0.2.10",
						"state":             "ONLINE",
						"supported":         true,
						"firmwareUpdatable": false,
						"firmwareVersion":   "7.0.50",
						"features":          []string{"switching"},
						"interfaces":        []string{"ports"},
					},
				},
			})
		})

		devices, err := c.ListDevices(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListDevices() error = %v", err)
		}
		if len(devices) != 1 || devices[0].ID != testResourceID || devices[0].Name != "Core Switch" || devices[0].MacAddress != "0c:ea:14:00:00:01" {
			t.Fatalf("ListDevices() = %#v", devices)
		}
	})

	t.Run("invalid site id", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			t.Error("unexpected HTTP request for invalid site UUID")
			w.WriteHeader(http.StatusInternalServerError)
		})
		if _, err := c.ListDevices(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListDevices(invalid) error = nil, want error")
		}
	})

	t.Run("http error", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusForbidden, map[string]any{"code": "FORBIDDEN", "message": "denied"})
		})
		if _, err := c.ListDevices(context.Background(), testSiteID); err == nil {
			t.Fatal("ListDevices(403) error = nil, want error")
		}
	})
}

func TestResolveDeviceIDsByMAC(t *testing.T) {
	t.Parallel()

	t.Run("empty input returns nil without network call", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			t.Error("unexpected HTTP call for empty MAC list")
			w.WriteHeader(http.StatusInternalServerError)
		})
		ids, err := c.ResolveDeviceIDsByMAC(context.Background(), testSiteID, nil)
		if err != nil || ids != nil {
			t.Fatalf("ResolveDeviceIDsByMAC(nil) = %v, %v; want nil, nil", ids, err)
		}
	})

	t.Run("case insensitive matching skips unknown MACs", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 2,
				"data": []map[string]any{
					{"id": testResourceID, "name": "SW-1", "macAddress": "0c:ea:14:00:00:01"},
					{"id": testResourceID2, "name": "SW-2", "macAddress": "0C:EA:14:00:00:02"},
				},
			})
		})

		got, err := c.ResolveDeviceIDsByMAC(context.Background(), testSiteID, []string{
			"0C:EA:14:00:00:01",
			"ff:ff:ff:ff:ff:ff",
			"0c:ea:14:00:00:02",
		})
		if err != nil {
			t.Fatalf("ResolveDeviceIDsByMAC() error = %v", err)
		}
		want := []string{testResourceID, testResourceID2}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ResolveDeviceIDsByMAC() = %v, want %v", got, want)
		}
	})

	t.Run("propagates ListDevices error", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"message": "boom"})
		})
		if _, err := c.ResolveDeviceIDsByMAC(context.Background(), testSiteID, []string{"0c:ea:14:00:00:01"}); err == nil {
			t.Fatal("ResolveDeviceIDsByMAC() error = nil, want error")
		}
	})
}
