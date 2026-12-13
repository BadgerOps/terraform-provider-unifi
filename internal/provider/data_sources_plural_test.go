package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestPluralDataSourceRegistrations(t *testing.T) {
	t.Parallel()

	p := New("test")()
	factories := p.DataSources(context.Background())

	seen := make(map[string]bool, len(factories))
	for _, factory := range factories {
		ds := factory()
		var metaResp datasource.MetadataResponse
		ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "unifi"}, &metaResp)
		if metaResp.TypeName == "" {
			t.Fatal("data source returned empty TypeName")
		}
		if seen[metaResp.TypeName] {
			t.Fatalf("duplicate data source TypeName %q", metaResp.TypeName)
		}
		seen[metaResp.TypeName] = true

		var schemaResp datasource.SchemaResponse
		ds.Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("data source %q returned schema diagnostics: %v", metaResp.TypeName, schemaResp.Diagnostics)
		}
	}

	expectedPlurals := []string{
		"unifi_sites",
		"unifi_devices",
		"unifi_networks",
		"unifi_wifi_broadcasts",
		"unifi_firewall_zones",
		"unifi_firewall_policies",
		"unifi_traffic_matching_lists",
		"unifi_dns_policies",
		"unifi_acl_rules",
		"unifi_dhcp_reservations",
		"unifi_port_forwards",
		"unifi_wan_slas",
		"unifi_radius_profiles",
		"unifi_device_tags",
		"unifi_vpn_servers",
		"unifi_site_to_site_vpn_tunnels",
		"unifi_dpi_applications",
		"unifi_dpi_application_categories",
		"unifi_countries",
		"unifi_wans",
		"unifi_switch_stacks",
		"unifi_mc_lag_domains",
		"unifi_lags",
	}

	for _, name := range expectedPlurals {
		if !seen[name] {
			t.Errorf("expected plural data source %q to be registered", name)
		}
	}

	// 21 existing singular data sources + 23 plural data sources = 44 total.
	if got := len(seen); got != 44 {
		t.Errorf("expected 44 total data sources (21 singular + 23 plural), got %d", got)
	}
}

func TestPluralHelpers(t *testing.T) {
	t.Parallel()

	var diags diag.Diagnostics
	if re := compileOptionalRegex(types.StringNull(), "name_regex", &diags); re != nil || diags.HasError() {
		t.Fatalf("expected nil regex and no diagnostics for null input, got %v, %v", re, diags)
	}
	if re := compileOptionalRegex(types.StringValue(""), "name_regex", &diags); re != nil || diags.HasError() {
		t.Fatalf("expected nil regex and no diagnostics for empty input, got %v, %v", re, diags)
	}

	re := compileOptionalRegex(types.StringValue("^corp-"), "name_regex", &diags)
	if re == nil || diags.HasError() {
		t.Fatalf("expected compiled regex without error, got %v, %v", re, diags)
	}
	if !matchesOptionalRegex(re, "corp-vlan") || matchesOptionalRegex(re, "guest-vlan") {
		t.Fatal("matchesOptionalRegex returned unexpected result")
	}

	var badDiags diag.Diagnostics
	if bad := compileOptionalRegex(types.StringValue("[unclosed"), "name_regex", &badDiags); bad != nil || !badDiags.HasError() {
		t.Fatalf("expected error diagnostic for invalid regex, got %v, %v", bad, badDiags)
	}

	if !matchesOptionalBool(types.BoolNull(), false) || !matchesOptionalBool(types.BoolValue(true), true) || matchesOptionalBool(types.BoolValue(true), false) {
		t.Fatal("matchesOptionalBool returned unexpected result")
	}
	if !matchesOptionalString(types.StringNull(), "ANY") || !matchesOptionalString(types.StringValue("ALLOW"), "ALLOW") || matchesOptionalString(types.StringValue("ALLOW"), "BLOCK") {
		t.Fatal("matchesOptionalString returned unexpected result")
	}
}

func seedExtraPluralFixtures(api *mockUniFiAPI) {
	api.mu.Lock()
	defer api.mu.Unlock()

	secondSiteID := api.newID()
	api.sites[secondSiteID] = client.Site{
		ID:                secondSiteID,
		Name:              "Branch Office",
		InternalReference: "branch",
	}

	secondNetwork := client.Network{
		ID:         api.newID(),
		Management: "UNMANAGED",
		Name:       "guest-network",
		Enabled:    false,
		VLANID:     300,
	}
	api.networks[api.siteID][secondNetwork.ID] = secondNetwork

	secondWifi := client.WifiBroadcast{
		ID:      api.newID(),
		Type:    "IOT_OPTIMIZED",
		Name:    "iot-wifi",
		Enabled: false,
		Network: &client.WifiNetworkReference{
			Type: "NATIVE",
		},
		SecurityConfiguration: &client.WifiSecurityConfiguration{
			Type: "OPEN",
		},
	}
	api.wifiBroadcasts[api.siteID][secondWifi.ID] = secondWifi

	secondZone := client.FirewallZone{
		ID:         api.newID(),
		Name:       "guest-zone",
		NetworkIDs: []string{secondNetwork.ID},
	}
	api.firewallZones[api.siteID][secondZone.ID] = secondZone

	secondPolicy := client.FirewallPolicy{
		ID:      api.newID(),
		Enabled: false,
		Name:    "block-guest",
		Action:  &client.FirewallPolicyAction{Type: "BLOCK"},
		Source:  &client.FirewallPolicyEndpoint{ZoneID: secondZone.ID},
		Destination: &client.FirewallPolicyEndpoint{
			ZoneID: api.existingZoneID,
		},
		IPProtocolScope: &client.FirewallPolicyIPProtocolScope{IPVersion: "IPV4"},
		LoggingEnabled:  false,
		Index:           10,
	}
	api.firewallPolicies[api.siteID][secondPolicy.ID] = secondPolicy

	secondTML := client.TrafficMatchingList{
		ID:   api.newID(),
		Type: "IPV4_ADDRESSES",
		Name: "blocked-ips",
		Items: []client.TrafficMatchingItem{
			{Type: "IP_ADDRESS", Value: stringPtr("203.0.113.10")},
		},
	}
	api.trafficMatchingLists[api.siteID][secondTML.ID] = secondTML

	secondDNS := client.DNSPolicy{
		ID:          api.newID(),
		Type:        "A_RECORD",
		Enabled:     false,
		Domain:      stringPtr("app.example.internal"),
		IPv4Address: stringPtr("10.200.0.50"),
	}
	api.dnsPolicies[api.siteID][secondDNS.ID] = secondDNS

	secondACL := client.ACLRule{
		ID:              api.newID(),
		Type:            "MAC",
		Enabled:         false,
		Name:            "allow-mac-acl",
		Action:          "ALLOW",
		NetworkIDFilter: stringPtr(api.existingNetworkID),
		Index:           1,
	}
	api.aclRules[api.siteID][secondACL.ID] = secondACL

	secondDHCP := client.DHCPReservation{
		ClientID:   api.newID(),
		MACAddress: "11:22:33:44:55:66",
		FixedIP:    stringPtr("10.200.0.25"),
		Enabled:    true,
		Name:       stringPtr("nas-server"),
	}
	api.dhcpReservations["default"][secondDHCP.ClientID] = secondDHCP
	thirdDHCP := client.DHCPReservation{
		ClientID:   api.newID(),
		MACAddress: "bb:22:33:44:55:77",
		FixedIP:    stringPtr("10.200.0.26"),
		Enabled:    false,
		Name:       stringPtr("disabled-printer"),
	}
	api.dhcpReservations["default"][thirdDHCP.ClientID] = thirdDHCP

	api.portForwards["pf-1"] = map[string]any{
		"_id":            "pf-1",
		"name":           "https-ingress",
		"enabled":        true,
		"pfwd_interface": "wan",
		"proto":          "tcp",
		"src":            "any",
		"dst_port":       "443",
		"fwd":            "10.200.0.10",
		"fwd_port":       "8443",
		"log":            false,
	}
	api.portForwards["pf-2"] = map[string]any{
		"_id":            "pf-2",
		"name":           "wireguard-udp",
		"enabled":        false,
		"pfwd_interface": "wan",
		"proto":          "udp",
		"src":            "any",
		"dst_port":       "51820",
		"fwd":            "10.200.0.11",
		"fwd_port":       "51820",
		"log":            true,
	}

	api.wanSLAs = []map[string]any{
		mockWANSLA(),
		{
			"_id":                 "sla-dns",
			"name":                "dns-check",
			"monitor_health_type": "ANY",
			"monitors": []any{map[string]any{
				"monitor_id": float64(2), "type": "DNS", "target": "1.1.1.1", "domain": "example.com", "interval": float64(5), "time_period": float64(60),
				"alert": map[string]any{"loss_threshold": float64(10), "latency_threshold": float64(200), "threshold_policy": "any"},
			}},
		},
	}

	secondRadius := client.RadiusProfile{ID: api.newID(), Name: "guest-radius"}
	api.radiusProfiles[api.siteID][secondRadius.ID] = secondRadius

	secondTag := client.DeviceTag{ID: api.newID(), Name: "edge-tag", DeviceIDs: []string{api.existingSwitchDeviceID}}
	api.deviceTags[api.siteID][secondTag.ID] = secondTag

	secondVPN := client.VPNServer{ID: api.newID(), Enabled: false, Name: "wireguard-vpn", Type: "WIREGUARD", Metadata: client.ReferenceMetadata{Origin: "user"}}
	api.vpnServers[api.siteID][secondVPN.ID] = secondVPN

	secondTunnel := client.SiteToSiteVPNTunnel{ID: api.newID(), Name: "branch-tunnel", Type: "IPSEC", Metadata: client.ReferenceMetadata{Origin: "user"}}
	api.siteToSiteVPNTunnels[api.siteID][secondTunnel.ID] = secondTunnel

	api.dpiApplications[1001] = client.DPIApplication{ID: 1001, Name: "Slack"}
	api.dpiApplicationCategories[2] = client.DPIApplicationCategory{ID: 2, Name: "Streaming"}
	api.countries["CA"] = client.Country{Code: "CA", Name: "Canada"}

	secondWAN := client.WAN{ID: api.newID(), Name: "Internet 2"}
	api.wans[api.siteID][secondWAN.ID] = secondWAN
}

func TestAccPluralDataSources(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	seedExtraPluralFixtures(api)

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`%s
data "unifi_site" "main" {
  name = "Default"
}

# 1. unifi_sites (many, one, zero)
data "unifi_sites" "all" {}
data "unifi_sites" "one" {
  name_regex = "^Branch"
}
data "unifi_sites" "none" {
  name_regex = "^does-not-exist$"
}

# 2. unifi_devices (many, one, zero)
data "unifi_devices" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_devices" "one" {
  site_id          = data.unifi_site.main.id
  name_regex       = "^core-switch"
  state            = "ONLINE"
  required_feature = "switching"
}
data "unifi_devices" "none" {
  site_id = data.unifi_site.main.id
  state   = "OFFLINE"
}

# 3. unifi_networks (many, one, zero)
data "unifi_networks" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_networks" "one" {
  site_id    = data.unifi_site.main.id
  enabled    = true
  management = "GATEWAY"
}
data "unifi_networks" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

# 4. unifi_wifi_broadcasts (many, one, zero)
data "unifi_wifi_broadcasts" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_wifi_broadcasts" "one" {
  site_id = data.unifi_site.main.id
  type    = "IOT_OPTIMIZED"
  enabled = false
}
data "unifi_wifi_broadcasts" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

# 5. unifi_firewall_zones (many, one, zero)
data "unifi_firewall_zones" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_firewall_zones" "one" {
  site_id    = data.unifi_site.main.id
  name_regex = "^guest-"
}
data "unifi_firewall_zones" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

# 6. unifi_firewall_policies (many, one, zero)
data "unifi_firewall_policies" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_firewall_policies" "one" {
  site_id = data.unifi_site.main.id
  action  = "BLOCK"
  enabled = false
}
data "unifi_firewall_policies" "none" {
  site_id = data.unifi_site.main.id
  action  = "REJECT"
}

# 7. unifi_traffic_matching_lists (many, one, zero)
data "unifi_traffic_matching_lists" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_traffic_matching_lists" "one" {
  site_id = data.unifi_site.main.id
  type    = "PORTS"
}
data "unifi_traffic_matching_lists" "none" {
  site_id = data.unifi_site.main.id
  type    = "IPV6_ADDRESSES"
}

# 8. unifi_dns_policies (many, one, zero)
data "unifi_dns_policies" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_dns_policies" "one" {
  site_id      = data.unifi_site.main.id
  domain_regex = "^app\\."
  type         = "A_RECORD"
  enabled      = false
}
data "unifi_dns_policies" "none" {
  site_id      = data.unifi_site.main.id
  domain_regex = "^missing\\."
}

# 9. unifi_acl_rules (many, one, zero)
data "unifi_acl_rules" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_acl_rules" "one" {
  site_id = data.unifi_site.main.id
  type    = "MAC"
  action  = "ALLOW"
}
data "unifi_acl_rules" "none" {
  site_id = data.unifi_site.main.id
  type    = "IPV4"
  action  = "ALLOW"
}

# 10. unifi_dhcp_reservations (many, one, zero)
data "unifi_dhcp_reservations" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_dhcp_reservations" "one" {
  site_id = data.unifi_site.main.id
  enabled = true
}
data "unifi_dhcp_reservations" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

# 11. unifi_port_forwards (many, one, zero)
data "unifi_port_forwards" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_port_forwards" "one" {
  site_id  = data.unifi_site.main.id
  protocol = "udp"
  enabled  = false
}
data "unifi_port_forwards" "none" {
  site_id  = data.unifi_site.main.id
  protocol = "tcp_udp"
}

# 12. unifi_wan_slas (many, one, zero)
data "unifi_wan_slas" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_wan_slas" "one" {
  site_id             = data.unifi_site.main.id
  monitor_health_type = "ANY"
}
data "unifi_wan_slas" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

# 13-23. Inventory & reference plurals
data "unifi_radius_profiles" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_radius_profiles" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

data "unifi_device_tags" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_device_tags" "one" {
  site_id    = data.unifi_site.main.id
  name_regex = "^edge-"
}

data "unifi_vpn_servers" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_vpn_servers" "one" {
  site_id = data.unifi_site.main.id
  type    = "WIREGUARD"
  enabled = false
}

data "unifi_site_to_site_vpn_tunnels" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_site_to_site_vpn_tunnels" "one" {
  site_id = data.unifi_site.main.id
  type    = "IPSEC"
}

data "unifi_dpi_applications" "all" {}
data "unifi_dpi_applications" "one" {
  name_regex = "^Slack$"
}

data "unifi_dpi_application_categories" "all" {}
data "unifi_dpi_application_categories" "one" {
  name_regex = "^Streaming$"
}

data "unifi_countries" "all" {}
data "unifi_countries" "one" {
  name_regex = "^Canada$"
}

data "unifi_wans" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_wans" "one" {
  site_id    = data.unifi_site.main.id
  name_regex = "2$"
}

data "unifi_switch_stacks" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_switch_stacks" "one" {
  site_id    = data.unifi_site.main.id
  name_regex = "^edge-"
}

data "unifi_mc_lag_domains" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_mc_lag_domains" "none" {
  site_id    = data.unifi_site.main.id
  name_regex = "^missing$"
}

data "unifi_lags" "all" {
  site_id = data.unifi_site.main.id
}
data "unifi_lags" "one" {
  site_id = data.unifi_site.main.id
  type    = "MULTI_CHASSIS"
}
data "unifi_lags" "none" {
  site_id = data.unifi_sites.one.sites[0].id
  type    = "LOCAL"
}
`, providerConfig(api.URL())),
				Check: resource.ComposeAggregateTestCheckFunc(
					// 1. sites
					resource.TestCheckResourceAttr("data.unifi_sites.all", "sites.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_sites.one", "sites.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_sites.one", "sites.0.name", "Branch Office"),
					resource.TestCheckResourceAttr("data.unifi_sites.none", "sites.#", "0"),
					// 2. devices
					resource.TestCheckResourceAttr("data.unifi_devices.all", "devices.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_devices.one", "devices.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_devices.one", "devices.0.name", "core-switch-a"),
					resource.TestCheckResourceAttr("data.unifi_devices.none", "devices.#", "0"),
					// 3. networks
					resource.TestCheckResourceAttr("data.unifi_networks.all", "networks.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_networks.one", "networks.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_networks.one", "networks.0.name", "existing-network"),
					resource.TestCheckResourceAttr("data.unifi_networks.none", "networks.#", "0"),
					// 4. wifi_broadcasts
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcasts.all", "wifi_broadcasts.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcasts.one", "wifi_broadcasts.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcasts.one", "wifi_broadcasts.0.name", "iot-wifi"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcasts.none", "wifi_broadcasts.#", "0"),
					// 5. firewall_zones
					resource.TestCheckResourceAttr("data.unifi_firewall_zones.all", "firewall_zones.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_firewall_zones.one", "firewall_zones.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_firewall_zones.one", "firewall_zones.0.name", "guest-zone"),
					resource.TestCheckResourceAttr("data.unifi_firewall_zones.none", "firewall_zones.#", "0"),
					// 6. firewall_policies
					resource.TestCheckResourceAttr("data.unifi_firewall_policies.all", "firewall_policies.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_firewall_policies.one", "firewall_policies.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_firewall_policies.one", "firewall_policies.0.name", "block-guest"),
					resource.TestCheckResourceAttr("data.unifi_firewall_policies.none", "firewall_policies.#", "0"),
					// 7. traffic_matching_lists
					resource.TestCheckResourceAttr("data.unifi_traffic_matching_lists.all", "traffic_matching_lists.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_traffic_matching_lists.one", "traffic_matching_lists.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_traffic_matching_lists.one", "traffic_matching_lists.0.name", "existing-web-ports"),
					resource.TestCheckResourceAttr("data.unifi_traffic_matching_lists.none", "traffic_matching_lists.#", "0"),
					// 8. dns_policies
					resource.TestCheckResourceAttr("data.unifi_dns_policies.all", "dns_policies.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_dns_policies.one", "dns_policies.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_dns_policies.one", "dns_policies.0.domain", "app.example.internal"),
					resource.TestCheckResourceAttr("data.unifi_dns_policies.none", "dns_policies.#", "0"),
					// 9. acl_rules
					resource.TestCheckResourceAttr("data.unifi_acl_rules.all", "acl_rules.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_acl_rules.one", "acl_rules.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_acl_rules.one", "acl_rules.0.name", "allow-mac-acl"),
					resource.TestCheckResourceAttr("data.unifi_acl_rules.none", "acl_rules.#", "0"),
					// 10. dhcp_reservations (sorted by normalized MAC: 11:22... before aa:bb...)
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.0.mac_address", "11:22:33:44:55:66"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.1.mac_address", "bb:22:33:44:55:77"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.one", "dhcp_reservations.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.one", "dhcp_reservations.0.fixed_ip", "10.200.0.25"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.none", "dhcp_reservations.#", "0"),
					// 11. port_forwards (sorted by id: pf-1 before pf-2)
					resource.TestCheckResourceAttr("data.unifi_port_forwards.all", "port_forwards.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_port_forwards.all", "port_forwards.0.id", "pf-1"),
					resource.TestCheckResourceAttr("data.unifi_port_forwards.all", "port_forwards.1.id", "pf-2"),
					resource.TestCheckResourceAttr("data.unifi_port_forwards.one", "port_forwards.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_port_forwards.one", "port_forwards.0.name", "wireguard-udp"),
					resource.TestCheckResourceAttr("data.unifi_port_forwards.none", "port_forwards.#", "0"),
					// 12. wan_slas (sorted by id: sla-dns before sla-meo)
					resource.TestCheckResourceAttr("data.unifi_wan_slas.all", "wan_slas.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_wan_slas.all", "wan_slas.0.id", "sla-dns"),
					resource.TestCheckResourceAttr("data.unifi_wan_slas.all", "wan_slas.1.id", "sla-meo"),
					resource.TestCheckResourceAttr("data.unifi_wan_slas.one", "wan_slas.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_wan_slas.one", "wan_slas.0.name", "dns-check"),
					resource.TestCheckResourceAttr("data.unifi_wan_slas.none", "wan_slas.#", "0"),
					// 13-23. Inventory & reference plurals
					resource.TestCheckResourceAttr("data.unifi_radius_profiles.all", "radius_profiles.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_radius_profiles.none", "radius_profiles.#", "0"),
					resource.TestCheckResourceAttr("data.unifi_device_tags.all", "device_tags.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_device_tags.one", "device_tags.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_device_tags.one", "device_tags.0.name", "edge-tag"),
					resource.TestCheckResourceAttr("data.unifi_vpn_servers.all", "vpn_servers.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_vpn_servers.one", "vpn_servers.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_vpn_servers.one", "vpn_servers.0.name", "wireguard-vpn"),
					resource.TestCheckResourceAttr("data.unifi_site_to_site_vpn_tunnels.all", "site_to_site_vpn_tunnels.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_site_to_site_vpn_tunnels.one", "site_to_site_vpn_tunnels.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_site_to_site_vpn_tunnels.one", "site_to_site_vpn_tunnels.0.name", "branch-tunnel"),
					resource.TestCheckResourceAttr("data.unifi_dpi_applications.all", "dpi_applications.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_dpi_applications.all", "dpi_applications.0.id", "1001"),
					resource.TestCheckResourceAttr("data.unifi_dpi_applications.one", "dpi_applications.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_dpi_applications.one", "dpi_applications.0.name", "Slack"),
					resource.TestCheckResourceAttr("data.unifi_dpi_application_categories.all", "dpi_application_categories.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_dpi_application_categories.all", "dpi_application_categories.0.id", "2"),
					resource.TestCheckResourceAttr("data.unifi_dpi_application_categories.one", "dpi_application_categories.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_countries.all", "countries.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_countries.all", "countries.0.code", "CA"),
					resource.TestCheckResourceAttr("data.unifi_countries.all", "countries.1.code", "US"),
					resource.TestCheckResourceAttr("data.unifi_countries.one", "countries.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_wans.all", "wans.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_wans.one", "wans.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_wans.one", "wans.0.name", "Internet 2"),
					resource.TestCheckResourceAttr("data.unifi_switch_stacks.all", "switch_stacks.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_switch_stacks.one", "switch_stacks.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_switch_stacks.one", "switch_stacks.0.name", "edge-stack"),
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domains.all", "mc_lag_domains.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domains.none", "mc_lag_domains.#", "0"),
					resource.TestCheckResourceAttr("data.unifi_lags.all", "lags.#", "3"),
					resource.TestCheckResourceAttr("data.unifi_lags.one", "lags.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_lags.one", "lags.0.type", "MULTI_CHASSIS"),
					resource.TestCheckResourceAttr("data.unifi_lags.none", "lags.#", "0"),
				),
			},
		},
	})
}

func TestAccPluralDHCPReservationsMixedClientList(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	api.mu.Lock()
	api.dhcpReservations["default"] = map[string]client.DHCPReservation{
		"plain-nil": {
			ClientID:   "plain-nil",
			MACAddress: "aa:00:00:00:00:01",
			FixedIP:    nil,
			Enabled:    false,
			Name:       stringPtr("plain-client-nil"),
		},
		"plain-empty": {
			ClientID:   "plain-empty",
			MACAddress: "aa:00:00:00:00:02",
			FixedIP:    stringPtr("   "),
			Enabled:    false,
			Name:       stringPtr("plain-client-empty"),
		},
		"enabled-res": {
			ClientID:   "enabled-res",
			MACAddress: "aa:00:00:00:00:03",
			FixedIP:    stringPtr("10.200.0.50"),
			Enabled:    true,
			Name:       stringPtr("enabled-reservation"),
		},
		"disabled-res": {
			ClientID:   "disabled-res",
			MACAddress: "aa:00:00:00:00:04",
			FixedIP:    stringPtr("10.200.0.51"),
			Enabled:    false,
			Name:       stringPtr("disabled-reservation"),
		},
	}
	api.mu.Unlock()

	cfg := fmt.Sprintf(`%s
data "unifi_dhcp_reservations" "all" {
  site_id = %q
}

data "unifi_dhcp_reservations" "enabled_only" {
  site_id = %q
  enabled = true
}

data "unifi_dhcp_reservations" "disabled_only" {
  site_id = %q
  enabled = false
}
`, providerConfig(api.URL()), api.siteID, api.siteID, api.siteID)

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: cfg,
				Check: resource.ComposeAggregateTestCheckFunc(
					// Plain clients (nil or empty fixed_ip) are skipped; both enabled and disabled reservations stay listed.
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.0.mac_address", "aa:00:00:00:00:03"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.0.fixed_ip", "10.200.0.50"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.0.enabled", "true"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.1.mac_address", "aa:00:00:00:00:04"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.1.fixed_ip", "10.200.0.51"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.all", "dhcp_reservations.1.enabled", "false"),
					// enabled = true returns only enabled reservation.
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.enabled_only", "dhcp_reservations.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.enabled_only", "dhcp_reservations.0.mac_address", "aa:00:00:00:00:03"),
					// enabled = false returns only disabled reservation (not plain clients).
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.disabled_only", "dhcp_reservations.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_dhcp_reservations.disabled_only", "dhcp_reservations.0.mac_address", "aa:00:00:00:00:04"),
				),
			},
		},
	})
}

func TestPluralFilterEnumValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	cases := []struct {
		ds      datasource.DataSource
		attr    string
		valid   string
		invalid string
	}{
		{NewACLRulesDataSource(), "type", "IPV4", "ipv4"},
		{NewACLRulesDataSource(), "action", "ALLOW", "allow"},
		{NewDevicesDataSource(), "required_feature", "switching", "SWITCHING"},
		{NewDevicesDataSource(), "state", "ONLINE", "online"},
		{NewDNSPoliciesDataSource(), "type", "A_RECORD", "a_record"},
		{NewFirewallPoliciesDataSource(), "action", "ALLOW", "allow"},
		{NewVPNServersDataSource(), "type", "WIREGUARD", "wireguard"},
		{NewSiteToSiteVPNTunnelsDataSource(), "type", "IPSEC", "ipsec"},
		{NewLagsDataSource(), "type", "MULTI_CHASSIS", "MC_LAG"},
		{NewNetworksDataSource(), "management", "GATEWAY", "gateway"},
		{NewPortForwardsDataSource(), "protocol", "tcp_udp", "TCP"},
		{NewTrafficMatchingListsDataSource(), "type", "PORTS", "ports"},
		{NewWANSLAsDataSource(), "monitor_health_type", "ALL", "all"},
		{NewWifiBroadcastsDataSource(), "type", "STANDARD", "standard"},
	}

	for _, tc := range cases {
		var metaResp datasource.MetadataResponse
		tc.ds.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "unifi"}, &metaResp)

		var schemaResp datasource.SchemaResponse
		tc.ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
		attr, ok := schemaResp.Schema.Attributes[tc.attr].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s.%s is not a schema.StringAttribute", metaResp.TypeName, tc.attr)
		}
		if len(attr.Validators) == 0 {
			t.Fatalf("%s.%s has no validators", metaResp.TypeName, tc.attr)
		}

		for _, v := range attr.Validators {
			var validResp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{
				Path:        path.Root(tc.attr),
				ConfigValue: types.StringValue(tc.valid),
			}, &validResp)
			if validResp.Diagnostics.HasError() {
				t.Errorf("%s.%s rejected valid value %q: %v", metaResp.TypeName, tc.attr, tc.valid, validResp.Diagnostics)
			}

			var invalidResp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{
				Path:        path.Root(tc.attr),
				ConfigValue: types.StringValue(tc.invalid),
			}, &invalidResp)
			if !invalidResp.Diagnostics.HasError() {
				t.Errorf("%s.%s accepted invalid value %q; expected validation error", metaResp.TypeName, tc.attr, tc.invalid)
			}
		}
	}
}

func TestAccPluralDataSourcesInvalidFilter(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	cfg := fmt.Sprintf(`%s
data "unifi_firewall_policies" "bad" {
  site_id = %q
  action  = "allow"
}
`, providerConfig(api.URL()), api.siteID)

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      cfg,
				ExpectError: regexp.MustCompile(`Must be one of: ALLOW, BLOCK, REJECT`),
			},
		},
	})
}
