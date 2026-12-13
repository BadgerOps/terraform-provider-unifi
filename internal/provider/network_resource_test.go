package provider

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccResourceNetwork(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_network.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "test" {
  site_id                 = data.unifi_site.main.id
  management              = "GATEWAY"
  name                    = "trusted"
  enabled                 = true
  vlan_id                 = 20
  isolation_enabled       = false
  cellular_backup_enabled = false
  internet_access_enabled = true
  mdns_forwarding_enabled = true

  ipv4_configuration = {
    auto_scale_enabled = false
    host_ip_address    = "10.20.0.1"
    prefix_length      = 24

    dhcp_configuration = {
      mode                            = "SERVER"
      start_ip_address                = "10.20.0.100"
      end_ip_address                  = "10.20.0.200"
      lease_time_seconds              = 86400
      ping_conflict_detection_enabled = false
    }
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "trusted"),
					resource.TestCheckResourceAttr(resourceName, "management", "GATEWAY"),
					resource.TestCheckResourceAttr(resourceName, "vlan_id", "20"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "test" {
  site_id                 = data.unifi_site.main.id
  management              = "GATEWAY"
  name                    = "trusted-updated"
  enabled                 = true
  vlan_id                 = 21
  isolation_enabled       = false
  cellular_backup_enabled = false
  internet_access_enabled = true
  mdns_forwarding_enabled = false

  ipv4_configuration = {
    auto_scale_enabled = false
    host_ip_address    = "10.21.0.1"
    prefix_length      = 24

    dhcp_configuration = {
      mode                            = "SERVER"
      start_ip_address                = "10.21.0.100"
      end_ip_address                  = "10.21.0.200"
      lease_time_seconds              = 3600
      ping_conflict_detection_enabled = true
    }
  }
}
`,
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(resourceName, tfjsonpath.New("id"), knownvalue.NotNull()),
					plancheck.ExpectKnownValue(resourceName, tfjsonpath.New("default"), knownvalue.Bool(false)),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "trusted-updated"),
					resource.TestCheckResourceAttr(resourceName, "vlan_id", "21"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       testImportCompositeID(resourceName, api.siteID),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"default"},
			},
		},
	})
}

func TestAccResourceNetworkImportAndUpdatePreservesUnmodelledFields(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	networkID := "22222222-2222-4222-8222-222222222299"
	api.mu.Lock()
	api.rawNetworks[api.siteID] = map[string]json.RawMessage{
		networkID: json.RawMessage(`{
			"id": "` + networkID + `",
			"default": false,
			"metadata": {"origin": "USER_DEFINED"},
			"management": "GATEWAY",
			"name": "dual-stack",
			"enabled": true,
			"vlanId": 40,
			"isolationEnabled": false,
			"cellularBackupEnabled": false,
			"internetAccessEnabled": true,
			"mdnsForwardingEnabled": true,
			"ipv6Configuration": {"interfaceType": "PREFIX_DELEGATION", "prefixId": "0"},
			"ipv4Configuration": {
				"autoScaleEnabled": false,
				"hostIpAddress": "10.40.0.1",
				"prefixLength": 24,
				"natOutboundIpAddressConfiguration": [{"type": "AUTO", "wanInterfaceId": "wan-1"}],
				"dhcpConfiguration": {
					"mode": "SERVER",
					"ipAddressRange": {"start": "10.40.0.100", "stop": "10.40.0.200"},
					"dnsServerIpAddressesOverride": ["1.1.1.1"],
					"leaseTimeSeconds": 86400,
					"pingConflictDetectionEnabled": false,
					"ntpServerIpAddresses": ["10.40.0.5"],
					"pxeConfiguration": {"serverIpAddress": "10.40.0.10", "filename": "boot.efi"},
					"option43Value": "01040a280001",
					"tftpServerAddress": "10.40.0.11",
					"timeOffsetSeconds": -18000,
					"wpadUrl": "http://wpad.local/wpad.dat",
					"winsServerIpAddresses": ["10.40.0.12"]
				}
			}
		}`),
	}
	api.mu.Unlock()

	resourceName := "unifi_network.brownfield"
	baseConfig := func(name, dns string) string {
		return siteLookupConfig(api.URL()) + fmt.Sprintf(`
resource "unifi_network" "brownfield" {
  site_id                 = data.unifi_site.main.id
  management              = "GATEWAY"
  name                    = %q
  enabled                 = true
  vlan_id                 = 40
  isolation_enabled       = false
  cellular_backup_enabled = false
  internet_access_enabled = true
  mdns_forwarding_enabled = true

  ipv4_configuration = {
    auto_scale_enabled = false
    host_ip_address    = "10.40.0.1"
    prefix_length      = 24

    dhcp_configuration = {
      mode                            = "SERVER"
      start_ip_address                = "10.40.0.100"
      end_ip_address                  = "10.40.0.200"
      dns_server_ip_addresses         = [%q]
      lease_time_seconds              = 86400
      ping_conflict_detection_enabled = false
    }
  }
}
`, name, dns)
	}

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             baseConfig("dual-stack", "1.1.1.1"),
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStateId:      fmt.Sprintf("%s/%s", api.siteID, networkID),
				ImportStatePersist: true,
			},
			{
				Config: baseConfig("dual-stack-renamed", "9.9.9.9"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "dual-stack-renamed"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ipv4_configuration.dhcp_configuration.dns_server_ip_addresses.*", "9.9.9.9"),
					func(*terraform.State) error {
						api.mu.Lock()
						raw := api.rawNetworks[api.siteID][networkID]
						api.mu.Unlock()

						var stored map[string]json.RawMessage
						if err := json.Unmarshal(raw, &stored); err != nil {
							return fmt.Errorf("unmarshal stored network: %w", err)
						}
						if _, ok := stored["ipv6Configuration"]; !ok {
							return fmt.Errorf("ipv6Configuration was lost after Terraform update: %s", string(raw))
						}
						var ipv4 map[string]json.RawMessage
						if err := json.Unmarshal(stored["ipv4Configuration"], &ipv4); err != nil {
							return fmt.Errorf("unmarshal stored ipv4Configuration: %w", err)
						}
						if _, ok := ipv4["natOutboundIpAddressConfiguration"]; !ok {
							return fmt.Errorf("natOutboundIpAddressConfiguration was lost after Terraform update: %s", string(raw))
						}
						var dhcp map[string]json.RawMessage
						if err := json.Unmarshal(ipv4["dhcpConfiguration"], &dhcp); err != nil {
							return fmt.Errorf("unmarshal stored dhcpConfiguration: %w", err)
						}
						for _, key := range []string{
							"ntpServerIpAddresses",
							"pxeConfiguration",
							"option43Value",
							"tftpServerAddress",
							"timeOffsetSeconds",
							"wpadUrl",
							"winsServerIpAddresses",
						} {
							if _, ok := dhcp[key]; !ok {
								return fmt.Errorf("DHCP key %q was lost after Terraform update: %s", key, string(raw))
							}
						}
						return nil
					},
				),
			},
		},
	})
}
