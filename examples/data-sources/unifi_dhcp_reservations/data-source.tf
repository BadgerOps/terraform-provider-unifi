# List DHCP reservations in a site, optionally filtered by enabled state or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_dhcp_reservations" "enabled" {
  site_id = data.unifi_site.main.id
  enabled = true
}
