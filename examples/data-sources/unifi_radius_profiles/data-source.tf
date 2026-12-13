# List RADIUS profiles in a site, optionally filtered by name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_radius_profiles" "all" {
  site_id = data.unifi_site.main.id
}
