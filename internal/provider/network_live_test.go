package provider

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestAccLiveResourceNetwork(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	resourceName := "unifi_network.test"
	networkName := liveAcceptanceName(config, "network")
	updatedName := networkName + "-updated"
	vlanID := liveAcceptanceVLAN()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyNetwork(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveNetworkResourceConfig(config, networkName, vlanID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "management", "UNMANAGED"),
					resource.TestCheckResourceAttr(resourceName, "name", networkName),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "vlan_id", strconv.FormatInt(vlanID, 10)),
				),
			},
			{
				Config: liveNetworkResourceConfig(config, updatedName, vlanID+1),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", updatedName),
					resource.TestCheckResourceAttr(resourceName, "vlan_id", strconv.FormatInt(vlanID+1, 10)),
				),
			},
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateIdFunc:       liveImportCompositeID(resourceName),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"default"},
			},
		},
	})
}

func TestAccLiveDataSourceNetwork(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	resourceName := "unifi_network.test"
	dataSourceName := "data.unifi_network.lookup"
	networkName := liveAcceptanceName(config, "netds")
	vlanID := liveAcceptanceVLAN()

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyNetwork(config, resourceName),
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

data "unifi_network" "lookup" {
  site_id = data.unifi_site.target.id
  id      = unifi_network.test.id
}
`, networkName, vlanID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(dataSourceName, "id", resourceName, "id"),
					resource.TestCheckResourceAttr(dataSourceName, "name", networkName),
					resource.TestCheckResourceAttr(dataSourceName, "management", "UNMANAGED"),
					resource.TestCheckResourceAttr(dataSourceName, "vlan_id", strconv.FormatInt(vlanID, 10)),
				),
			},
		},
	})
}

func liveCheckDestroyNetwork(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		resourceState, ok := state.RootModule().Resources[resourceName]
		if !ok || resourceState.Primary.ID == "" {
			return nil
		}

		siteState, ok := state.RootModule().Resources["data.unifi_site.target"]
		if !ok || siteState.Primary.ID == "" {
			return fmt.Errorf("site lookup data source missing from state during destroy check")
		}

		apiClient, err := client.New(client.Config{
			BaseURL:       config.APIURL,
			APIKey:        config.APIKey,
			AllowInsecure: config.AllowInsecure,
			UserAgent:     "terraform-provider-unifi/testacc",
		})
		if err != nil {
			return fmt.Errorf("build client for destroy check: %w", err)
		}

		_, err = apiClient.GetNetwork(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify network destroy: %w", err)
		}

		return fmt.Errorf("network %s still exists", resourceState.Primary.ID)
	}
}
