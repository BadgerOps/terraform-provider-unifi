data "unifi_site" "default" {
  name = "Default"
}

# Drop DHCP offers from untrusted switch ports (rogue DHCP servers).
resource "unifi_setting_switch" "default" {
  site_id               = data.unifi_site.default.id
  dhcp_snooping_enabled = true
}
