package provider

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestAccLiveResourceTrafficMatchingList(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	resourceName := "unifi_traffic_matching_list.test"
	listName := liveAcceptanceName(config, "ports")
	updatedName := liveAcceptanceName(config, "portsu")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyTrafficMatchingList(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_traffic_matching_list" "test" {
  site_id = data.unifi_site.target.id
  type    = "PORTS"
  name    = %q
  ports   = ["80", "443", "8443-8444"]
}
`, listName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "PORTS"),
					resource.TestCheckResourceAttr(resourceName, "name", listName),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "80"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "443"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "8443-8444"),
				),
			},
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_traffic_matching_list" "test" {
  site_id = data.unifi_site.target.id
  type    = "PORTS"
  name    = %q
  ports   = ["53", "443", "10000-10010"]
}
`, updatedName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "53"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "443"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "10000-10010"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: liveImportCompositeID(resourceName),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccLiveDataSourceTrafficMatchingList(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	resourceName := "unifi_traffic_matching_list.test"
	dataSourceName := "data.unifi_traffic_matching_list.lookup"
	listName := liveAcceptanceName(config, "portsds")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyTrafficMatchingList(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_traffic_matching_list" "test" {
  site_id = data.unifi_site.target.id
  type    = "PORTS"
  name    = %q
  ports   = ["80", "443", "8443-8444"]
}

data "unifi_traffic_matching_list" "lookup" {
  site_id = data.unifi_site.target.id
  id      = unifi_traffic_matching_list.test.id
}
`, listName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "name", listName),
					resource.TestCheckResourceAttr(dataSourceName, "type", "PORTS"),
					resource.TestCheckTypeSetElemAttr(dataSourceName, "ports.*", "80"),
					resource.TestCheckTypeSetElemAttr(dataSourceName, "ports.*", "443"),
					resource.TestCheckTypeSetElemAttr(dataSourceName, "ports.*", "8443-8444"),
				),
			},
		},
	})
}

func TestAccLiveResourceFirewallZone(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	requireZoneFirewallConfigured(t, config)
	resourceName := "unifi_firewall_zone.test"
	networkName := liveAcceptanceName(config, "zone-net")
	zoneName := liveAcceptanceName(config, "zone")
	updatedZoneName := liveAcceptanceName(config, "zoneu")
	vlanID := liveAcceptanceVLAN()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyFirewallZone(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "test" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_firewall_zone" "test" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.test.id]
}
`, networkName, vlanID, zoneName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", zoneName),
					resource.TestCheckResourceAttr(resourceName, "network_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(resourceName, "network_ids.*", "unifi_network.test", "id"),
				),
			},
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "test" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_firewall_zone" "test" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.test.id]
}
`, networkName, vlanID, updatedZoneName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", updatedZoneName),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: liveImportCompositeID(resourceName),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccLiveDataSourceFirewallZone(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	requireZoneFirewallConfigured(t, config)
	resourceName := "unifi_firewall_zone.test"
	dataSourceName := "data.unifi_firewall_zone.lookup"
	networkName := liveAcceptanceName(config, "zone-ds-net")
	zoneName := liveAcceptanceName(config, "zone-ds")
	vlanID := liveAcceptanceVLAN()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyFirewallZone(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "test" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_firewall_zone" "test" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.test.id]
}

data "unifi_firewall_zone" "lookup" {
  site_id = data.unifi_site.target.id
  id      = unifi_firewall_zone.test.id
}
`, networkName, vlanID, zoneName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "name", zoneName),
					resource.TestCheckResourceAttr(dataSourceName, "network_ids.#", "1"),
					resource.TestCheckTypeSetElemAttrPair(dataSourceName, "network_ids.*", "unifi_network.test", "id"),
				),
			},
		},
	})
}

func TestAccLiveResourceFirewallPolicy(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	requireZoneFirewallConfigured(t, config)
	resourceName := "unifi_firewall_policy.test"
	sourceNetworkName := liveAcceptanceName(config, "policy-src-net")
	destinationNetworkName := liveAcceptanceName(config, "policy-dst-net")
	sourceZoneName := liveAcceptanceName(config, "policy-src-zone")
	destinationZoneName := liveAcceptanceName(config, "policy-dst-zone")
	policyName := liveAcceptanceName(config, "policy")
	updatedPolicyName := liveAcceptanceName(config, "policyu")
	vlanID := liveAcceptanceVLAN()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyFirewallPolicy(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "source" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_network" "destination" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_firewall_zone" "source" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.source.id]
}

resource "unifi_firewall_zone" "destination" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.destination.id]
}

resource "unifi_firewall_policy" "test" {
  site_id              = data.unifi_site.target.id
  enabled              = true
  name                 = %q
  action               = "ALLOW"
  allow_return_traffic = false
  source_zone_id       = unifi_firewall_zone.source.id
  source_filter = {
    type                   = "NETWORK"
    network_ids            = [unifi_network.source.id]
    network_match_opposite = false
  }
  destination_zone_id = unifi_firewall_zone.destination.id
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
  logging_enabled = false
}
`, sourceNetworkName, vlanID, destinationNetworkName, vlanID+1, sourceZoneName, destinationZoneName, policyName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", policyName),
					resource.TestCheckResourceAttr(resourceName, "action", "ALLOW"),
					resource.TestCheckResourceAttr(resourceName, "allow_return_traffic", "false"),
					resource.TestCheckResourceAttr(resourceName, "source_filter.type", "NETWORK"),
					resource.TestCheckResourceAttr(resourceName, "destination_filter.type", "IP_ADDRESS"),
					resource.TestCheckResourceAttr(resourceName, "protocol_filter.type", "PRESET"),
					resource.TestCheckResourceAttr(resourceName, "ip_version", "IPV4"),
					resource.TestCheckResourceAttr(resourceName, "logging_enabled", "false"),
				),
			},
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_network" "source" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_network" "destination" {
  site_id    = data.unifi_site.target.id
  management = "UNMANAGED"
  name       = %q
  enabled    = true
  vlan_id    = %d
}

resource "unifi_firewall_zone" "source" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.source.id]
}

resource "unifi_firewall_zone" "destination" {
  site_id     = data.unifi_site.target.id
  name        = %q
  network_ids = [unifi_network.destination.id]
}

resource "unifi_firewall_policy" "test" {
  site_id             = data.unifi_site.target.id
  enabled             = true
  name                = %q
  description         = "updated by live acceptance"
  action              = "BLOCK"
  source_zone_id      = unifi_firewall_zone.source.id
  destination_zone_id = unifi_firewall_zone.destination.id
  ip_version          = "IPV4"
  logging_enabled     = true
}
`, sourceNetworkName, vlanID, destinationNetworkName, vlanID+1, sourceZoneName, destinationZoneName, updatedPolicyName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", updatedPolicyName),
					resource.TestCheckResourceAttr(resourceName, "description", "updated by live acceptance"),
					resource.TestCheckResourceAttr(resourceName, "action", "BLOCK"),
					resource.TestCheckResourceAttr(resourceName, "logging_enabled", "true"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: liveImportCompositeID(resourceName),
				ImportStateVerify: true,
			},
		},
	})
}

func requireZoneFirewallConfigured(t *testing.T, config liveAcceptanceConfig) {
	t.Helper()

	if !parseEnvBool("UNIFI_TEST_ENABLE_ZONE_FIREWALL") {
		t.Skip("set UNIFI_TEST_ENABLE_ZONE_FIREWALL=1 to run zone firewall live acceptance tests")
	}

	apiClient, err := newLiveDestroyCheckClient(config)
	if err != nil {
		t.Fatalf("build client for zone firewall capability check: %v", err)
	}

	_, err = apiClient.ListFirewallZones(context.Background(), resolveLiveSiteID(t, config))
	if err == nil {
		return
	}

	if isZoneFirewallNotConfigured(err) {
		t.Skip("Zone Based Firewall is not configured on the target site")
	}

	t.Fatalf("check zone firewall capability: %v", err)
}

func isZoneFirewallNotConfigured(err error) bool {
	var clientErr *client.Error
	return errors.As(err, &clientErr) && clientErr.Code == "api.firewall.zone-based-firewall-not-configured"
}

func liveCheckDestroyFirewallZone(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok || resourceState.Primary.ID == "" {
			return nil
		}

		siteState, ok := state.RootModule().Resources["data.unifi_site.target"]
		if !ok || siteState.Primary.ID == "" {
			return fmt.Errorf("site lookup data source missing from state during destroy check")
		}

		apiClient, err := newLiveDestroyCheckClient(config)
		if err != nil {
			return err
		}

		_, err = apiClient.GetFirewallZone(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify firewall zone destroy: %w", err)
		}

		return fmt.Errorf("firewall zone %s still exists", resourceState.Primary.ID)
	}
}

func liveCheckDestroyTrafficMatchingList(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok || resourceState.Primary.ID == "" {
			return nil
		}

		siteState, ok := state.RootModule().Resources["data.unifi_site.target"]
		if !ok || siteState.Primary.ID == "" {
			return fmt.Errorf("site lookup data source missing from state during destroy check")
		}

		apiClient, err := newLiveDestroyCheckClient(config)
		if err != nil {
			return err
		}

		_, err = apiClient.GetTrafficMatchingList(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify traffic matching list destroy: %w", err)
		}

		return fmt.Errorf("traffic matching list %s still exists", resourceState.Primary.ID)
	}
}

func liveCheckDestroyFirewallPolicy(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok || resourceState.Primary.ID == "" {
			return nil
		}

		siteState, ok := state.RootModule().Resources["data.unifi_site.target"]
		if !ok || siteState.Primary.ID == "" {
			return fmt.Errorf("site lookup data source missing from state during destroy check")
		}

		apiClient, err := newLiveDestroyCheckClient(config)
		if err != nil {
			return err
		}

		_, err = apiClient.GetFirewallPolicy(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify firewall policy destroy: %w", err)
		}

		return fmt.Errorf("firewall policy %s still exists", resourceState.Primary.ID)
	}
}
