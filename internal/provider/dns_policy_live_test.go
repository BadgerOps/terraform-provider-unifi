package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestAccLiveResourceDNSPolicy(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	resourceName := "unifi_dns_policy.test"
	recordName := liveAcceptanceName(config, "dns")
	updatedText := "live-acceptance-updated"

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             liveCheckDestroyDNSPolicy(config, resourceName),
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_dns_policy" "test" {
  site_id  = data.unifi_site.target.id
  type     = "TXT_RECORD"
  enabled  = true
  domain   = "%s.example.test"
  text     = "live-acceptance"
}
`, recordName),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "TXT_RECORD"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "domain", recordName+".example.test"),
					resource.TestCheckResourceAttr(resourceName, "text", "live-acceptance"),
				),
			},
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
resource "unifi_dns_policy" "test" {
  site_id  = data.unifi_site.target.id
  type     = "TXT_RECORD"
  enabled  = true
  domain   = "%s.example.test"
  text     = %q
}
`, recordName, updatedText),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "text", updatedText),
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

func liveCheckDestroyDNSPolicy(config liveAcceptanceConfig, resourceName string) resource.TestCheckFunc {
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

		_, err = apiClient.GetDNSPolicy(context.Background(), siteState.Primary.ID, resourceState.Primary.ID)
		if client.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("verify dns policy destroy: %w", err)
		}

		return fmt.Errorf("dns policy %s still exists", resourceState.Primary.ID)
	}
}
