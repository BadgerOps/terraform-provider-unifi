# List site-to-site VPN tunnels in a site, optionally filtered by type or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_site_to_site_vpn_tunnels" "all" {
  site_id = data.unifi_site.main.id
}
