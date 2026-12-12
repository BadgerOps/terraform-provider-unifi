package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccDataSources(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig(api.URL()) + `
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_device" "existing_switch" {
  site_id          = data.unifi_site.main.id
  name             = "core-switch-a"
  required_feature = "switching"
}

data "unifi_network" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-network"
}

data "unifi_wifi_broadcast" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-wifi"
}

data "unifi_firewall_zone" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-zone"
}

data "unifi_firewall_policy" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-policy"
}

data "unifi_traffic_matching_list" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-web-ports"
}

data "unifi_dns_policy" "existing" {
  site_id = data.unifi_site.main.id
  domain  = "existing.example.internal"
  type    = "TXT_RECORD"
}

data "unifi_acl_rule" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-acl"
}

data "unifi_radius_profile" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-radius"
}

data "unifi_device_tag" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-tag"
}

data "unifi_vpn_server" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-vpn-server"
}

data "unifi_site_to_site_vpn_tunnel" "existing" {
  site_id = data.unifi_site.main.id
  name    = "existing-site-to-site"
}

data "unifi_dpi_application" "existing" {
  name = "Zoom"
}

data "unifi_dpi_application_category" "existing" {
  id = 5
}

data "unifi_country" "existing" {
  code = "US"
}

data "unifi_wan" "existing" {
  site_id = data.unifi_site.main.id
  name    = "Internet 1"
}

data "unifi_switch_stack" "existing" {
  site_id = data.unifi_site.main.id
  name    = "core-stack"
}

data "unifi_mc_lag_domain" "existing" {
  site_id = data.unifi_site.main.id
  name    = "leaf-domain"
}

data "unifi_lag" "existing" {
  site_id = data.unifi_site.main.id
  id      = "` + api.existingSwitchStackLagID + `"
}

data "unifi_switch_stack" "units" {
  site_id = data.unifi_site.main.id
  name    = "edge-stack"
}

data "unifi_lag" "units" {
  site_id = data.unifi_site.main.id
  id      = "` + api.unitSwitchStackLagID + `"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_site.main", "id", api.siteID),
					resource.TestCheckResourceAttr("data.unifi_site.main", "internal_reference", "default"),
					resource.TestCheckResourceAttr("data.unifi_device.existing_switch", "id", api.existingSwitchDeviceID),
					resource.TestCheckResourceAttr("data.unifi_device.existing_switch", "name", "core-switch-a"),
					resource.TestCheckResourceAttr("data.unifi_device.existing_switch", "model", "USW-Pro-24"),
					resource.TestCheckResourceAttr("data.unifi_device.existing_switch", "mac_address", "AA:BB:CC:DD:EE:01"),
					resource.TestCheckResourceAttr("data.unifi_device.existing_switch", "ip_address", "10.0.0.10"),
					resource.TestCheckResourceAttr("data.unifi_device.existing_switch", "state", "ONLINE"),
					resource.TestCheckTypeSetElemAttr("data.unifi_device.existing_switch", "features.*", "switching"),
					resource.TestCheckTypeSetElemAttr("data.unifi_device.existing_switch", "interfaces.*", "ports"),
					resource.TestCheckResourceAttr("data.unifi_network.existing", "id", api.existingNetworkID),
					resource.TestCheckResourceAttr("data.unifi_network.existing", "management", "GATEWAY"),
					resource.TestCheckResourceAttr("data.unifi_network.existing", "vlan_id", "200"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "id", api.existingWifiBroadcastID),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "name", "existing-wifi"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "type", "STANDARD"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "network.type", "SPECIFIC"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "network.network_id", api.existingNetworkID),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "security_configuration.type", "OPEN"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "security_configuration.encryption", "ENHANCED_OPEN"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "dns_assistance_configuration.mode", "AUTO"),
					resource.TestCheckResourceAttr("data.unifi_wifi_broadcast.existing", "broadcasting_device_filter.type", "DEVICE_TAGS"),
					resource.TestCheckTypeSetElemAttr("data.unifi_wifi_broadcast.existing", "broadcasting_device_filter.device_tag_ids.*", api.existingDeviceTagID),
					resource.TestCheckResourceAttr("data.unifi_firewall_zone.existing", "id", api.existingZoneID),
					resource.TestCheckResourceAttr("data.unifi_firewall_zone.existing", "name", "existing-zone"),
					resource.TestCheckTypeSetElemAttr("data.unifi_firewall_zone.existing", "network_ids.*", api.existingNetworkID),
					resource.TestCheckResourceAttr("data.unifi_firewall_policy.existing", "id", api.existingFirewallPolicyID),
					resource.TestCheckResourceAttr("data.unifi_firewall_policy.existing", "action", "ALLOW"),
					resource.TestCheckResourceAttr("data.unifi_firewall_policy.existing", "source_filter.type", "NETWORK"),
					resource.TestCheckResourceAttr("data.unifi_firewall_policy.existing", "destination_filter.type", "PORT"),
					resource.TestCheckResourceAttr("data.unifi_firewall_policy.existing", "protocol_filter.type", "NAMED_PROTOCOL"),
					resource.TestCheckResourceAttr("data.unifi_traffic_matching_list.existing", "id", api.existingTrafficMatchingListID),
					resource.TestCheckResourceAttr("data.unifi_traffic_matching_list.existing", "type", "PORTS"),
					resource.TestCheckTypeSetElemAttr("data.unifi_traffic_matching_list.existing", "ports.*", "80"),
					resource.TestCheckTypeSetElemAttr("data.unifi_traffic_matching_list.existing", "ports.*", "443-444"),
					resource.TestCheckResourceAttr("data.unifi_dns_policy.existing", "id", api.existingDNSPolicyID),
					resource.TestCheckResourceAttr("data.unifi_dns_policy.existing", "type", "TXT_RECORD"),
					resource.TestCheckResourceAttr("data.unifi_dns_policy.existing", "text", "existing"),
					resource.TestCheckResourceAttr("data.unifi_acl_rule.existing", "id", api.existingACLRuleID),
					resource.TestCheckResourceAttr("data.unifi_acl_rule.existing", "type", "IPV4"),
					resource.TestCheckTypeSetElemAttr("data.unifi_acl_rule.existing", "protocol_filter.*", "TCP"),
					resource.TestCheckResourceAttr("data.unifi_radius_profile.existing", "id", api.existingRadiusProfileID),
					resource.TestCheckResourceAttr("data.unifi_radius_profile.existing", "name", "existing-radius"),
					resource.TestCheckResourceAttr("data.unifi_device_tag.existing", "id", api.existingDeviceTagID),
					resource.TestCheckResourceAttr("data.unifi_device_tag.existing", "name", "existing-tag"),
					resource.TestCheckResourceAttr("data.unifi_device_tag.existing", "device_ids.#", "1"),
					resource.TestCheckResourceAttr("data.unifi_vpn_server.existing", "id", api.existingVPNServerID),
					resource.TestCheckResourceAttr("data.unifi_vpn_server.existing", "type", "OPENVPN"),
					resource.TestCheckResourceAttr("data.unifi_vpn_server.existing", "enabled", "true"),
					resource.TestCheckResourceAttr("data.unifi_vpn_server.existing", "origin", "user"),
					resource.TestCheckResourceAttr("data.unifi_site_to_site_vpn_tunnel.existing", "id", api.existingSiteToSiteTunnelID),
					resource.TestCheckResourceAttr("data.unifi_site_to_site_vpn_tunnel.existing", "type", "SITE_TO_SITE"),
					resource.TestCheckResourceAttr("data.unifi_site_to_site_vpn_tunnel.existing", "origin", "user"),
					resource.TestCheckResourceAttr("data.unifi_dpi_application.existing", "id", fmt.Sprintf("%d", api.existingDPIApplicationID)),
					resource.TestCheckResourceAttr("data.unifi_dpi_application.existing", "name", "Zoom"),
					resource.TestCheckResourceAttr("data.unifi_dpi_application_category.existing", "id", fmt.Sprintf("%d", api.existingDPICategoryID)),
					resource.TestCheckResourceAttr("data.unifi_dpi_application_category.existing", "name", "Business tools"),
					resource.TestCheckResourceAttr("data.unifi_country.existing", "code", api.existingCountryCode),
					resource.TestCheckResourceAttr("data.unifi_country.existing", "name", "United States"),
					resource.TestCheckResourceAttr("data.unifi_wan.existing", "id", api.existingWANID),
					resource.TestCheckResourceAttr("data.unifi_wan.existing", "name", "Internet 1"),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.existing", "id", api.existingSwitchStackID),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.existing", "name", "core-stack"),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.existing", "member_device_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr("data.unifi_switch_stack.existing", "lag_ids.*", api.existingSwitchStackLagID),
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domain.existing", "id", api.existingMcLagDomainID),
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domain.existing", "name", "leaf-domain"),
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domain.existing", "peer_device_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr("data.unifi_mc_lag_domain.existing", "lag_ids.*", api.existingMcLagID),
					resource.TestCheckResourceAttr("data.unifi_lag.existing", "id", api.existingSwitchStackLagID),
					resource.TestCheckResourceAttr("data.unifi_lag.existing", "type", "SWITCH_STACK"),
					resource.TestCheckResourceAttr("data.unifi_lag.existing", "member_device_ids.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_lag.existing", "switch_stack_id", api.existingSwitchStackID),
					resource.TestCheckNoResourceAttr("data.unifi_switch_stack.existing", "device_id"),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.existing", "unit_mac_addresses.#", "0"),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.units", "id", api.unitSwitchStackID),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.units", "device_id", api.existingSwitchDeviceID),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.units", "unit_mac_addresses.#", "2"),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.units", "member_device_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr("data.unifi_switch_stack.units", "member_device_ids.*", api.existingSwitchDeviceID),
					resource.TestCheckResourceAttr("data.unifi_lag.units", "member_device_ids.#", "2"),
					resource.TestCheckTypeSetElemAttr("data.unifi_lag.units", "member_device_ids.*", api.existingSwitchDeviceID),
				),
			},
		},
	})
}
