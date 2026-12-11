package client

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestSwitchingInventory(t *testing.T) {
	t.Parallel()

	t.Run("ListVPNServers", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/vpn/servers" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"id": testResourceID, "enabled": true, "name": "WireGuard", "type": "WIREGUARD", "metadata": map[string]any{"origin": "USER_DEFINED"}},
				},
			})
		})

		got, err := c.ListVPNServers(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListVPNServers() error = %v", err)
		}
		want := []VPNServer{{ID: testResourceID, Enabled: true, Name: "WireGuard", Type: "WIREGUARD", Metadata: ReferenceMetadata{Origin: "USER_DEFINED"}}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListVPNServers() = %#v, want %#v", got, want)
		}

		if _, err := c.ListVPNServers(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListVPNServers(invalid) error = nil, want error")
		}
	})

	t.Run("ListSiteToSiteVPNTunnels", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/vpn/site-to-site-tunnels" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"id": testResourceID, "name": "Branch IPsec", "type": "IPSEC", "metadata": map[string]any{"origin": "USER_DEFINED"}},
				},
			})
		})

		got, err := c.ListSiteToSiteVPNTunnels(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("ListSiteToSiteVPNTunnels() error = %v", err)
		}
		want := []SiteToSiteVPNTunnel{{ID: testResourceID, Name: "Branch IPsec", Type: "IPSEC", Metadata: ReferenceMetadata{Origin: "USER_DEFINED"}}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListSiteToSiteVPNTunnels() = %#v, want %#v", got, want)
		}

		if _, err := c.ListSiteToSiteVPNTunnels(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListSiteToSiteVPNTunnels(invalid) error = nil, want error")
		}
	})

	t.Run("ListDPIApplications", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/dpi/applications" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"id": 100, "name": "SSH"},
				},
			})
		})

		got, err := c.ListDPIApplications(context.Background())
		if err != nil {
			t.Fatalf("ListDPIApplications() error = %v", err)
		}
		want := []DPIApplication{{ID: 100, Name: "SSH"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListDPIApplications() = %#v, want %#v", got, want)
		}
	})

	t.Run("ListDPIApplicationCategories", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/dpi/categories" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"id": 13, "name": "Network Protocols"},
				},
			})
		})

		got, err := c.ListDPIApplicationCategories(context.Background())
		if err != nil {
			t.Fatalf("ListDPIApplicationCategories() error = %v", err)
		}
		want := []DPIApplicationCategory{{ID: 13, Name: "Network Protocols"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListDPIApplicationCategories() = %#v, want %#v", got, want)
		}
	})

	t.Run("ListCountries", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/countries" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"code": "US", "name": "United States"},
				},
			})
		})

		got, err := c.ListCountries(context.Background())
		if err != nil {
			t.Fatalf("ListCountries() error = %v", err)
		}
		want := []Country{{Code: "US", Name: "United States"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("ListCountries() = %#v, want %#v", got, want)
		}
	})
}
