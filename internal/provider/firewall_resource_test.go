package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccResourceFirewallZone(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_firewall_zone.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "test" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "zone-network"
  enabled                 = true
  vlan_id                 = 50
}

resource "unifi_firewall_zone" "test" {
  site_id     = data.unifi_site.main.id
  name        = "custom-zone"
  network_ids = [unifi_network.test.id]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "custom-zone"),
					resource.TestCheckResourceAttr(resourceName, "network_ids.#", "1"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "test" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "zone-network"
  enabled                 = true
  vlan_id                 = 50
}

resource "unifi_firewall_zone" "test" {
  site_id     = data.unifi_site.main.id
  name        = "custom-zone-updated"
  network_ids = [unifi_network.test.id]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "custom-zone-updated"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testImportCompositeID(resourceName, api.siteID),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccResourceFirewallPolicy(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_firewall_policy.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "trusted" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "trusted"
  enabled                 = true
  vlan_id                 = 60
}

resource "unifi_network" "iot" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "iot"
  enabled                 = true
  vlan_id                 = 61
}

resource "unifi_firewall_zone" "trusted" {
  site_id     = data.unifi_site.main.id
  name        = "trusted"
  network_ids = [unifi_network.trusted.id]
}

resource "unifi_firewall_zone" "iot" {
  site_id     = data.unifi_site.main.id
  name        = "iot"
  network_ids = [unifi_network.iot.id]
}

resource "unifi_firewall_policy" "test" {
  site_id              = data.unifi_site.main.id
  enabled              = true
  name                 = "trusted-to-iot"
  action               = "ALLOW"
  allow_return_traffic = false
  source_zone_id       = unifi_firewall_zone.trusted.id
  source_filter = {
    type                   = "NETWORK"
    network_ids            = [unifi_network.trusted.id]
    network_match_opposite = false
  }
  destination_zone_id = unifi_firewall_zone.iot.id
  destination_filter = {
    type                      = "IP_ADDRESS"
    ip_addresses              = ["10.61.0.0/24"]
    ip_address_match_opposite = false
    port_filter = {
      type           = "PORTS"
      match_opposite = false
      ports          = ["443", "8443-8444"]
    }
  }
  ip_version = "IPV4"
  protocol_filter = {
    type        = "PRESET"
    preset_name = "TCP_UDP"
  }
  connection_state_filter = ["NEW"]
  logging_enabled         = false
  schedule = {
    mode       = "EVERY_DAY"
    start_time = "08:00"
    stop_time  = "18:00"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "trusted-to-iot"),
					resource.TestCheckResourceAttr(resourceName, "action", "ALLOW"),
					resource.TestCheckResourceAttr(resourceName, "allow_return_traffic", "false"),
					resource.TestCheckResourceAttr(resourceName, "source_filter.type", "NETWORK"),
					resource.TestCheckResourceAttr(resourceName, "destination_filter.type", "IP_ADDRESS"),
					resource.TestCheckResourceAttr(resourceName, "protocol_filter.type", "PRESET"),
					resource.TestCheckResourceAttr(resourceName, "schedule.mode", "EVERY_DAY"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "trusted" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "trusted"
  enabled                 = true
  vlan_id                 = 60
}

resource "unifi_network" "iot" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "iot"
  enabled                 = true
  vlan_id                 = 61
}

resource "unifi_firewall_zone" "trusted" {
  site_id     = data.unifi_site.main.id
  name        = "trusted"
  network_ids = [unifi_network.trusted.id]
}

resource "unifi_firewall_zone" "iot" {
  site_id     = data.unifi_site.main.id
  name        = "iot"
  network_ids = [unifi_network.iot.id]
}

resource "unifi_traffic_matching_list" "web" {
  site_id = data.unifi_site.main.id
  type    = "PORTS"
  name    = "web-ports"
  ports   = ["443", "8443", "10000-10010"]
}

resource "unifi_firewall_policy" "test" {
  site_id         = data.unifi_site.main.id
  enabled         = true
  name            = "trusted-to-iot-updated"
  action          = "BLOCK"
  source_zone_id  = unifi_firewall_zone.trusted.id
  source_filter = {
    type                      = "VPN_SERVER"
    vpn_server_ids            = ["00000000-0000-0000-0000-000000009999"]
    vpn_server_match_opposite = true
    port_filter = {
      type                     = "TRAFFIC_MATCHING_LIST"
      traffic_matching_list_id = unifi_traffic_matching_list.web.id
      match_opposite           = true
    }
  }
  destination_zone_id = unifi_firewall_zone.iot.id
  destination_filter = {
    type    = "DOMAIN"
    domains = ["example.com", "api.example.com"]
    port_filter = {
      type           = "PORTS"
      match_opposite = false
      ports          = ["443"]
    }
  }
  ip_version = "IPV4_AND_IPV6"
  protocol_filter = {
    type        = "PRESET"
    preset_name = "TCP_UDP"
  }
  logging_enabled = true
  schedule = {
    mode           = "CUSTOM"
    repeat_on_days = ["MONDAY", "WEDNESDAY"]
    start_date     = "2026-01-01"
    stop_date      = "2026-12-31"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "trusted-to-iot-updated"),
					resource.TestCheckResourceAttr(resourceName, "action", "BLOCK"),
					resource.TestCheckResourceAttr(resourceName, "logging_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "source_filter.type", "VPN_SERVER"),
					resource.TestCheckResourceAttrPair(resourceName, "source_filter.port_filter.traffic_matching_list_id", "unifi_traffic_matching_list.web", "id"),
					resource.TestCheckResourceAttr(resourceName, "destination_filter.type", "DOMAIN"),
					resource.TestCheckResourceAttr(resourceName, "protocol_filter.type", "PRESET"),
					resource.TestCheckResourceAttr(resourceName, "schedule.mode", "CUSTOM"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       testImportCompositeID(resourceName, api.siteID),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"index"},
			},
		},
	})
}

func TestAccResourceFirewallPolicyUnsetPortFilterMatchOpposite(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_firewall_policy.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "lab" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "lab"
  enabled    = true
  vlan_id    = 80
}

resource "unifi_network" "services" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "services"
  enabled    = true
  vlan_id    = 81
}

resource "unifi_firewall_zone" "lab" {
  site_id     = data.unifi_site.main.id
  name        = "lab"
  network_ids = [unifi_network.lab.id]
}

resource "unifi_firewall_zone" "services" {
  site_id     = data.unifi_site.main.id
  name        = "services"
  network_ids = [unifi_network.services.id]
}

resource "unifi_firewall_policy" "test" {
  name            = "Block lab to services 8080"
  site_id         = data.unifi_site.main.id
  enabled         = true
  action          = "BLOCK"
  ip_version      = "IPV4"
  logging_enabled = false

  source_zone_id      = unifi_firewall_zone.lab.id
  destination_zone_id = unifi_firewall_zone.services.id

  protocol_filter = {
    type        = "PRESET"
    preset_name = "TCP_UDP"
  }

  destination_filter = {
    type = "PORT"
    port_filter = {
      type  = "PORTS"
      ports = ["8080"]
      # match_opposite left unset — issue #49
    }
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "Block lab to services 8080"),
					resource.TestCheckResourceAttr(resourceName, "destination_filter.port_filter.match_opposite", "false"),
					resource.TestCheckResourceAttr(resourceName, "destination_filter.port_filter.ports.#", "1"),
					resource.TestCheckTypeSetElemAttr(resourceName, "destination_filter.port_filter.ports.*", "8080"),
				),
			},
		},
	})
}

func TestAccResourceFirewallPolicyAllowReturnTrafficNetworkDestination(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_firewall_policy.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "trusted" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "trusted-gap"
  enabled    = true
  vlan_id    = 90
}

resource "unifi_network" "services" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "services-gap"
  enabled    = true
  vlan_id    = 91
}

resource "unifi_firewall_zone" "trusted" {
  site_id     = data.unifi_site.main.id
  name        = "trusted-gap"
  network_ids = [unifi_network.trusted.id]
}

resource "unifi_firewall_zone" "services" {
  site_id     = data.unifi_site.main.id
  name        = "services-gap"
  network_ids = [unifi_network.services.id]
}

resource "unifi_firewall_policy" "test" {
  site_id              = data.unifi_site.main.id
  enabled              = true
  name                 = "trusted-to-services-gap"
  action               = "ALLOW"
  allow_return_traffic = true
  source_zone_id       = unifi_firewall_zone.trusted.id
  source_filter = {
    type                   = "NETWORK"
    network_ids            = [unifi_network.trusted.id]
    network_match_opposite = false
  }
  destination_zone_id = unifi_firewall_zone.services.id
  destination_filter = {
    type                   = "NETWORK"
    network_ids            = [unifi_network.services.id]
    network_match_opposite = false
  }
  ip_version = "IPV4"
  protocol_filter = {
    type        = "PRESET"
    preset_name = "TCP_UDP"
  }
  logging_enabled = true
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "action", "ALLOW"),
					resource.TestCheckResourceAttr(resourceName, "allow_return_traffic", "true"),
					resource.TestCheckResourceAttr(resourceName, "source_filter.type", "NETWORK"),
					resource.TestCheckResourceAttr(resourceName, "destination_filter.type", "NETWORK"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "destination_filter.network_ids.*", "unifi_network.services", "id"),
				),
			},
		},
	})
}

func TestAccResourceFirewallPolicyOrdering(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_firewall_policy_ordering.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "trusted" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "trusted"
  enabled    = true
  vlan_id    = 70
}

resource "unifi_network" "iot" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "iot"
  enabled    = true
  vlan_id    = 71
}

resource "unifi_firewall_zone" "trusted" {
  site_id     = data.unifi_site.main.id
  name        = "trusted"
  network_ids = [unifi_network.trusted.id]
}

resource "unifi_firewall_zone" "iot" {
  site_id     = data.unifi_site.main.id
  name        = "iot"
  network_ids = [unifi_network.iot.id]
}

resource "unifi_firewall_policy" "allow_https" {
  site_id              = data.unifi_site.main.id
  enabled              = true
  name                 = "allow-https"
  action               = "ALLOW"
  allow_return_traffic = false
  source_zone_id       = unifi_firewall_zone.trusted.id
  destination_zone_id  = unifi_firewall_zone.iot.id
  ip_version           = "IPV4"
  logging_enabled      = false
}

resource "unifi_firewall_policy" "block_dns" {
  site_id             = data.unifi_site.main.id
  enabled             = true
  name                = "block-dns"
  action              = "BLOCK"
  source_zone_id      = unifi_firewall_zone.trusted.id
  destination_zone_id = unifi_firewall_zone.iot.id
  ip_version          = "IPV4"
  logging_enabled     = true
}

resource "unifi_firewall_policy_ordering" "test" {
  site_id                           = data.unifi_site.main.id
  source_zone_id                    = unifi_firewall_zone.trusted.id
  destination_zone_id               = unifi_firewall_zone.iot.id
  before_system_defined_policy_ids  = [unifi_firewall_policy.block_dns.id, unifi_firewall_policy.allow_https.id]
  after_system_defined_policy_ids   = []
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(resourceName, "before_system_defined_policy_ids.0", "unifi_firewall_policy.block_dns", "id"),
					resource.TestCheckResourceAttrPair(resourceName, "before_system_defined_policy_ids.1", "unifi_firewall_policy.allow_https", "id"),
					resource.TestCheckResourceAttr(resourceName, "after_system_defined_policy_ids.#", "0"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testFirewallPolicyOrderingImportID(resourceName, api.siteID),
				ImportStateVerify: true,
			},
		},
	})
}
