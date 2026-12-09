package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The gateway settings as Network 10.6 stores them, including fields the
// resource doesn't model (timeouts, helper modules, DNS verification).
func mockGatewaySetting() map[string]any {
	return map[string]any{
		"_id": "setting-usg", "key": "usg", "site_id": "legacy-site",
		"upnp_enabled": true, "upnp_nat_pmp_enabled": true, "upnp_secure_mode": false,
		"send_redirects": true, "receive_redirects": false, "syn_cookies": true, "broadcast_ping": false,
		"mss_clamp": "auto", "sip_module": false, "tcp_established_timeout": 7440,
		"dns_verification": map[string]any{"domain": "ui.com", "primary_dns_server": "1.1.1.1", "setting_preference": "auto"},
	}
}

func TestAccResourceSettingGateway(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["usg"] = mockGatewaySetting()
	resourceName := "unifi_setting_gateway.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Hardening: UPnP and ICMP redirects off. Unset fields keep the controller's value.
				Config: siteSettingConfig(api, "unifi_setting_gateway", "  upnp_enabled = false\n  send_redirects = false"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "upnp_enabled", "false"),
					resource.TestCheckResourceAttr(resourceName, "send_redirects", "false"),
					resource.TestCheckResourceAttr(resourceName, "syn_cookies", "true"),
					resource.TestCheckResourceAttr(resourceName, "upnp_nat_pmp_enabled", "true"),
					checkSiteSettingField(api, "usg", "upnp_enabled", false),
					checkSiteSettingField(api, "usg", "send_redirects", false),
					checkSiteSettingField(api, "usg", "upnp_nat_pmp_enabled", true),
					checkSiteSettingField(api, "usg", "tcp_established_timeout", 7440),
					checkSiteSettingField(api, "usg", "dns_verification", map[string]any{"domain": "ui.com", "primary_dns_server": "1.1.1.1", "setting_preference": "auto"}),
				),
			},
			siteSettingImportStep(resourceName),
			{
				Config: siteSettingConfig(api, "unifi_setting_gateway", `
  upnp_enabled         = false
  upnp_nat_pmp_enabled = false
  upnp_secure_mode     = true
  send_redirects       = false
  receive_redirects    = false
  syn_cookies          = true
  broadcast_ping       = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkSiteSettingField(api, "usg", "upnp_nat_pmp_enabled", false),
					checkSiteSettingField(api, "usg", "upnp_secure_mode", true),
					checkSiteSettingField(api, "usg", "mss_clamp", "auto"),
				),
			},
		},
	})
}

// UPnP switched back on in the UI shows up as drift.
func TestAccResourceSettingGatewayDetectsDrift(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["usg"] = mockGatewaySetting()
	config := siteSettingConfig(api, "unifi_setting_gateway", `  upnp_enabled = false`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() {
					api.mu.Lock()
					defer api.mu.Unlock()
					api.siteSettings["usg"]["upnp_enabled"] = true
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}
