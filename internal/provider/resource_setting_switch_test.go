package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The switching settings as Network 10.6 stores them, including fields the
// resource doesn't model.
func mockGlobalSwitchSetting() map[string]any {
	return map[string]any{
		"_id": "setting-global-switch", "key": "global_switch", "site_id": "legacy-site",
		"dhcp_snoop": false, "stp_version": "rstp", "jumboframe_enabled": false, "flowctrl_enabled": false,
		"radiusprofile_id": "radius-1", "switch_exclusions": []any{}, "dot1x_portctrl_enabled": false,
	}
}

func TestAccResourceSettingSwitch(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["global_switch"] = mockGlobalSwitchSetting()
	resourceName := "unifi_setting_switch.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Turning DHCP snooping on keeps every other switching setting.
				Config: siteSettingConfig(api, "unifi_setting_switch", `  dhcp_snooping_enabled = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "dhcp_snooping_enabled", "true"),
					checkSiteSettingField(api, "global_switch", "dhcp_snoop", true),
					checkSiteSettingField(api, "global_switch", "stp_version", "rstp"),
					checkSiteSettingField(api, "global_switch", "radiusprofile_id", "radius-1"),
				),
			},
			siteSettingImportStep(resourceName),
			{
				Config: siteSettingConfig(api, "unifi_setting_switch", `  dhcp_snooping_enabled = false`),
				Check:  checkSiteSettingField(api, "global_switch", "dhcp_snoop", false),
			},
		},
	})
}

// A change made in the UI shows up as drift on the next plan.
func TestAccResourceSettingSwitchDetectsDrift(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["global_switch"] = mockGlobalSwitchSetting()
	config := siteSettingConfig(api, "unifi_setting_switch", `  dhcp_snooping_enabled = true`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() {
					api.mu.Lock()
					defer api.mu.Unlock()
					api.siteSettings["global_switch"]["dhcp_snoop"] = false
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}
