package provider

import (
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The console settings as Network 10.6 stores them, including fields the
// resource doesn't model (data retention, analytics).
func mockSuperMgmtSetting() map[string]any {
	return map[string]any{
		"_id": "setting-super-mgmt", "key": "super_mgmt", "site_id": "legacy-site",
		"autobackup_enabled": false, "autobackup_cron_expr": "0 0 * * 0", "autobackup_days": 60,
		"autobackup_max_files": 7, "autobackup_timezone": "Europe/Berlin", "backup_to_cloud_enabled": false,
		"data_retention_time_in_hours_for_others": 8760, "enable_analytics": false,
	}
}

func TestAccResourceSettingBackup(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["super_mgmt"] = mockSuperMgmtSetting()
	resourceName := "unifi_setting_backup.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Daily automatic backups, kept off the console; unset fields keep their values.
				Config: siteSettingConfig(api, "unifi_setting_backup", `
  enabled          = true
  schedule         = "0 3 * * *"
  cloud_enabled    = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "schedule", "0 3 * * *"),
					resource.TestCheckResourceAttr(resourceName, "max_files", "7"),
					resource.TestCheckResourceAttr(resourceName, "retention_days", "60"),
					checkSiteSettingField(api, "super_mgmt", "autobackup_enabled", true),
					checkSiteSettingField(api, "super_mgmt", "autobackup_cron_expr", "0 3 * * *"),
					checkSiteSettingField(api, "super_mgmt", "backup_to_cloud_enabled", true),
					checkSiteSettingField(api, "super_mgmt", "autobackup_timezone", "Europe/Berlin"),
					checkSiteSettingField(api, "super_mgmt", "data_retention_time_in_hours_for_others", 8760),
				),
			},
			siteSettingImportStep(resourceName),
			{
				Config: siteSettingConfig(api, "unifi_setting_backup", `
  enabled        = true
  schedule       = "0 3 * * *"
  max_files      = 30
  retention_days = 90
  cloud_enabled  = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					checkSiteSettingField(api, "super_mgmt", "autobackup_max_files", 30),
					checkSiteSettingField(api, "super_mgmt", "autobackup_days", 90),
				),
			},
		},
	})
}

func TestAccResourceSettingBackupDetectsDrift(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["super_mgmt"] = mockSuperMgmtSetting()
	config := siteSettingConfig(api, "unifi_setting_backup", `  enabled = true`)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() {
					api.mu.Lock()
					defer api.mu.Unlock()
					api.siteSettings["super_mgmt"]["autobackup_enabled"] = false
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccResourceSettingBackupRejectsInvalidValues(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.siteSettings["super_mgmt"] = mockSuperMgmtSetting()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      siteSettingConfig(api, "unifi_setting_backup", "  enabled = true\n  schedule = \"daily\""),
				ExpectError: regexp.MustCompile(`five cron fields`),
			},
			{
				Config:      siteSettingConfig(api, "unifi_setting_backup", "  enabled = true\n  max_files = 0"),
				ExpectError: regexp.MustCompile(`at least 1`),
			},
		},
	})
}
