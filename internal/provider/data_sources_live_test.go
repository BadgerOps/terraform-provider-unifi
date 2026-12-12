package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccLiveSiteDataSource(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)

	checks := []resource.TestCheckFunc{
		resource.TestCheckResourceAttrSet("data.unifi_site.target", "id"),
		resource.TestCheckResourceAttrSet("data.unifi_site.target", "name"),
		resource.TestCheckResourceAttrSet("data.unifi_site.target", "internal_reference"),
	}
	if config.SiteID != "" {
		checks = append(checks, resource.TestCheckResourceAttr("data.unifi_site.target", "id", config.SiteID))
	}
	if config.SiteName != "" {
		checks = append(checks, resource.TestCheckResourceAttr("data.unifi_site.target", "name", config.SiteName))
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config),
				Check:  resource.ComposeAggregateTestCheckFunc(checks...),
			},
		},
	})
}

func TestAccLiveDataSourceRadiusProfile(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	profile := requireRadiusProfile(t, config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_radius_profile" "lookup" {
  site_id = data.unifi_site.target.id
  id      = %q
}
`, profile.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_radius_profile.lookup", "id", profile.ID),
					resource.TestCheckResourceAttr("data.unifi_radius_profile.lookup", "name", profile.Name),
				),
			},
		},
	})
}

func TestAccLiveDataSourceDeviceTag(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	tag := requireDeviceTag(t, config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_device_tag" "lookup" {
  site_id = data.unifi_site.target.id
  id      = %q
}
`, tag.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_device_tag.lookup", "id", tag.ID),
					resource.TestCheckResourceAttr("data.unifi_device_tag.lookup", "name", tag.Name),
				),
			},
		},
	})
}

func TestAccLiveDataSourceSwitchDevice(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	device := requireDeviceWithFeature(t, config, "switching")

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_device" "lookup" {
  site_id          = data.unifi_site.target.id
  id               = %q
  required_feature = "switching"
}
`, device.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_device.lookup", "id", device.ID),
					resource.TestCheckResourceAttr("data.unifi_device.lookup", "name", device.Name),
					resource.TestCheckResourceAttr("data.unifi_device.lookup", "model", device.Model),
					resource.TestCheckResourceAttr("data.unifi_device.lookup", "mac_address", device.MacAddress),
					resource.TestCheckResourceAttr("data.unifi_device.lookup", "ip_address", device.IPAddress),
					resource.TestCheckResourceAttr("data.unifi_device.lookup", "state", device.State),
					resource.TestCheckTypeSetElemAttr("data.unifi_device.lookup", "features.*", "switching"),
				),
			},
		},
	})
}

func TestAccLiveDataSourceWAN(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	wan := requireWAN(t, config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_wan" "lookup" {
  site_id = data.unifi_site.target.id
  id      = %q
}
`, wan.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_wan.lookup", "id", wan.ID),
					resource.TestCheckResourceAttr("data.unifi_wan.lookup", "name", wan.Name),
				),
			},
		},
	})
}

func TestAccLiveDataSourceSwitchStack(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	stack := requireSwitchStack(t, config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_switch_stack" "lookup" {
  site_id = data.unifi_site.target.id
  id      = %q
}
`, stack.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_switch_stack.lookup", "id", stack.ID),
					resource.TestCheckResourceAttr("data.unifi_switch_stack.lookup", "name", stack.Name),
				),
			},
		},
	})
}

func TestAccLiveDataSourceMcLagDomain(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	domain := requireMcLagDomain(t, config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_mc_lag_domain" "lookup" {
  site_id = data.unifi_site.target.id
  id      = %q
}
`, domain.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domain.lookup", "id", domain.ID),
					resource.TestCheckResourceAttr("data.unifi_mc_lag_domain.lookup", "name", domain.Name),
				),
			},
		},
	})
}

func TestAccLiveDataSourceLag(t *testing.T) {
	t.Parallel()

	config := requireLiveAcceptanceConfig(t)
	lag := requireLag(t, config)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: liveProviderConfig(config) + liveSiteLookupDataSource(config) + fmt.Sprintf(`
data "unifi_lag" "lookup" {
  site_id = data.unifi_site.target.id
  id      = %q
}
`, lag.ID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.unifi_lag.lookup", "id", lag.ID),
					resource.TestCheckResourceAttr("data.unifi_lag.lookup", "type", lag.Type),
				),
			},
		},
	})
}
