# List ACL rules in a site, optionally filtered by type, action, enabled state, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_acl_rules" "ipv4" {
  site_id = data.unifi_site.main.id
  type    = "IPV4"
}
