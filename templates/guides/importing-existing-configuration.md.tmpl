---
page_title: "Importing existing configuration"
description: |-
  Composite import IDs and brownfield tips for badgerops/unifi resources.
---

# Importing existing configuration

Most managed objects are site-scoped. Import IDs are **composite** strings, not bare UniFi object IDs.

## Import ID formats

| Resource | Import ID |
| --- | --- |
| `unifi_network` | `<site_id>/<network_id>` |
| `unifi_wifi_broadcast` | `<site_id>/<wifi_broadcast_id>` |
| `unifi_firewall_zone` | `<site_id>/<firewall_zone_id>` |
| `unifi_firewall_policy` | `<site_id>/<firewall_policy_id>` |
| `unifi_firewall_policy_ordering` | `<site_id>/<source_zone_id>/<destination_zone_id>` |
| `unifi_traffic_matching_list` | `<site_id>/<traffic_matching_list_id>` |
| `unifi_dns_policy` | `<site_id>/<dns_policy_id>` |
| `unifi_acl_rule` | `<site_id>/<acl_rule_id>` |
| `unifi_acl_rule_ordering` | `<site_id>` |
| `unifi_dhcp_reservation` | `<site_id>/<mac_address>` (legacy API) |
| `unifi_port_forward` | `<site_id>/<id>` (legacy API) |
| `unifi_wan_sla` | `<site_id>/<id>` (v2 API) |
| `unifi_setting_ips_suppression` | `<site_id>` (legacy API) |

Example:

```bash
terraform import unifi_network.trusted <site_id>/<network_id>
```

Each resource page also includes a generated import snippet under **Import**.

## Discovering existing objects with plural data sources

All collection-backed UniFi endpoints have plural data sources (such as `unifi_sites`, `unifi_devices`, `unifi_networks`, `unifi_wifi_broadcasts`, `unifi_firewall_zones`, `unifi_firewall_policies`, `unifi_traffic_matching_lists`, `unifi_dns_policies`, `unifi_acl_rules`, `unifi_dhcp_reservations`, `unifi_port_forwards`, and `unifi_wan_slas`) that work on Terraform `>= 1.5.7` and OpenTofu. Use them for inventory discovery, `for_each` fan-out, and auditing without needing to know object IDs ahead of time:

```hcl
data "unifi_site" "main" {
  name = "Default"
}

data "unifi_networks" "gateway" {
  site_id    = data.unifi_site.main.id
  management = "GATEWAY"
  enabled    = true
}

output "gateway_network_ids" {
  value = { for n in data.unifi_networks.gateway.networks : n.name => n.id }
}
```

Plural data sources support optional client-side filters (such as `name_regex`, `enabled`, `type`, `action`, `management`, or `protocol`) and return an empty list when zero items match.

## Discovering and importing with Terraform List Resources (Terraform 1.14+)

On Terraform `1.14+`, the 10 collection-backed managed resources (`unifi_network`, `unifi_wifi_broadcast`, `unifi_firewall_zone`, `unifi_firewall_policy`, `unifi_traffic_matching_list`, `unifi_dns_policy`, `unifi_acl_rule`, `unifi_dhcp_reservation`, `unifi_port_forward`, and `unifi_wan_sla`) also support native **List Resources** (`terraform query`) and **Resource Identity** (`identity` import blocks).

Create a `.tfquery.hcl` file:

```hcl
list "unifi_network" "all" {
  provider = unifi
  config {
    site_id = "<site_id>"
  }
}
```

Then run `terraform query` (or `terraform query -generate-config-out=generated.tf` to generate import blocks and resource skeletons):

```bash
terraform query
```

Resources with `ResourceIdentity` can also be imported with an identity-based `import` block (Terraform `1.12+`) in addition to legacy `<site_id>/<id>` composite import strings:

```hcl
import {
  to = unifi_network.trusted
  identity = {
    site_id = "<site_id>"
    id      = "<network_id>"
  }
}
```

For `unifi_dhcp_reservation`, the identity attributes are `site_id` and `mac_address`.

## Brownfield tips

1. Resolve the site first with [`data.unifi_site`](../data-sources/site) (by name) and use that `id` in every import string and resource.
2. Import networks and zones before policies that reference them; import policies before ordering resources when possible.
3. For WiFi PPSK broadcasts, UniFi responses may omit passphrases. After import, supply passphrases in configuration so state stays complete — see [`unifi_wifi_broadcast`](../resources/wifi_broadcast).
4. Enable zone-based firewall in the UI before importing firewall zones or policies. See [Zone-based firewall](zone-based-firewall).
5. Expect a first plan after import to show drift on fields the UI left unset or that the Integration API normalizes (booleans, enums, frequency lists). Prefer aligning config to the API over force-replacing production objects.

## Related

- [Getting started](getting-started)
- [Zone-based firewall](zone-based-firewall)
