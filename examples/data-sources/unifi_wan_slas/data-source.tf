# List WAN SLA monitor groups in a site, optionally filtered by health type or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_wan_slas" "all" {
  site_id = data.unifi_site.main.id
}
