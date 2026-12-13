# List LAGs in a site, optionally filtered by type.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_lags" "all" {
  site_id = data.unifi_site.main.id
}
