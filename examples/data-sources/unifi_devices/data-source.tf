# List adopted devices in a site, optionally filtered by state, feature, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_devices" "switches" {
  site_id          = data.unifi_site.main.id
  required_feature = "switching"
  state            = "ONLINE"
}
