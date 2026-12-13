data "unifi_site" "default" {
  name = "Default"
}

data "unifi_network" "office" {
  site_id = data.unifi_site.default.id
  name    = "Office"
}

data "unifi_network" "iot" {
  site_id = data.unifi_site.default.id
  name    = "IoT"
}

# Block (not only alert) on every internal network.
resource "unifi_setting_ips" "default" {
  site_id     = data.unifi_site.default.id
  mode        = "ips"
  network_ids = [data.unifi_network.office.id, data.unifi_network.iot.id]
}
