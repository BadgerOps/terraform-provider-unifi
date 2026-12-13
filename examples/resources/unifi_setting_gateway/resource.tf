data "unifi_site" "default" {
  name = "Default"
}

# No client-opened port forwards, no ICMP redirects. Unset toggles keep the controller's value.
resource "unifi_setting_gateway" "default" {
  site_id        = data.unifi_site.default.id
  upnp_enabled   = false
  send_redirects = false
  syn_cookies    = true
}
