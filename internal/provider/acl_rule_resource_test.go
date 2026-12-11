package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccResourceACLRule(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_acl_rule.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "iot" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "iot"
  enabled    = true
  vlan_id    = 80
}

resource "unifi_acl_rule" "test" {
  site_id         = data.unifi_site.main.id
  type            = "IPV4"
  enabled         = true
  name            = "block-iot-dns"
  action          = "BLOCK"
  protocol_filter = ["TCP", "UDP"]

  source_ip_filter = {
    type        = "NETWORKS"
    network_ids = [unifi_network.iot.id]
  }

  destination_ip_filter = {
    type  = "PORTS"
    ports = [53]
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "IPV4"),
					resource.TestCheckResourceAttr(resourceName, "action", "BLOCK"),
					resource.TestCheckResourceAttr(resourceName, "source_ip_filter.type", "NETWORKS"),
					resource.TestCheckResourceAttr(resourceName, "destination_ip_filter.type", "PORTS"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protocol_filter.*", "TCP"),
					resource.TestCheckTypeSetElemAttr(resourceName, "protocol_filter.*", "UDP"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "iot" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "iot"
  enabled    = true
  vlan_id    = 80
}

resource "unifi_acl_rule" "test" {
  site_id           = data.unifi_site.main.id
  type              = "MAC"
  enabled           = true
  name              = "allow-printer"
  action            = "ALLOW"
  network_id_filter = unifi_network.iot.id

  source_mac_filter = {
    type         = "MAC_ADDRESSES"
    mac_addresses = ["AA:BB:CC:DD:EE:FF"]
    prefix_length = 48
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "MAC"),
					resource.TestCheckResourceAttr(resourceName, "action", "ALLOW"),
					resource.TestCheckResourceAttrPair(resourceName, "network_id_filter", "unifi_network.iot", "id"),
					resource.TestCheckResourceAttr(resourceName, "source_mac_filter.type", "MAC_ADDRESSES"),
					resource.TestCheckTypeSetElemAttr(resourceName, "source_mac_filter.mac_addresses.*", "AA:BB:CC:DD:EE:FF"),
					resource.TestCheckResourceAttr(resourceName, "source_mac_filter.prefix_length", "48"),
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

func TestAccResourceACLRuleOrdering(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_acl_rule_ordering.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_acl_rule" "allow_web" {
  site_id = data.unifi_site.main.id
  type    = "IPV4"
  enabled = true
  name    = "allow-web"
  action  = "ALLOW"

  source_ip_filter = {
    type                    = "IP_ADDRESSES_OR_SUBNETS"
    ip_addresses_or_subnets = ["10.10.0.0/16"]
  }

  destination_ip_filter = {
    type                    = "IP_ADDRESSES_OR_SUBNETS"
    ip_addresses_or_subnets = ["192.168.10.0/24"]
  }
}

resource "unifi_acl_rule" "block_dns" {
  site_id = data.unifi_site.main.id
  type    = "IPV4"
  enabled = true
  name    = "block-dns"
  action  = "BLOCK"

  source_ip_filter = {
    type                    = "IP_ADDRESSES_OR_SUBNETS"
    ip_addresses_or_subnets = ["10.20.0.0/16"]
  }

  destination_ip_filter = {
    type  = "PORTS"
    ports = [53]
  }
}

resource "unifi_acl_rule_ordering" "test" {
  site_id              = data.unifi_site.main.id
  ordered_acl_rule_ids = ["` + api.existingACLRuleID + `", unifi_acl_rule.block_dns.id, unifi_acl_rule.allow_web.id]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "ordered_acl_rule_ids.0", api.existingACLRuleID),
					resource.TestCheckResourceAttrPair(resourceName, "ordered_acl_rule_ids.1", "unifi_acl_rule.block_dns", "id"),
					resource.TestCheckResourceAttrPair(resourceName, "ordered_acl_rule_ids.2", "unifi_acl_rule.allow_web", "id"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testACLRuleOrderingImportID(api.siteID),
				ImportStateVerify: true,
			},
		},
	})
}
