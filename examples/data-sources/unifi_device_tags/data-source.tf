# List device tags in a site, optionally filtered by name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_device_tags" "all" {
  site_id = data.unifi_site.main.id
}
