# List VPN servers in a site, optionally filtered by type, enabled state, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_vpn_servers" "all" {
  site_id = data.unifi_site.main.id
}
