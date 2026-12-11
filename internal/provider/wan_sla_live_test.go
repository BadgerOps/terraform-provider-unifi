package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

// A WAN SLA that no WAN uses, so failover never depends on it: create, update
// (rename, new thresholds, a second monitor of type DNS), import, destroy.
func TestAccLiveResourceWANSLA(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	resourceName := "unifi_wan_sla.test"
	name := liveAcceptanceName(config, "wan-sla")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyWANSLA(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wan_sla" "test" {
  site_id             = data.unifi_site.target.id
  name                = %q
  monitor_health_type = "ALL"
  monitors = [{
    type              = "ICMP"
    target            = "1.1.1.1"
    interval          = 5
    time_period       = 60
    loss_threshold    = 50
    latency_threshold = 1000
    jitter_threshold  = 200
    threshold_policy  = "jitter-plus-one"
  }]
}
`, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name),
					resource.TestCheckResourceAttr(resourceName, "monitor_health_type", "ALL"),
					resource.TestCheckResourceAttr(resourceName, "monitors.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "monitors.0.loss_threshold", "50"),
					resource.TestCheckResourceAttr(resourceName, "monitors.0.jitter_threshold", "200"),
					resource.TestCheckResourceAttr(resourceName, "monitors.0.threshold_policy", "jitter-plus-one"),
				),
			},
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_wan_sla" "test" {
  site_id             = data.unifi_site.target.id
  name                = "%s-updated"
  monitor_health_type = "ANY"
  monitors = [
    {
      type             = "ICMP"
      target           = "1.0.0.1"
      interval         = 10
      time_period      = 120
      loss_threshold   = 40
      threshold_policy = "any"
    },
    {
      type             = "DNS"
      target           = "1.1.1.1"
      domain           = "example.com"
      interval         = 10
      time_period      = 120
      loss_threshold   = 40
      threshold_policy = "any"
    },
  ]
}
`, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", name+"-updated"),
					resource.TestCheckResourceAttr(resourceName, "monitor_health_type", "ANY"),
					resource.TestCheckResourceAttr(resourceName, "monitors.#", "2"),
					resource.TestCheckResourceAttr(resourceName, "monitors.0.target", "1.0.0.1"),
					resource.TestCheckNoResourceAttr(resourceName, "monitors.0.latency_threshold"),
					resource.TestCheckResourceAttr(resourceName, "monitors.1.type", "DNS"),
					resource.TestCheckResourceAttr(resourceName, "monitors.1.domain", "example.com"),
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

func liveCheckDestroyWANSLA(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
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

		_, err = apiClient.GetWANSLA(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify WAN SLA destroy: %w", err)
		}

		return fmt.Errorf("WAN SLA %s still exists", resourceState.Primary.ID)
	}
}
