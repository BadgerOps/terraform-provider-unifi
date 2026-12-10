data "unifi_site" "default" {
  name = "Default"
}

# Daily backups at 03:00, 30 kept, also stored off the console in the UniFi cloud.
resource "unifi_setting_backup" "default" {
  site_id       = data.unifi_site.default.id
  enabled       = true
  schedule      = "0 3 * * *"
  max_files     = 30
  cloud_enabled = true
}
