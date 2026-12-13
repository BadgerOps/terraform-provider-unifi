# List firewall zones in a site, optionally filtered by name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_firewall_zones" "all" {
  site_id = data.unifi_site.main.id
}
