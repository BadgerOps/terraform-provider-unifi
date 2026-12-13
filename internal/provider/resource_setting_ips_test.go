package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const (
	ipsOfficeNetworkID = "6a1b0000-0000-4000-8000-000000000001"
	ipsIoTNetworkID    = "6a1b0000-0000-4000-8000-000000000002"
)

// The IPS setting as Network 10.6 stores it: networks by legacy ID, and
// fields the resource doesn't model, a token among them.
func seedIPSSetting(api *mockUniFiAPI) {
	api.legacyNetworkconfs = []map[string]any{
		{"_id": "legacy-office", "external_id": ipsOfficeNetworkID, "name": "Office"},
		{"_id": "legacy-iot", "external_id": ipsIoTNetworkID, "name": "IoT"},
		{"_id": "legacy-wan", "name": "WAN"},
	}
	api.siteSettings["ips"] = map[string]any{
		"_id": "setting-ips", "key": "ips", "site_id": "legacy-site",
		"ips_mode": "ids", "enabled_networks": []any{"legacy-office"},
		"enabled_categories": []any{"emerging-malware", "botcc"},
		"utm_token":          "fake-utm-token", "dns_filtering": true, "honeypot_enabled": false,
	}
}

func TestAccResourceSettingIPS(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	seedIPSSetting(api)
	resourceName := "unifi_setting_ips.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Prevention on every network, named by integration network ID.
				Config: siteSettingConfig(api, "unifi_setting_ips", `
  mode        = "ips"
  network_ids = ["`+ipsOfficeNetworkID+`", "`+ipsIoTNetworkID+`"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "mode", "ips"),
					resource.TestCheckTypeSetElemAttr(resourceName, "network_ids.*", ipsIoTNetworkID),
					resource.TestCheckResourceAttr(resourceName, "categories.#", "2"),
					checkSiteSettingField(api, "ips", "ips_mode", "ips"),
					checkSiteSettingField(api, "ips", "enabled_networks", []any{"legacy-iot", "legacy-office"}),
					checkSiteSettingField(api, "ips", "enabled_categories", []any{"emerging-malware", "botcc"}),
					checkSiteSettingField(api, "ips", "utm_token", "fake-utm-token"),
					resource.TestCheckNoResourceAttr(resourceName, "utm_token"),
				),
			},
			siteSettingImportStep(resourceName),
			{
				Config: siteSettingConfig(api, "unifi_setting_ips", `
  mode        = "ips"
  network_ids = ["`+ipsOfficeNetworkID+`"]
  categories  = ["botcc", "emerging-scan"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkSiteSettingField(api, "ips", "enabled_networks", []any{"legacy-office"}),
					checkSiteSettingField(api, "ips", "enabled_categories", []any{"botcc", "emerging-scan"}),
				),
			},
		},
	})
}

// Detection-only switched on in the UI shows up as drift.
func TestAccResourceSettingIPSDetectsDrift(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	seedIPSSetting(api)
	config := siteSettingConfig(api, "unifi_setting_ips", `  mode = "ips"`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() {
					api.mu.Lock()
					defer api.mu.Unlock()
					api.siteSettings["ips"]["ips_mode"] = "ids"
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccResourceSettingIPSRejectsUnknownNetworkAndMode(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	seedIPSSetting(api)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      siteSettingConfig(api, "unifi_setting_ips", `  mode = "block-everything"`),
				ExpectError: regexp.MustCompile(`(?s)mode.*disabled.*ids.*ips`),
			},
			{
				Config:      siteSettingConfig(api, "unifi_setting_ips", "  mode = \"ips\"\n  network_ids = [\"6a1b0000-0000-4000-8000-0000000000ff\"]"),
				ExpectError: regexp.MustCompile(`No network with ID`),
			},
		},
	})
	if fields := api.siteSettings["ips"]; fields["ips_mode"] != "ids" {
		t.Fatalf("a rejected configuration changed the controller: ips_mode = %v", fields["ips_mode"])
	}
}
