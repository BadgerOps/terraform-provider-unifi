# List multi-chassis LAG domains in a site, optionally filtered by name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_mc_lag_domains" "all" {
  site_id = data.unifi_site.main.id
}
