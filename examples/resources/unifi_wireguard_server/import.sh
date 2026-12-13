# Import using the integration site UUID and the Integration API VPN server ID
# (the id returned by the unifi_vpn_server data source).
terraform import unifi_wireguard_server.employees <site_id>/<vpn_server_id>
