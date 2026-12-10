package provider

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestAccLiveResourceWifiBroadcast(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	passphrase := requireWifiPassphrase(t)
	deviceTags := requireDeviceTags(t, config, 2)
	resourceName := "unifi_wifi_broadcast.test"
	broadcastName := liveAcceptanceName(config, "wifi")
	updatedName := liveAcceptanceName(config, "wifiu")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyWifiBroadcast(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wifi_broadcast" "test" {
  site_id                              = data.unifi_site.target.id
  type                                 = "STANDARD"
  name                                 = %q
  enabled                              = true
  client_isolation_enabled             = false
  hide_name                            = false
  uapsd_enabled                        = true
  multicast_to_unicast_conversion_enabled = true
  broadcasting_frequencies_ghz         = [2.4, 5]
  advertise_device_name                = true
  arp_proxy_enabled                    = false
  bss_transition_enabled               = true

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type                 = "WPA2_PERSONAL"
    passphrase           = %q
    fast_roaming_enabled = true
  }

  broadcasting_device_filter = {
    type           = "DEVICE_TAGS"
    device_tag_ids = [%q]
  }
}
`, broadcastName, passphrase, deviceTags[0].ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", broadcastName),
					resource.TestCheckResourceAttr(resourceName, "type", "STANDARD"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "hide_name", "false"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.type", "DEVICE_TAGS"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.device_tag_ids.#", "1"),
				),
			},
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wifi_broadcast" "test" {
  site_id                              = data.unifi_site.target.id
  type                                 = "STANDARD"
  name                                 = %q
  enabled                              = true
  client_isolation_enabled             = false
  hide_name                            = true
  uapsd_enabled                        = true
  multicast_to_unicast_conversion_enabled = true
  broadcasting_frequencies_ghz         = [2.4, 5]
  advertise_device_name                = true
  arp_proxy_enabled                    = false
  band_steering_enabled                = true
  bss_transition_enabled               = true

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type                 = "WPA2_PERSONAL"
    passphrase           = %q
    fast_roaming_enabled = true
  }

  broadcasting_device_filter = {
    type           = "DEVICE_TAGS"
    device_tag_ids = [%q, %q]
  }
}
`, updatedName, passphrase, deviceTags[0].ID, deviceTags[1].ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "hide_name", "true"),
					resource.TestCheckResourceAttr(resourceName, "band_steering_enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "broadcasting_device_filter.device_tag_ids.#", "2"),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       liveImportCompositeID(resourceName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"security_configuration"},
			},
		},
	})
}

func TestAccLiveDataSourceWifiBroadcast(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	passphrase := requireWifiPassphrase(t)
	deviceTags := requireDeviceTags(t, config, 1)
	resourceName := "unifi_wifi_broadcast.test"
	dataSourceName := "data.unifi_wifi_broadcast.lookup"
	broadcastName := liveAcceptanceName(config, "wifids")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyWifiBroadcast(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wifi_broadcast" "test" {
  site_id                              = data.unifi_site.target.id
  type                                 = "STANDARD"
  name                                 = %q
  enabled                              = true
  client_isolation_enabled             = false
  hide_name                            = false
  uapsd_enabled                        = true
  multicast_to_unicast_conversion_enabled = true
  broadcasting_frequencies_ghz         = [2.4, 5]
  advertise_device_name                = true
  arp_proxy_enabled                    = false
  bss_transition_enabled               = true

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type                 = "WPA2_PERSONAL"
    passphrase           = %q
    fast_roaming_enabled = true
  }

  broadcasting_device_filter = {
    type           = "DEVICE_TAGS"
    device_tag_ids = [%q]
  }
}

data "unifi_wifi_broadcast" "lookup" {
  site_id = data.unifi_site.target.id
  id      = unifi_wifi_broadcast.test.id
}
`, broadcastName, passphrase, deviceTags[0].ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "name", broadcastName),
					resource.TestCheckResourceAttr(dataSourceName, "type", "STANDARD"),
					resource.TestCheckResourceAttr(dataSourceName, "network.type", "NATIVE"),
					resource.TestCheckResourceAttr(dataSourceName, "broadcasting_device_filter.type", "DEVICE_TAGS"),
					resource.TestCheckResourceAttr(dataSourceName, "broadcasting_device_filter.device_tag_ids.#", "1"),
				),
			},
		},
	})
}

func TestAccLiveResourceWifiBroadcastEnterprise(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	profile := requireRadiusProfile(t, config)
	requireRadiusServerEnabled(t, config, profile)
	resourceName := "unifi_wifi_broadcast.test"
	broadcastName := liveAcceptanceName(config, "wifi-ent")

	securityConfigurations := []string{
		fmt.Sprintf(`{
    type = "WPA2_ENTERPRISE"
    radius_configuration = {
      profile_id = %q
      nas_id      = { type = "DERIVED", source = "DEVICE_NAME" }
    }
    coa_enabled          = true
    pmf_mode             = "OPTIONAL"
    fast_roaming_enabled = true
  }`, profile.ID),
		fmt.Sprintf(`{
    type = "WPA2_WPA3_ENTERPRISE"
    radius_configuration = {
      profile_id = %q
      nas_id      = { type = "USER_DEFINED", value = "iac-live-acceptance" }
    }
    coa_enabled               = true
    pmf_mode                  = "OPTIONAL"
    fast_roaming_enabled      = true
    wpa3_fast_roaming_enabled = true
  }`, profile.ID),
		fmt.Sprintf(`{
    type = "WPA3_ENTERPRISE"
    radius_configuration = {
      profile_id = %q
      nas_id      = { type = "DERIVED", source = "BSSID" }
    }
    coa_enabled          = true
    security_mode        = "DEFAULT"
    fast_roaming_enabled = true
  }`, profile.ID),
	}

	steps := make([]resource.TestStep, 0, len(securityConfigurations)+1)
	for index, securityConfiguration := range securityConfigurations {
		securityType := []string{"WPA2_ENTERPRISE", "WPA2_WPA3_ENTERPRISE", "WPA3_ENTERPRISE"}[index]
		steps = append(steps, resource.TestStep{
			Config: liveEnterpriseWifiResourceConfig(config, broadcastName, securityConfiguration),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(resourceName, "security_configuration.type", securityType),
				resource.TestCheckResourceAttr(resourceName, "security_configuration.radius_configuration.profile_id", profile.ID),
				resource.TestCheckResourceAttr(resourceName, "security_configuration.coa_enabled", "true"),
			),
		})
	}
	steps = append(steps, resource.TestStep{
		ResourceName:      resourceName,
		ImportState:       true,
		ImportStateIdFunc: liveImportCompositeID(resourceName),
		ImportStateVerify: true,
	})

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyWifiBroadcast(config, resourceName),
		Steps:                    steps,
	})
}

func liveEnterpriseWifiResourceConfig(config liveAcceptanceConfig, name, securityConfiguration string) string {
	return liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.target.id
  type                                    = "STANDARD"
  name                                    = %q
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = true
  # Band steering requires multiple bands; a single-band fixture is rejected by
  # the controller with "band steering setting requires broadcasting on multiple bands".
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = true
  arp_proxy_enabled                       = false
  band_steering_enabled                   = true
  bss_transition_enabled                  = true
  network                                 = { type = "NATIVE" }
  security_configuration                  = %s
}
`, name, securityConfiguration)
}

func TestAccLiveResourceWifiBroadcastPPSK(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	firstPassphrase := requireWifiPassphrase(t)
	secondPassphrase := alternateWifiPassphrase(firstPassphrase)
	resourceName := "unifi_wifi_broadcast.test"
	broadcastName := liveAcceptanceName(config, "wifi-ppsk")
	vlanID := liveAcceptanceVLAN()
	testConfig := liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "psk_a" {
  site_id = data.unifi_site.target.id
  management = "UNMANAGED"
  name = %q
  enabled = true
  vlan_id = %d
}

resource "unifi_network" "psk_b" {
  site_id = data.unifi_site.target.id
  management = "UNMANAGED"
  name = %q
  enabled = true
  vlan_id = %d
}

resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.target.id
  type                                    = "STANDARD"
  name                                    = %q
  enabled                                 = true
  client_isolation_enabled                = true
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = true
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = true
  arp_proxy_enabled                       = false
  band_steering_enabled                   = true
  bss_transition_enabled                  = true
  security_configuration = {
    type                 = "WPA2_PERSONAL"
    fast_roaming_enabled = true
    preshared_keys = [
      { passphrase = %q, network = { type = "SPECIFIC", network_id = unifi_network.psk_a.id } },
      { passphrase = %q, network = { type = "SPECIFIC", network_id = unifi_network.psk_b.id } }
    ]
  }
}
`, liveAcceptanceName(config, "ppsk-a"), vlanID, liveAcceptanceName(config, "ppsk-b"), vlanID+1, broadcastName, firstPassphrase, secondPassphrase)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyWifiBroadcast(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: testConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "security_configuration.type", "WPA2_PERSONAL"),
					resource.TestCheckResourceAttr(resourceName, "security_configuration.preshared_keys.#", "2"),
					resource.TestCheckNoResourceAttr(resourceName, "network.type"),
					resource.TestCheckResourceAttrPair(resourceName, "security_configuration.preshared_keys.0.network.network_id", "unifi_network.psk_a", "id"),
					resource.TestCheckResourceAttrPair(resourceName, "security_configuration.preshared_keys.1.network.network_id", "unifi_network.psk_b", "id"),
				),
			},
			{Config: testConfig, PlanOnly: true},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       liveImportCompositeID(resourceName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"security_configuration.preshared_keys"},
			},
		},
	})
}

func alternateWifiPassphrase(value string) string {
	bytes := []byte(value)
	if bytes[len(bytes)-1] == 'Z' {
		bytes[len(bytes)-1] = 'Y'
	} else {
		bytes[len(bytes)-1] = 'Z'
	}
	return string(bytes)
}

// TestAccLiveResourceWifiBroadcastIoTPersonal verifies IOT_OPTIMIZED +
// WPA2_PERSONAL without pmf_mode or fast_roaming_enabled. Live controllers
// reject mixed/WPA3 modes on IoT (and forbid PMF); requireIoTRejectsMixedSecurity
// records that probe before the Terraform create.
func TestAccLiveResourceWifiBroadcastIoTPersonal(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	passphrase := requireWifiPassphrase(t)
	requireIoTRejectsMixedSecurity(t, config, passphrase)
	resourceName := "unifi_wifi_broadcast.test"
	broadcastName := liveAcceptanceName(config, "wifi-iot")

	testConfig := liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wifi_broadcast" "test" {
  site_id                                 = data.unifi_site.target.id
  type                                    = "IOT_OPTIMIZED"
  name                                    = %q
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = true
  multicast_to_unicast_conversion_enabled = true
  # STANDARD-only attributes (frequencies, advertise_device_name, arp_proxy,
  # band_steering, bss_transition, dns_assistance) must be omitted for IoT.
  network = { type = "NATIVE" }
  security_configuration = {
    type       = "WPA2_PERSONAL"
    passphrase = %q
  }
}
`, broadcastName, passphrase)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyWifiBroadcast(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: testConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "IOT_OPTIMIZED"),
					resource.TestCheckResourceAttr(resourceName, "security_configuration.type", "WPA2_PERSONAL"),
					resource.TestCheckNoResourceAttr(resourceName, "security_configuration.pmf_mode"),
					resource.TestCheckNoResourceAttr(resourceName, "security_configuration.fast_roaming_enabled"),
				),
			},
			{Config: testConfig, PlanOnly: true},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       liveImportCompositeID(resourceName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"security_configuration"},
			},
		},
	})
}

// requireIoTRejectsMixedSecurity probes an IOT_OPTIMIZED + WPA2_WPA3_PERSONAL
// create without pmf_mode. Controllers that enforce IoT's open/WPA2-only rule
// reject it; that matches the provider's plan-time reject. If a controller
// accepts the probe, fail so we revisit the restriction.
func requireIoTRejectsMixedSecurity(t *testing.T, config liveAcceptanceConfig, passphrase string) {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	siteID := resolveLiveSiteID(t, config)
	name := liveAcceptanceName(config, "iot-mixed-probe")
	wpa3FastRoaming := true
	created, err := apiClient.CreateWifiBroadcast(context.Background(), siteID, client.WifiBroadcast{
		Type:                                "IOT_OPTIMIZED",
		Name:                                name,
		Enabled:                             true,
		ClientIsolationEnabled:              false,
		HideName:                            false,
		UAPSDEnabled:                        true,
		MulticastToUnicastConversionEnabled: true,
		Network:                             &client.WifiNetworkReference{Type: "NATIVE"},
		SecurityConfiguration: &client.WifiSecurityConfiguration{
			Type:                   "WPA2_WPA3_PERSONAL",
			Passphrase:             &passphrase,
			WPA3FastRoamingEnabled: &wpa3FastRoaming,
			SAEConfiguration: &client.SAEConfiguration{
				AnticloggingThresholdSeconds: 5,
				SyncTimeSeconds:              5,
			},
		},
	})
	if err == nil {
		if delErr := apiClient.DeleteWifiBroadcast(context.Background(), siteID, created.ID); delErr != nil && !client.IsNotFound(delErr) {
			t.Fatalf("cleanup unexpected IoT mixed probe broadcast %s: %v", created.ID, delErr)
		}
		t.Fatalf("controller accepted IOT_OPTIMIZED + WPA2_WPA3_PERSONAL without pmf_mode; revisit IoT security-type restriction")
	}

	message := err.Error()
	if !strings.Contains(message, "IoT optimized WiFi") && !strings.Contains(message, "pmfMode") {
		t.Fatalf("probe IoT mixed create: unexpected error: %v", err)
	}
}

// requireRadiusServerEnabled probes an enterprise WiFi create. Profiles can exist
// while the site-level RADIUS server is still disabled; the controller then
// rejects enterprise broadcasts with api.wifi-broadcast.validation.radius-server-not-enabled.
func requireRadiusServerEnabled(t *testing.T, config liveAcceptanceConfig, profile client.RadiusProfile) {
	t.Helper()

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatal(err)
	}

	siteID := resolveLiveSiteID(t, config)
	name := liveAcceptanceName(config, "radius-probe")
	trueValue := true
	optional := "OPTIONAL"
	nasSource := "DEVICE_NAME"
	created, err := apiClient.CreateWifiBroadcast(context.Background(), siteID, client.WifiBroadcast{
		Type:                                "STANDARD",
		Name:                                name,
		Enabled:                             true,
		ClientIsolationEnabled:              false,
		HideName:                            false,
		UAPSDEnabled:                        true,
		MulticastToUnicastConversionEnabled: true,
		BroadcastingFrequenciesGHz:          []float64{2.4, 5},
		AdvertiseDeviceName:                 &trueValue,
		ARPProxyEnabled:                     boolPtr(false),
		BandSteeringEnabled:                 &trueValue,
		BSSTransitionEnabled:                &trueValue,
		Network:                             &client.WifiNetworkReference{Type: "NATIVE"},
		SecurityConfiguration: &client.WifiSecurityConfiguration{
			Type: "WPA2_ENTERPRISE",
			RadiusConfiguration: &client.WifiRadiusConfiguration{
				ProfileID: profile.ID,
				NASID: client.WifiNASIDConfiguration{
					Type:   "DERIVED",
					Source: &nasSource,
				},
			},
			CoAEnabled:         &trueValue,
			PMFMode:            &optional,
			FastRoamingEnabled: &trueValue,
		},
	})
	if err != nil {
		var clientErr *client.Error
		if errors.As(err, &clientErr) && clientErr.Code == "api.wifi-broadcast.validation.radius-server-not-enabled" {
			t.Skip("RADIUS server is not enabled on the target site")
		}
		t.Fatalf("probe enterprise WiFi create: %v", err)
	}

	if err := apiClient.DeleteWifiBroadcast(context.Background(), siteID, created.ID); err != nil && !client.IsNotFound(err) {
		t.Fatalf("cleanup RADIUS probe broadcast %s: %v", created.ID, err)
	}
}
