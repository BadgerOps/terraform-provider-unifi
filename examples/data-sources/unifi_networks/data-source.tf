# List networks in a site, optionally filtered by management type, enabled state, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_networks" "gateway" {
  site_id    = data.unifi_site.main.id
  management = "GATEWAY"
  enabled    = true
}
