# List DNS policies in a site, optionally filtered by type, enabled state, or domain regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_dns_policies" "a_records" {
  site_id = data.unifi_site.main.id
  type    = "A_RECORD"
  enabled = true
}
