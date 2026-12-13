# List traffic matching lists in a site, optionally filtered by type or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_traffic_matching_lists" "ports" {
  site_id = data.unifi_site.main.id
  type    = "PORTS"
}
