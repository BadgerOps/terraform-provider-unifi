package client

import (
	"context"
	"net/http"
	"reflect"
	"testing"
)

func TestPaginatedListMethods(t *testing.T) {
	t.Parallel()

	type listMethodCase struct {
		name  string
		path  string
		item1 map[string]any
		item2 map[string]any
		item3 map[string]any
		call  func(c *Client) (int, error)
	}

	cases := []listMethodCase{
		{
			name:  "ListSites",
			path:  "/integration/v1/sites",
			item1: map[string]any{"id": testSiteID, "internalReference": "default", "name": "Default"},
			item2: map[string]any{"id": testResourceID, "internalReference": "branch", "name": "Branch"},
			item3: map[string]any{"id": testResourceID2, "internalReference": "lab", "name": "Lab"},
			call: func(c *Client) (int, error) {
				items, err := c.ListSites(context.Background())
				return len(items), err
			},
		},
		{
			name:  "ListDevices",
			path:  "/integration/v1/sites/" + testSiteID + "/devices",
			item1: map[string]any{"id": testResourceID, "name": "SW-1", "macAddress": "0c:ea:14:00:00:01"},
			item2: map[string]any{"id": testResourceID2, "name": "SW-2", "macAddress": "0c:ea:14:00:00:02"},
			item3: map[string]any{"id": testZoneID1, "name": "SW-3", "macAddress": "0c:ea:14:00:00:03"},
			call: func(c *Client) (int, error) {
				items, err := c.ListDevices(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListNetworks",
			path:  "/integration/v1/sites/" + testSiteID + "/networks",
			item1: map[string]any{"id": testResourceID, "name": "LAN", "management": "GATEWAY", "enabled": true, "vlanId": 1},
			item2: map[string]any{"id": testResourceID2, "name": "IoT", "management": "GATEWAY", "enabled": true, "vlanId": 20},
			item3: map[string]any{"id": testZoneID1, "name": "Guest", "management": "GATEWAY", "enabled": true, "vlanId": 30},
			call: func(c *Client) (int, error) {
				items, err := c.ListNetworks(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListWifiBroadcasts",
			path:  "/integration/v1/sites/" + testSiteID + "/wifi/broadcasts",
			item1: map[string]any{"id": testResourceID, "type": "STANDARD", "name": "Corp", "enabled": true},
			item2: map[string]any{"id": testResourceID2, "type": "STANDARD", "name": "IoT", "enabled": true},
			item3: map[string]any{"id": testZoneID1, "type": "STANDARD", "name": "Guest", "enabled": true},
			call: func(c *Client) (int, error) {
				items, err := c.ListWifiBroadcasts(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListFirewallZones",
			path:  "/integration/v1/sites/" + testSiteID + "/firewall/zones",
			item1: map[string]any{"id": testResourceID, "name": "Internal", "networkIds": []string{}},
			item2: map[string]any{"id": testResourceID2, "name": "External", "networkIds": []string{}},
			item3: map[string]any{"id": testZoneID1, "name": "DMZ", "networkIds": []string{}},
			call: func(c *Client) (int, error) {
				items, err := c.ListFirewallZones(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListFirewallPolicies",
			path:  "/integration/v1/sites/" + testSiteID + "/firewall/policies",
			item1: map[string]any{"id": testResourceID, "name": "P1", "enabled": true},
			item2: map[string]any{"id": testResourceID2, "name": "P2", "enabled": true},
			item3: map[string]any{"id": testZoneID1, "name": "P3", "enabled": true},
			call: func(c *Client) (int, error) {
				items, err := c.ListFirewallPolicies(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListTrafficMatchingLists",
			path:  "/integration/v1/sites/" + testSiteID + "/traffic-matching-lists",
			item1: map[string]any{"id": testResourceID, "type": "PORTS", "name": "L1"},
			item2: map[string]any{"id": testResourceID2, "type": "PORTS", "name": "L2"},
			item3: map[string]any{"id": testZoneID1, "type": "PORTS", "name": "L3"},
			call: func(c *Client) (int, error) {
				items, err := c.ListTrafficMatchingLists(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListDNSPolicies",
			path:  "/integration/v1/sites/" + testSiteID + "/dns/policies",
			item1: map[string]any{"id": testResourceID, "type": "A_RECORD", "enabled": true},
			item2: map[string]any{"id": testResourceID2, "type": "A_RECORD", "enabled": true},
			item3: map[string]any{"id": testZoneID1, "type": "A_RECORD", "enabled": true},
			call: func(c *Client) (int, error) {
				items, err := c.ListDNSPolicies(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListACLRules",
			path:  "/integration/v1/sites/" + testSiteID + "/acl-rules",
			item1: map[string]any{"id": testResourceID, "type": "IPV4", "name": "R1", "action": "ALLOW", "enabled": true},
			item2: map[string]any{"id": testResourceID2, "type": "IPV4", "name": "R2", "action": "ALLOW", "enabled": true},
			item3: map[string]any{"id": testZoneID1, "type": "IPV4", "name": "R3", "action": "ALLOW", "enabled": true},
			call: func(c *Client) (int, error) {
				items, err := c.ListACLRules(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListRadiusProfiles",
			path:  "/integration/v1/sites/" + testSiteID + "/radius/profiles",
			item1: map[string]any{"id": testResourceID, "name": "RP1"},
			item2: map[string]any{"id": testResourceID2, "name": "RP2"},
			item3: map[string]any{"id": testZoneID1, "name": "RP3"},
			call: func(c *Client) (int, error) {
				items, err := c.ListRadiusProfiles(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListDeviceTags",
			path:  "/integration/v1/sites/" + testSiteID + "/device-tags",
			item1: map[string]any{"id": testResourceID, "name": "T1", "deviceIds": []string{}},
			item2: map[string]any{"id": testResourceID2, "name": "T2", "deviceIds": []string{}},
			item3: map[string]any{"id": testZoneID1, "name": "T3", "deviceIds": []string{}},
			call: func(c *Client) (int, error) {
				items, err := c.ListDeviceTags(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListWANs",
			path:  "/integration/v1/sites/" + testSiteID + "/wans",
			item1: map[string]any{"id": testResourceID, "name": "WAN1"},
			item2: map[string]any{"id": testResourceID2, "name": "WAN2"},
			item3: map[string]any{"id": testZoneID1, "name": "WAN3"},
			call: func(c *Client) (int, error) {
				items, err := c.ListWANs(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListSwitchStacks",
			path:  "/integration/v1/sites/" + testSiteID + "/switching/switch-stacks",
			item1: map[string]any{"id": testResourceID, "name": "Stack1", "members": []map[string]any{{"deviceId": testZoneID1}}},
			item2: map[string]any{"id": testResourceID2, "name": "Stack2", "members": []map[string]any{{"deviceId": testZoneID2}}},
			item3: map[string]any{"id": testZoneID1, "name": "Stack3", "members": []map[string]any{}},
			call: func(c *Client) (int, error) {
				items, err := c.ListSwitchStacks(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListMcLagDomains",
			path:  "/integration/v1/sites/" + testSiteID + "/switching/mc-lag-domains",
			item1: map[string]any{"id": testResourceID, "name": "D1", "peers": []map[string]any{}},
			item2: map[string]any{"id": testResourceID2, "name": "D2", "peers": []map[string]any{}},
			item3: map[string]any{"id": testZoneID1, "name": "D3", "peers": []map[string]any{}},
			call: func(c *Client) (int, error) {
				items, err := c.ListMcLagDomains(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListLags",
			path:  "/integration/v1/sites/" + testSiteID + "/switching/lags",
			item1: map[string]any{"id": testResourceID, "type": "SWITCH_STACK", "members": []map[string]any{}},
			item2: map[string]any{"id": testResourceID2, "type": "MC_LAG", "members": []map[string]any{}},
			item3: map[string]any{"id": testZoneID1, "type": "SWITCH_STACK", "members": []map[string]any{}},
			call: func(c *Client) (int, error) {
				items, err := c.ListLags(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListVPNServers",
			path:  "/integration/v1/sites/" + testSiteID + "/vpn/servers",
			item1: map[string]any{"id": testResourceID, "enabled": true, "name": "VPN1", "type": "WIREGUARD"},
			item2: map[string]any{"id": testResourceID2, "enabled": true, "name": "VPN2", "type": "OPENVPN"},
			item3: map[string]any{"id": testZoneID1, "enabled": false, "name": "VPN3", "type": "L2TP"},
			call: func(c *Client) (int, error) {
				items, err := c.ListVPNServers(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListSiteToSiteVPNTunnels",
			path:  "/integration/v1/sites/" + testSiteID + "/vpn/site-to-site-tunnels",
			item1: map[string]any{"id": testResourceID, "name": "T1", "type": "IPSEC"},
			item2: map[string]any{"id": testResourceID2, "name": "T2", "type": "IPSEC"},
			item3: map[string]any{"id": testZoneID1, "name": "T3", "type": "OPENVPN"},
			call: func(c *Client) (int, error) {
				items, err := c.ListSiteToSiteVPNTunnels(context.Background(), testSiteID)
				return len(items), err
			},
		},
		{
			name:  "ListDPIApplications",
			path:  "/integration/v1/dpi/applications",
			item1: map[string]any{"id": 1, "name": "HTTP"},
			item2: map[string]any{"id": 2, "name": "HTTPS"},
			item3: map[string]any{"id": 3, "name": "SSH"},
			call: func(c *Client) (int, error) {
				items, err := c.ListDPIApplications(context.Background())
				return len(items), err
			},
		},
		{
			name:  "ListDPIApplicationCategories",
			path:  "/integration/v1/dpi/categories",
			item1: map[string]any{"id": 1, "name": "Web"},
			item2: map[string]any{"id": 2, "name": "Streaming"},
			item3: map[string]any{"id": 3, "name": "Messaging"},
			call: func(c *Client) (int, error) {
				items, err := c.ListDPIApplicationCategories(context.Background())
				return len(items), err
			},
		},
		{
			name:  "ListCountries",
			path:  "/integration/v1/countries",
			item1: map[string]any{"code": "US", "name": "United States"},
			item2: map[string]any{"code": "CA", "name": "Canada"},
			item3: map[string]any{"code": "GB", "name": "United Kingdom"},
			call: func(c *Client) (int, error) {
				items, err := c.ListCountries(context.Background())
				return len(items), err
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			t.Run("multi-page exact totalCount termination", func(t *testing.T) {
				t.Parallel()
				pager := newPaginatedServer(tc.path, map[int][]map[string]any{
					0: {tc.item1, tc.item2},
					2: {tc.item3},
				}, 3)
				c := newTestClient(t, pager.handler(t))

				got, err := tc.call(c)
				if err != nil {
					t.Fatalf("%s() error = %v", tc.name, err)
				}
				if got != 3 {
					t.Fatalf("%s() count = %d, want 3", tc.name, got)
				}
				if want := []int{0, 2}; !reflect.DeepEqual(pager.recordedOffsets(), want) {
					t.Fatalf("offsets = %v, want %v", pager.recordedOffsets(), want)
				}
				if want := []int{defaultPageLimit, defaultPageLimit}; !reflect.DeepEqual(pager.recordedLimits(), want) {
					t.Fatalf("limits = %v, want %v", pager.recordedLimits(), want)
				}
			})

			t.Run("empty trailing page terminates cleanly", func(t *testing.T) {
				t.Parallel()
				// totalCount claims 5, but offset=2 returns an empty batch.
				pager := newPaginatedServer(tc.path, map[int][]map[string]any{
					0: {tc.item1, tc.item2},
					2: {},
				}, 5)
				c := newTestClient(t, pager.handler(t))

				got, err := tc.call(c)
				if err != nil {
					t.Fatalf("%s() error = %v", tc.name, err)
				}
				if got != 2 {
					t.Fatalf("%s() count = %d, want 2", tc.name, got)
				}
				if want := []int{0, 2}; !reflect.DeepEqual(pager.recordedOffsets(), want) {
					t.Fatalf("offsets = %v, want %v", pager.recordedOffsets(), want)
				}
			})

			t.Run("mid-pagination error stops and returns error", func(t *testing.T) {
				t.Parallel()
				pager := newPaginatedServer(tc.path, map[int][]map[string]any{
					0: {tc.item1, tc.item2},
					2: {tc.item3},
				}, 3)
				pager.failAtOffset = 2
				c := newTestClient(t, pager.handler(t))

				if _, err := tc.call(c); err == nil {
					t.Fatalf("%s() error = nil, want error on page 2", tc.name)
				}
				if want := []int{0, 2}; !reflect.DeepEqual(pager.recordedOffsets(), want) {
					t.Fatalf("offsets = %v, want %v", pager.recordedOffsets(), want)
				}
			})

			t.Run("malformed 200 response returns error", func(t *testing.T) {
				t.Parallel()
				c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte("not-json"))
				})
				if _, err := tc.call(c); err == nil {
					t.Fatalf("%s(malformed) error = nil, want error", tc.name)
				}
			})
		})
	}
}
