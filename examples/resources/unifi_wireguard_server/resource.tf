data "unifi_site" "main" {
  name = "Default"
}

resource "unifi_wireguard_server" "employees" {
  site_id     = data.unifi_site.main.id
  name        = "Employee VPN"
  subnet      = "192.168.10.1/24"
  port        = 51820
  dns_servers = ["192.168.10.1"]
}

# The server's ID is the VPN server ID that firewall policies use.
output "employee_vpn_public_key" {
  value = unifi_wireguard_server.employees.public_key
}
