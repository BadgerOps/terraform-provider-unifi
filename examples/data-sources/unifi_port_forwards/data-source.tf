# List port forwarding rules in a site, optionally filtered by protocol, enabled state, or name regex.
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_port_forwards" "tcp" {
  site_id  = data.unifi_site.main.id
  protocol = "tcp"
  enabled  = true
}
