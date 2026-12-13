# List WiFi broadcasts in a site, optionally filtered by type, enabled state, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_wifi_broadcasts" "enabled" {
  site_id = data.unifi_site.main.id
  enabled = true
}
