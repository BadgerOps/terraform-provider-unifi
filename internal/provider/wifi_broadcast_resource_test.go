package provider

import (
	"encoding/json"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccResourceWifiBroadcast(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_wifi_broadcast.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "test" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "wifi-network"
  enabled                 = true
  vlan_id                 = 70
}

data "unifi_device_tag" "existing" {
  site_id = data.unifi_site.main.id
  id      = "` + api.existingDeviceTagID + `"
}

resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.main.id
  type                                    = "STANDARD"
  name                                    = "trusted"
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = false
  arp_proxy_enabled                       = false
  band_steering_enabled                   = true
  bss_transition_enabled                  = true

  network = {
    type       = "SPECIFIC"
    network_id = unifi_network.test.id
  }

  security_configuration = {
    type       = "OPEN"
    encryption = "ENHANCED_OPEN"
  }

  dns_assistance_configuration = {
    mode    = "MANUAL"
    servers = ["1.1.1.1", "1.0.0.1"]
  }

  broadcasting_device_filter = {
    type           = "DEVICE_TAGS"
    device_tag_ids = [data.unifi_device_tag.existing.id]
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "trusted"),
					resource.TestCheckResourceAttr(resourceName, "type", "STANDARD"),
					resource.TestCheckResourceAttr(resourceName, "security_configuration.type", "OPEN"),
					resource.TestCheckResourceAttr(resourceName, "security_configuration.encryption", "ENHANCED_OPEN"),
					resource.TestCheckResourceAttr(resourceName, "dns_assistance_configuration.mode", "MANUAL"),
					resource.TestCheckResourceAttr(resourceName, "dns_assistance_configuration.servers.#", "2"),
					resource.TestCheckNoResourceAttr(resourceName, "channel_2g_locked_to_6"),
					resource.TestCheckNoResourceAttr(resourceName, "dtim_period_2g_locked_to_3"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.type", "DEVICE_TAGS"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.device_tag_ids.#", "1"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_network" "test" {
  site_id                 = data.unifi_site.main.id
  management              = "UNMANAGED"
  name                    = "wifi-network"
  enabled                 = true
  vlan_id                 = 70
}

data "unifi_device_tag" "existing" {
  site_id = data.unifi_site.main.id
  id      = "` + api.existingDeviceTagID + `"
}

resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.main.id
  type                                    = "STANDARD"
  name                                    = "trusted-updated"
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = true
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz            = [5]
  advertise_device_name                   = true
  arp_proxy_enabled                       = false
  band_steering_enabled                   = false
  bss_transition_enabled                  = true
  channel_2g_locked_to_6                  = true
  dtim_period_2g_locked_to_3              = false

  network = {
    type       = "SPECIFIC"
    network_id = unifi_network.test.id
  }

  security_configuration = {
    type       = "OPEN"
    encryption = "ENHANCED_OPEN_WITH_TRANSITION"
  }

  dns_assistance_configuration = {
    mode = "AUTO"
  }

  broadcasting_device_filter = {
    type           = "DEVICE_TAGS"
    device_tag_ids = [data.unifi_device_tag.existing.id]
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "trusted-updated"),
					resource.TestCheckResourceAttr(resourceName, "hide_name", "true"),
					resource.TestCheckResourceAttr(resourceName, "security_configuration.encryption", "ENHANCED_OPEN_WITH_TRANSITION"),
					resource.TestCheckResourceAttr(resourceName, "dns_assistance_configuration.mode", "AUTO"),
					resource.TestCheckResourceAttr(resourceName, "channel_2g_locked_to_6", "true"),
					resource.TestCheckResourceAttr(resourceName, "dtim_period_2g_locked_to_3", "false"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.type", "DEVICE_TAGS"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.device_tag_ids.#", "1"),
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

func TestAccResourceWifiBroadcastEnterpriseAndPPSK(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: siteLookupConfig(api.URL()) + `
data "unifi_radius_profile" "existing" {
  site_id = data.unifi_site.main.id
  id      = "` + api.existingRadiusProfileID + `"
}

resource "unifi_network" "psk_a" {
  site_id = data.unifi_site.main.id
  management = "UNMANAGED"
  name = "psk-a"
  enabled = true
  vlan_id = 81
}

resource "unifi_network" "psk_b" {
  site_id = data.unifi_site.main.id
  management = "UNMANAGED"
  name = "psk-b"
  enabled = true
  vlan_id = 82
}

resource "unifi_wifi_broadcast" "enterprise" {
  site_id = data.unifi_site.main.id
  type = "STANDARD"
  name = "enterprise"
  enabled = true
  client_isolation_enabled = false
  hide_name = false
  uapsd_enabled = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz = [5]
  advertise_device_name = false
  arp_proxy_enabled = false
  band_steering_enabled = true
  bss_transition_enabled = true
  network = { type = "NATIVE" }
  security_configuration = {
    type = "WPA2_WPA3_ENTERPRISE"
    radius_configuration = {
      profile_id = data.unifi_radius_profile.existing.id
      nas_id = { type = "DERIVED", source = "DEVICE_NAME" }
      mac_authentication_configuration = { mac_address_format = "LOWERCASE_COLON_SEPARATED" }
    }
    coa_enabled = true
    pmf_mode = "OPTIONAL"
    fast_roaming_enabled = true
    wpa3_fast_roaming_enabled = true
  }
}

resource "unifi_wifi_broadcast" "ppsk" {
  site_id = data.unifi_site.main.id
  type = "STANDARD"
  name = "ppsk"
  enabled = true
  client_isolation_enabled = false
  hide_name = false
  uapsd_enabled = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz = [2.4, 5]
  advertise_device_name = false
  arp_proxy_enabled = false
  band_steering_enabled = true
  bss_transition_enabled = true
  security_configuration = {
    type = "WPA2_PERSONAL"
    fast_roaming_enabled = true
    preshared_keys = [
      { passphrase = "network-a-secret", network = { type = "SPECIFIC", network_id = unifi_network.psk_a.id } },
      { passphrase = "network-b-secret", network = { type = "SPECIFIC", network_id = unifi_network.psk_b.id } }
    ]
  }
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("unifi_wifi_broadcast.enterprise", "security_configuration.type", "WPA2_WPA3_ENTERPRISE"),
				resource.TestCheckResourceAttr("unifi_wifi_broadcast.enterprise", "security_configuration.radius_configuration.profile_id", api.existingRadiusProfileID),
				resource.TestCheckResourceAttr("unifi_wifi_broadcast.enterprise", "security_configuration.radius_configuration.nas_id.source", "DEVICE_NAME"),
				resource.TestCheckResourceAttr("unifi_wifi_broadcast.enterprise", "security_configuration.coa_enabled", "true"),
				resource.TestCheckResourceAttr("unifi_wifi_broadcast.ppsk", "security_configuration.preshared_keys.#", "2"),
				resource.TestCheckResourceAttr("unifi_wifi_broadcast.ppsk", "security_configuration.preshared_keys.0.passphrase", "network-a-secret"),
			),
		}},
	})
}

func TestAccResourceWifiBroadcastRejectsInvalidConfigAtPlan(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	api.mu.Lock()
	broadcastsBefore := len(api.wifiBroadcasts[api.siteID])
	api.mu.Unlock()

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				PlanOnly: true,
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.main.id
  type                                    = "STANDARD"
  name                                    = "plan-time-check"
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = false
  arp_proxy_enabled                       = false
  bss_transition_enabled                  = true

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type = "WPA2_ENTERPRISE"
  }
}
`,
				ExpectError: regexp.MustCompile(`radius_configuration\s+and\s+security_configuration.coa_enabled\s+are\s+required\s+for\s+WPA2_ENTERPRISE`),
			},
		},
	})

	api.mu.Lock()
	defer api.mu.Unlock()
	if got := len(api.wifiBroadcasts[api.siteID]); got != broadcastsBefore {
		t.Fatalf("mock API holds %d wifi broadcasts, want %d: an invalid config must not reach the API", got, broadcastsBefore)
	}
}

func TestAccResourceWifiBroadcastDeprecatedFieldStillApplies(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.main.id
  type                                    = "STANDARD"
  name                                    = "deprecated-open-pmf"
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = false
  arp_proxy_enabled                       = false
  bss_transition_enabled                  = true

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type     = "OPEN"
    pmf_mode = "OPTIONAL"
  }
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("unifi_wifi_broadcast.test", "security_configuration.pmf_mode", "OPTIONAL"),
				),
			},
		},
	})
}

func TestAccResourceWifiBroadcastImportAndUpdatePreservesUnmodelledFields(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	broadcastID := "33333333-3333-4333-8333-333333333399"
	api.mu.Lock()
	api.rawWifiBroadcasts[api.siteID] = map[string]json.RawMessage{
		broadcastID: json.RawMessage(`{
			"id": "` + broadcastID + `",
			"metadata": {"origin": "USER_DEFINED"},
			"type": "STANDARD",
			"name": "brownfield-wifi",
			"enabled": true,
			"network": {"type": "NATIVE"},
			"securityConfiguration": {"type": "OPEN", "encryption": "ENHANCED_OPEN"},
			"clientIsolationEnabled": false,
			"hideName": false,
			"uapsdEnabled": true,
			"multicastToUnicastConversionEnabled": false,
			"broadcastingFrequenciesGHz": [2.4, 5],
			"advertiseDeviceName": false,
			"arpProxyEnabled": false,
			"bandSteeringEnabled": false,
			"bssTransitionEnabled": true,
			"mdnsProxyConfiguration": {"mode": "CUSTOM"},
			"multicastFilteringPolicy": {"action": "ALLOW"},
			"basicDataRateKbpsByFrequencyGHz": {"2.4": 12000},
			"clientFilteringPolicy": {"action": "BLOCK"},
			"blackoutScheduleConfiguration": {"days": []},
			"hotspotConfiguration": {"type": "CAPTIVE_PORTAL"},
			"mloEnabled": true,
			"dtimPeriodByFrequencyGHzOverride": {"2.4": 1, "5": 3},
			"handoffSuggestionsConfiguration": {"enabled": true}
		}`),
	}
	api.mu.Unlock()

	resourceName := "unifi_wifi_broadcast.brownfield"
	baseConfig := func(bandSteering bool) string {
		return siteLookupConfig(api.URL()) + fmt.Sprintf(`
resource "unifi_wifi_broadcast" "brownfield" {
  site_id                                 = data.unifi_site.main.id
  type                                    = "STANDARD"
  name                                    = "brownfield-wifi"
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = false
  arp_proxy_enabled                       = false
  band_steering_enabled                   = %t
  bss_transition_enabled                  = true

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type       = "OPEN"
    encryption = "ENHANCED_OPEN"
  }
}
`, bandSteering)
	}

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             baseConfig(false),
				ResourceName:       resourceName,
				ImportState:        true,
				ImportStateId:      fmt.Sprintf("%s/%s", api.siteID, broadcastID),
				ImportStatePersist: true,
			},
			{
				Config: baseConfig(true),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
				}},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "band_steering_enabled", "true"),
					func(*terraform.State) error {
						api.mu.Lock()
						raw := api.rawWifiBroadcasts[api.siteID][broadcastID]
						api.mu.Unlock()

						var stored map[string]json.RawMessage
						if err := json.Unmarshal(raw, &stored); err != nil {
							return fmt.Errorf("unmarshal stored wifi broadcast: %w", err)
						}
						for _, key := range []string{
							"mdnsProxyConfiguration",
							"multicastFilteringPolicy",
							"basicDataRateKbpsByFrequencyGHz",
							"clientFilteringPolicy",
							"blackoutScheduleConfiguration",
							"hotspotConfiguration",
							"mloEnabled",
							"dtimPeriodByFrequencyGHzOverride",
							"handoffSuggestionsConfiguration",
						} {
							if _, ok := stored[key]; !ok {
								return fmt.Errorf("WiFi key %q was lost after Terraform update: %s", key, string(raw))
							}
						}
						return nil
					},
				),
			},
		},
	})
}
