# List firewall policies in a site, optionally filtered by action, enabled state, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_firewall_policies" "allow" {
  site_id = data.unifi_site.main.id
  action  = "ALLOW"
  enabled = true
}
