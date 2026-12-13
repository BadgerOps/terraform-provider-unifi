# Changelog

All notable changes to this project will be documented in this file.

The format follows Keep a Changelog and the release numbers follow Semantic Versioning.

## [Unreleased]

This release hardens the API client and checks configuration at plan time. It is a drop-in upgrade: no schema version or state migration, and a live Network 11.1.61 deployment plans no changes after upgrading from 0.7.1.

### Upgrade notes

- **Redirects:** the provider now refuses to follow a redirect to a different host or port, or from `https` to `http`, so the API key can't leak to another origin. A same-host `http` → `https` upgrade is still followed. If your `api_url` relies on a cross-host redirect, point it at the final URL.
- **Plan-time validation:** `unifi_network`, `unifi_firewall_policy`, `unifi_acl_rule`, `unifi_dns_policy`, `unifi_traffic_matching_list`, `unifi_dhcp_reservation`, and all 20 selector-based data sources now validate at plan time. Configs that previously reached the controller or failed at read time now fail at validate/plan time, including: empty or whitespace-only `name`, `site_id`, zone ID, `domain` or RADIUS `profile_id`; malformed IP, MAC, VLAN, or prefix-length values; whitespace-padded `unifi_dhcp_reservation.mac_address` or `fixed_ip` (previously trimmed); IPv4-mapped IPv6 addresses (`::ffff:a.b.c.d`) in IP validators; and missing or conflicting lookup selectors (`id`/`name`/etc.) on data sources.
- **`unifi_firewall_policy_ordering`:** changing `source_zone_id` or `destination_zone_id` now plans a replacement.

### Security

- Formatted API client error bodies now recursively redact sensitive JSON fields (such as WiFi `passphrase` / `preshared_keys`, SSH `x_ssh_password` / `x_ssh_sha512passwd`, `x_api_token`, SNMP `community`, `secret`, `private_key`, and `key_data`) with `[REDACTED]` and cap formatted body length at 1024 bytes while preserving non-sensitive controller validation diagnostics.
- Release artifact signing (`scripts/sign-release-artifacts.sh` and the release workflow) now passes the GPG passphrase over standard input (`--passphrase-fd 0`) instead of as a command-line argument, preventing exposure in process listings and audit logs. This affects release signing only, not the provider binary.
- The API client only follows redirects that stay on the same origin (scheme, host and port), apart from a same-host `http` → `https` upgrade, and refuses `https` → `http` downgrades at any hop. Before, Go's HTTP client forwarded the `X-API-KEY` header on a redirect to any host unless `tls_certificate_sha256` was set. ([#91](https://github.com/BadgerOps/terraform-provider-unifi/pull/91))
- The OpenAPI drift check downloads only over HTTPS, including redirects, and refuses a packaged `api-docs/integration.json` that is a symlink or resolves outside the extracted package. This affects repository CI only, not the provider binary. ([#92](https://github.com/BadgerOps/terraform-provider-unifi/pull/92))

### Added

- **`unifi_wireguard_server`** creates and manages a WireGuard remote-access VPN server (legacy `rest/networkconf`). Its `id` is the Integration API VPN server ID, so firewall policies and `unifi_vpn_server` lookups refer to it directly. The provider generates the server key pair on create; the private key goes only to the controller and is never stored in state, and controller errors that echo it are redacted. Unset attributes keep the controller's values, so importing a server created in the UI changes nothing. Clients (peers) are not managed. ([#113](https://github.com/BadgerOps/terraform-provider-unifi/issues/113))
- **23 plural data sources** covering every collection-backed UniFi API endpoint (`unifi_sites`, `unifi_devices`, `unifi_networks`, `unifi_wifi_broadcasts`, `unifi_firewall_zones`, `unifi_firewall_policies`, `unifi_traffic_matching_lists`, `unifi_dns_policies`, `unifi_acl_rules`, `unifi_dhcp_reservations`, `unifi_port_forwards`, `unifi_wan_slas`, `unifi_radius_profiles`, `unifi_device_tags`, `unifi_vpn_servers`, `unifi_site_to_site_vpn_tunnels`, `unifi_dpi_applications`, `unifi_dpi_application_categories`, `unifi_countries`, `unifi_wans`, `unifi_switch_stacks`, `unifi_mc_lag_domains`, and `unifi_lags`). All plural data sources support optional client-side filtering (such as `name_regex` / `domain_regex`, `enabled`, `type`, `action`, `state`, `management`, `protocol`, `required_feature`, and `monitor_health_type`), sort deterministically by stable identifier, return an empty list when zero items match, and work on Terraform `>= 1.5.7` and OpenTofu.
- **Terraform List Resources and Resource Identity** (`terraform query`, Terraform `1.14+` / `identity` import blocks on Terraform `1.12+`) for all 10 collection-backed managed resources (`unifi_network`, `unifi_wifi_broadcast`, `unifi_firewall_zone`, `unifi_firewall_policy`, `unifi_traffic_matching_list`, `unifi_dns_policy`, `unifi_acl_rule`, `unifi_dhcp_reservation`, `unifi_port_forward`, and `unifi_wan_sla`). Legacy composite `<site_id>/<id>` (and `<site_id>/<mac_address>`) import strings remain 100% supported.

### Changed

- Added an automatic retry HTTP transport (`max_retries`, `retry_min_wait_seconds`, `retry_max_wait_seconds`) across Integration, v2, and legacy API requests with per-attempt `request_timeout_seconds`, exponential backoff with full jitter, `Retry-After` header support, and HTTP method safety (`POST` retries only on `429`, `503`, or pre-send dial errors). Concurrent site reference lookups are coalesced into one `ListSites` request, and `unifi_dhcp_reservation` upserts reuse cached per-site network CIDR prefixes. ([#106](https://github.com/BadgerOps/terraform-provider-unifi/pull/106))
- Added native plan-time schema validators for `unifi_dhcp_reservation` (`site_id`, `mac_address`, `fixed_ip`), `unifi_network` (`vlan_id`, `ipv4_configuration.host_ip_address`, `ipv4_configuration.prefix_length`, and optional `dhcp_configuration` IPv4 fields `start_ip_address`, `end_ip_address`, `gateway_ip_address_override`), and `unifi_dns_policy` (`ipv4_address`, `ipv6_address`, `ip_address`), plus `ConfigValidators` across all 20 selector-based data sources. Optional IP fields on `unifi_network` and `unifi_dns_policy` continue to accept `""`, while malformed values, whitespace-padded `unifi_dhcp_reservation.mac_address` / `fixed_ip` (previously trimmed), IPv4-mapped IPv6 addresses (`::ffff:a.b.c.d`) in IP validators, and missing or conflicting data source selectors now fail at validate/plan time instead of apply/read time. ([#110](https://github.com/BadgerOps/terraform-provider-unifi/pull/110))
- Plan-time validation (`ValidateConfig` and schema validators) now runs for `unifi_network`, `unifi_firewall_policy`, `unifi_acl_rule`, `unifi_dns_policy`, and `unifi_traffic_matching_list` (in addition to `unifi_wifi_broadcast`), accumulating attribute-scoped errors in a single pass while skipping unknown values. Configurations with empty or whitespace-only `name`, `site_id`, zone ID (`source_zone_id`/`destination_zone_id`), `domain`, or RADIUS `profile_id` values, which previously were sent to the controller at apply time, now fail at plan time. ([#100](https://github.com/BadgerOps/terraform-provider-unifi/pull/100))
- `id` stays known during in-place updates on `unifi_firewall_zone`, `unifi_dhcp_reservation`, `unifi_traffic_matching_list`, `unifi_dns_policy`, `unifi_acl_rule` and `unifi_acl_rule_ordering`, so plans no longer show it, or values derived from it, as "(known after apply)". A schema invariant test now checks every registered resource for a known `id` on update and `RequiresReplace` on its identity attributes. ([#98](https://github.com/BadgerOps/terraform-provider-unifi/pull/98))
- `unifi_firewall_policy_ordering`: changing `source_zone_id` or `destination_zone_id` now plans a replacement instead of updating the new zone pair in place. ([#98](https://github.com/BadgerOps/terraform-provider-unifi/pull/98))
- Development: the provider tests share a modular mock harness, and `make test-unit` runs the pure Go tests offline without Terraform. Tests look up Terraform on `PATH` first and accept only HashiCorp Terraform. ([#94](https://github.com/BadgerOps/terraform-provider-unifi/pull/94))

### Fixed

- `unifi_network` and `unifi_wifi_broadcast`: updates now perform a raw-JSON read-modify-write (`GET` then `PUT`) so unmodelled controller settings (such as IPv6 configuration, outbound NAT, unmodelled DHCP server options, and unmodelled WiFi settings like MLO, mDNS proxy, multicast/client filtering, blackout schedules, and captive portal settings) are preserved instead of silently deleted. Clearing a modelled optional attribute still removes it, read-only fields are stripped before `PUT`, and changing `management`, DHCP `mode`, or WiFi `type` drops incompatible subtype-only unmodelled keys.
- `unifi_firewall_policy_ordering` is removed from state when the controller reports it not found, instead of failing the read. ([#98](https://github.com/BadgerOps/terraform-provider-unifi/pull/98))

## [0.7.1] - 2026-12-12

This release builds the provider with Go 1.26.12 for three `net/http` and `golang.org/x/net` advisories, and collects four community fixes from dreh23. It is a drop-in upgrade: no schema version or state migration. Against a live Network 11.1.61 deployment it plans the same changes as 0.7.0, with fewer values shown as known after apply.

### Upgrade notes

- **`unifi_dhcp_reservation`**: changing `mac_address` now plans a replacement instead of an in-place update. A change of letter case only is not a replacement.
- **`unifi_firewall_policy`**: `index` still shows as known after apply on in-place changes, because the controller renumbers it. Don't reference it; it is planned for deprecation in [#96](https://github.com/BadgerOps/terraform-provider-unifi/issues/96).

### Security

- Built with Go 1.26.12 and `golang.org/x/net` v0.65.0 for GO-2026-7049 (`net/http`), GO-2026-7051 and GO-2026-7052 (`golang.org/x/net`). ([#97](https://github.com/BadgerOps/terraform-provider-unifi/pull/97))
- The scheduled OpenAPI drift check no longer interpolates upstream firmware metadata into its shell step, and validates that metadata before use. This affects repository CI only, not the provider binary. ([#90](https://github.com/BadgerOps/terraform-provider-unifi/pull/90))

### Changed

- The legacy API reads that every device and setting resource repeated are cached per provider instance (one Terraform command): the site reference, the site's device list, and the network ID map. A plan with ten switch port resources now lists sites and devices once instead of once per resource. Writes never use the cache: a read-modify-write fetches the current device, reads back fresh, and clears the device cache; every network create, update or delete clears the network map, so a network made in the same apply is found. A read that was in flight during a write doesn't store its stale result. ([#89](https://github.com/BadgerOps/terraform-provider-unifi/pull/89), thanks dreh23)
- Development: the Nix shell provides HashiCorp Terraform 1.5.7 (MPL 2.0) and `python3`, and the doc and version scripts no longer need Perl ([#93](https://github.com/BadgerOps/terraform-provider-unifi/pull/93)). `internal/client` has an `httptest` unit suite with an 85% coverage floor in `make check` ([#99](https://github.com/BadgerOps/terraform-provider-unifi/pull/99)). The unused `internal/translate` package is removed, and `ARCHITECTURE.md` and a resource authoring guide in `CONTRIBUTING.md` are added ([#95](https://github.com/BadgerOps/terraform-provider-unifi/pull/95)).

### Fixed

- `unifi_dhcp_reservation`: changing `mac_address` now replaces the reservation instead of updating it in place. The update wrote the fixed IP onto the new client while the old client still held it, and the controller refused with `api.err.DuplicateFixedIP`; delete-then-create frees the IP first. A `mac_address` that differs only in letter case or surrounding space is the same client and doesn't trigger a replacement. ([#87](https://github.com/BadgerOps/terraform-provider-unifi/pull/87), thanks dreh23)
- `unifi_firewall_policy` and `unifi_firewall_policy_ordering` no longer show their IDs as "(known after apply)" on in-place changes. The policy `id` is kept from state, and the ordering's synthetic `id` is planned from its site and zones. The policy `index` stays unknown in the plan of a change: it is the policy's position in its zone pair, which the controller renumbers when another policy of the pair is created, deleted or moved in the same apply. ([#88](https://github.com/BadgerOps/terraform-provider-unifi/pull/88), thanks dreh23)
- `make gofmt-check` passed whenever gofmt itself failed, for example on a syntax error. It now fails on a gofmt error as well as on unformatted files, and lists the files that need formatting. ([#86](https://github.com/BadgerOps/terraform-provider-unifi/pull/86), thanks dreh23)

## [0.7.0] - 2026-12-07

This release collects three community fixes and one behaviour change to `site_id`. It is a drop-in upgrade: no schema version or state migration, and configurations that never change `site_id` plan the same resources as before, with fewer values shown as known after apply.

### Upgrade notes

- **Quieter plans for `unifi_network`** ([#80](https://github.com/BadgerOps/terraform-provider-unifi/pull/80)): an in-place update no longer shows `id` and `default` as known after apply. On a real site this removed about a quarter of the reported changes from a plan.
- **DHCP guarding state** ([#79](https://github.com/BadgerOps/terraform-provider-unifi/pull/79)): a network whose import or refresh failed because the controller returned blank trusted-server slots reads correctly now. If a previous apply left it tainted or erroring, run `terraform apply -refresh-only` or import it again.
- **Switch port writes wait for the controller** ([#81](https://github.com/BadgerOps/terraform-provider-unifi/pull/81)): each `unifi_device_port_override` write can now take up to 30 seconds while the switch provisions. Ports of one switch are still written one after another.
- **Changing `site_id` replaces the object** ([#84](https://github.com/BadgerOps/terraform-provider-unifi/pull/84)): on the ten resources listed under Changed, a `site_id` change now plans destroy and create instead of an in-place update. Review such plans before applying; if you meant to move an object between sites, this is now what happens.

### Changed

- Changing `site_id` now plans a replacement (destroy and create) on `unifi_network`, `unifi_wifi_broadcast`, `unifi_firewall_zone`, `unifi_firewall_policy`, `unifi_firewall_policy_ordering`, `unifi_dhcp_reservation`, `unifi_traffic_matching_list`, `unifi_dns_policy`, `unifi_acl_rule` and `unifi_acl_rule_ordering`, as it already did on the other resources. Before, it planned an in-place update, which sent the object's ID from state to the new site: the controller rejected it, or it changed an object that wasn't the one in state. Configurations that never change `site_id` plan exactly as before. A test now requires `RequiresReplace` on `site_id` for every resource. ([#84](https://github.com/BadgerOps/terraform-provider-unifi/pull/84))

### Fixed

- Kept `unifi_network`'s `id` and `default` known when planning an in-place update, instead of showing them as known after apply. ([#80](https://github.com/BadgerOps/terraform-provider-unifi/pull/80), thanks Rotonen)

- Fixed `unifi_network` state conversion for DHCP guarding when the controller returns duplicate blank trusted-server slots. Import and refresh now discard empty slots, deduplicate real addresses, and preserve a known set instead of an unknown required attribute. ([#79](https://github.com/BadgerOps/terraform-provider-unifi/pull/79), thanks snackstation)

- `unifi_device_port_override` no longer fails an apply with "Provider produced inconsistent result" when the controller is still provisioning the switch: after the write it reads the port back until it shows the written values (up to 30 seconds, once a second), then returns the last read, so a value the controller really kept still shows as a difference. ([#81](https://github.com/BadgerOps/terraform-provider-unifi/pull/81), thanks dreh23)

## [0.6.0] - 2026-12-06

### Added

- Hardened provider publication by separating read-only artifact construction from the protected `release` environment that holds signing credentials and write permission. Release artifacts cross the boundary through GitHub's digest-verified artifact service, and the secret-bearing job no longer checks out or executes repository scripts.

- Added `unifi_wan_sla` for a WAN SLA (Settings > Internet > WAN SLA): the ICMP or DNS monitors, their interval, period and loss, latency and jitter thresholds, and how the monitors combine, which decide when a WAN counts as down for failover and load balancing. It uses the Network application's v2 API (`/v2/api/site/<site>/wan-slas`), which the integration API doesn't cover; the client derives its address from the legacy API's. The monitor list is authoritative and numbered in order; an unset threshold is left out, which the controller treats as not evaluated. Updates send the stored document back with the modelled fields replaced, so unmodelled fields keep their values, also inside each monitor and its alert. Monitors are matched by position: the provider numbers them 1..n in list order, so removing one from the middle shifts the ones after it, and their unmodelled fields go with the position. Deleting an SLA that a WAN still uses is refused, naming the WAN. When the create answer has no ID, the new SLA is the one that wasn't listed before the request; an existing SLA with the same name is never adopted. Which WAN uses the SLA isn't changed. Tested with UniFi Network 11.0.104. Import with `<site_id>/<sla_id>`.

- Added `unifi_device_port_override` for the settings of one switch port (an entry of the device's legacy `port_overrides`): name, native network, and tagged networks (`auto`, `block_all`, or `custom` with excluded networks). Networks are given as integration network IDs and translated to the legacy networkconf IDs through their `external_id`. Writes read the device and change only that port's entry, keeping its unmodelled fields and the other ports as they are, and are serialised per device so several ports of one switch can be applied in parallel. Unset attributes keep the controller's value. `device_mac` is lower case with colons, the form the controller and an import use. Import with `<site_id>/<device_mac>/<port_idx>`; destroy only removes the resource from state, because resetting a port moves the device plugged into it to the default network.

- Added `unifi_device_management_network` for the network a device itself lives in (legacy `mgmt_network_id`), as an integration network ID. Only that field is written; the controller re-provisions the device. An unset management network reads as null. Import with `<site_id>/<device_mac>`; destroy only removes the resource from state.

- Added the provider option `tls_certificate_sha256`, which pins the console's TLS certificate by the SHA-256 fingerprint of its DER encoding (hex, colons optional). With it, only that exact certificate is accepted and CA and host name verification are not used, for a console's self-signed certificate (issued for `unifi.local`) reached by its LAN address. It fails closed on any other certificate, requires HTTPS (including redirects), and can't be combined with `allow_insecure`.

- Added `unifi_setting_device_management` for the toggles of the site's legacy Network setting `mgmt`: SSH access to the devices, SSH password logins, and automatic firmware updates with their hour. The SSH username, password, password hash and keys, and the controller's API and management keys, are deliberately not modelled: they never reach state, and every write sends them back unchanged. Each write to `mgmt` makes the controller regenerate its `x_api_token`, even when no value changes, so every apply that changes this resource rotates that token. Like the other site settings it takes over the existing document, or creates it on a site that has never saved it, and sends it back whole to preserve unmodelled fields; import with the site ID; destroy only removes the resource from state.

- Added `unifi_setting_remote_syslog`, `unifi_setting_ntp` and `unifi_setting_snmp` for the site's legacy Network settings `rsyslogd` (remote syslog server, port, log categories, netconsole), `ntp` (`auto` or up to four `manual` servers) and `snmp` (v1/v2c and v3 on or off). The settings exist once per site, so the resources take over the existing document, or create it on a site that has never saved it: writes read it, overlay only the configured fields and send the document back whole to preserve unmodelled fields, and unset attributes keep the controller's value. A field that was absent can become empty but never absent again. The SNMP community and v3 credentials are deliberately not modelled, so they never reach state. The syslog port keeps the controller's JSON type (a string on current versions). A syslog `ip` is only required while `this_controller` is off, so a fresh site's default of logging to the console itself can be imported and changed. Import with the site ID; destroy only removes the resource from state.

- Added manual release-candidate publishing and stable promotion from a tested RC commit, with shared CI gates, signed packages, immutable version checks, and installation/testing guides. Merging to `master` no longer publishes a stable release automatically.

- Added `unifi_setting_ips_suppression` for the site's IPS alert suppressions (CyberSecure > Suppressions), using the legacy Network setting `ips_suppression` because the integration API does not expose it. The resource is authoritative for the alert list: each alert suppresses one signature either everywhere (`type = "all"`) or only for tracked IPv4 or IPv6 addresses, prefixes, or UniFi networks (`type = "track"`). Writes read the current setting and replace only `alerts`, and send the document back whole, so the suppression whitelist and fields the provider does not model are preserved. The signature description is kept from the controller when it is not configured, and follows its signature when the list is reordered. A site that has never had the setting gets it created on the first apply. Import with the site ID; destroy only removes the resource from state and leaves the suppressions on the controller. Tracking values, duplicate signatures, and `tracking` with `type = "all"` are validated at plan time.

### Changed

- Refreshed the committed UniFi Network integration OpenAPI snapshot from `10.6.106` to `10.6.109`. Only the document's `info.version` changed. Endpoints and schemas are identical, so the generated client and the provider schema are unchanged.

- Bumped `github.com/oapi-codegen/runtime` from `1.4.0` to `1.9.1` and `github.com/hashicorp/terraform-plugin-testing` from `1.15.0` to `1.16.0`, with the transitive modules they pull in.

### Fixed

- `unifi_dhcp_reservation` explains `api.err.FixedIpAlreadyUsedByClient`: the error names the client that holds the address (from the response's `meta.mac`) and says to disconnect or forget it. The controller doesn't reserve an address another client is using, for example when a reservation moves to a new MAC while the old device is still online.

- Preserve omitted switch port exclusion lists in custom mode, and allow explicit empty port names and exclusion lists to clear their existing values.

- Corrected release mirror bundles to use Terraform's packed filesystem-mirror layout, and added a packaged-provider installation/schema check before publishing.

## [0.5.5] - 2026-10-28

### Fixed

- Registry documentation cross-links from the provider overview. Relative targets like `./guides/...` resolved against `.../latest/docs` (no trailing slash) to `.../latest/guides/...` and 404'd; overview links now use `docs/guides/...`, `docs/resources/...`, and `docs/data-sources/...` paths that stay under `/docs`.

## [0.5.4] - 2026-10-28

### Added

- Expanded Registry provider overview into a dense operator reference: auth and `api_url` shapes (local + cloud connector), site model, resource/data-source catalogs, legacy API exceptions, ordering resources, firewall quirks, WiFi notes, and import ID table.
- Registry guides for getting started, comparing against legacy UniFi providers, zone-based firewall quirks, and importing existing configuration (published with this release).

### Changed

- README leads with Registry links, a minimal install snippet, and an explicit invitation for community pull requests before the contributor/development material.

## [0.5.3] - 2026-10-28

### Fixed

- `unifi_firewall_policy`: default unset source and destination `port_filter.match_opposite` attributes to `false`, preventing an inconsistent result after apply and a tainted resource when the controller returns an explicit `false` ([#49](https://github.com/BadgerOps/terraform-provider-unifi/issues/49)).

## [0.5.2] - 2026-10-28

### Fixed

- `unifi_wifi_broadcast`: suppress perpetual no-op plans when `broadcasting_frequencies_ghz` includes `2.4`. Config and controller float64 bit patterns for that band can differ while naming the same radio; values are canonicalized to the Integration API enum (`2.4`, `5`, `6`) and a plan modifier keeps state when the band sets match. `id` now uses `UseStateForUnknown` so import/plan noise no longer rewrites it to `(known after apply)` on those updates ([#45](https://github.com/BadgerOps/terraform-provider-unifi/issues/45)).

## [0.5.1] - 2026-10-28

### Changed

- `unifi_wifi_broadcast` now validates its configuration during `terraform plan` instead of partway through `apply`. Checks whose inputs are unknown until apply still run at apply time.
- `unifi_wifi_broadcast`: `IOT_OPTIMIZED` broadcasts only allow `OPEN`, `WPA2_PERSONAL`, and `WPA2_ENTERPRISE` security. Live controllers reject WPA3 and mixed WPA2/WPA3 modes on IoT (and forbid PMF, which those modes need), so the provider rejects them at plan time instead of failing mid-apply.

### Deprecated

- `unifi_wifi_broadcast`: these `security_configuration` combinations were accepted by 0.4.0 but are not supported by the UniFi Integration API. They now produce a plan-time warning, are still sent to the controller unchanged, and will be rejected from 0.6.0:
  - `OPEN` security with `pmf_mode`, `fast_roaming_enabled`, `group_rekey_interval_seconds`, `wpa3_fast_roaming_enabled` or `sae_configuration`
  - `WPA2_PERSONAL` security with `wpa3_fast_roaming_enabled` or `sae_configuration`
  - `WPA3_PERSONAL` security with `wpa3_fast_roaming_enabled`
  - `IOT_OPTIMIZED` broadcasts with `pmf_mode`, `fast_roaming_enabled` or `group_rekey_interval_seconds` (softens the hard reject introduced in 0.5.0 so existing configs keep applying)

## [0.5.0] - 2026-10-27

### Added

- Added official Integration API support for WPA2 Enterprise, mixed WPA2/WPA3 Enterprise, and WPA3 Enterprise WiFi security, including RADIUS profiles, NAS-ID, MAC authentication, Change of Authorization, roaming, PMF, rekeying, and WPA3 security mode.
- Added WPA2 Personal PPSKs with per-key network assignment, sensitive state handling, and refresh preservation for passphrases omitted by UniFi responses. A PPSK broadcast omits the broadcast-level `network`, because each key carries its own.
- Added a `request_timeout_seconds` provider attribute for the per-request HTTP timeout, which was hardcoded to 30 seconds with no way to change it. A UniFi Network application can stop answering its API for minutes while it reprovisions devices after a WiFi change, which left a plan or apply failing partway through with `context deadline exceeded (Client.Timeout exceeded while awaiting headers)`. The default is unchanged at 30 seconds.

### Fixed

- Made `network` optional on `unifi_wifi_broadcast`. The controller forbids a broadcast-level network alongside `security_configuration.preshared_keys`, because each preshared key carries its own, so PPSK broadcasts could not be created at all while the attribute was required. It is still required for every other configuration, and the integration schema never listed it as required.
- Rejected `network` and `security_configuration.passphrase` alongside `security_configuration.preshared_keys` at plan time, matching the controller.
- Rejected `security_configuration.pmf_mode`, `security_configuration.fast_roaming_enabled`, and `security_configuration.group_rekey_interval_seconds` at plan time for `IOT_OPTIMIZED` broadcasts. The integration API documents all three as unavailable for IoT configuration, for every security type, so the controller silently ignored them.

## [0.4.1] - 2026-10-27

### Fixed

- Fixed `unifi_dhcp_reservation` and `unifi_port_forward` when `api_url` is a UniFi Site Manager cloud connector (`https://api.ui.com/v1/connector/consoles/<console-id>/network`). The legacy API base was derived as `<api_url>/proxy/network/api`, which the connector answers with HTTP 404; behind the connector the legacy API sits directly at `<api_url>/api`. Integration API paths are unchanged.
- Fixed `scripts/sync-version.sh` and `scripts/read-changelog-release.sh` the same way as `scripts/generate-docs.sh`: both read the release version with the three-argument `match()` that only GNU awk provides, so `make check-version-drift` and release note extraction failed with a syntax error where `awk` is mawk (Debian/Ubuntu default) or BSD awk.
- Fixed `scripts/generate-docs.sh` provider version extraction to use portable awk. It relied on the three-argument `match()` that only GNU awk provides, so the version came back empty and documentation generation failed on macOS and on any system where `awk` is BSD awk or mawk.

## [0.4.0] - 2026-10-06

### Added

- Added `unifi_port_forward` and `data.unifi_port_forward` for WAN port forwarding rules, using the legacy UniFi Network `rest/portforward` endpoint because the integration API does not expose port forwarding. Rules support create, read, update, delete, and `<site_id>/<id>` import; the data source selects by legacy ID or unique name. Port attributes are strings so single ports, ranges, and comma-separated lists round-trip without normalisation.
- `source` restricts a rule to an IPv4 address or CIDR prefix, or `any`. It reads back as `any` when source limiting is disabled on the controller, so a restriction switched off outside Terraform shows as a diff and is restored on apply.
- `source`, `destination_port`, `forward_port`, and `forward_ip` are validated at plan time.

### Changed

- Port forward updates send the complete controller object with only the modelled fields overlaid, so destination IP filters, source firewall groups, and fields the provider does not expose survive the legacy API's full-replace `PUT`. Setting a specific `source` on a rule that uses a source firewall group is rejected, because the controller treats the two as mutually exclusive.
- The legacy API helper shared with `unifi_dhcp_reservation` now reads the `meta` envelope on every response, so a failure reported with HTTP `200` is an error rather than a success, and `api.err.IdInvalid` and `api.err.NotFound` are treated as not found so deleting a rule that was already removed on the controller succeeds.
- Client error diagnostics include the controller response body when it carries more detail than the code and message, so legacy validation errors name the rejected field.

## [0.3.1] - 2026-10-04

### Fixed

- Fixed the weekly OpenAPI upstream check, which had failed on every run since 2026-08-03. It read the `stable` apt package index, which Ubiquiti left empty when that suite moved to the `10.5` line. The check now asks the Ubiquiti firmware API for the latest `unifi-native` release package and verifies the download against the published checksum.
- The upstream check workflow now opens a tracking issue when the check itself fails, instead of only failing the scheduled run.
- `data.unifi_switch_stack` keeps returning `member_device_ids` on controllers older than `10.6`. The client now decodes switch stack pages from the raw response, because the regenerated DTO no longer carries the `members` field those controllers return.

### Changed

- Refreshed the committed UniFi Network integration OpenAPI snapshot from `10.3.58` to `10.6.106` and regenerated the pinned `oapi-codegen` client. The `10.6.106` document adds no endpoints.
- Added optional `channel_2g_locked_to_6` and `dtim_period_2g_locked_to_3` attributes to `unifi_wifi_broadcast` and its data source, for the WiFi broadcast fields that UniFi Network `10.6` introduced. They are only sent when set, so existing configurations and older controllers are unaffected.
- `data.unifi_switch_stack` now exposes `device_id` and `unit_mac_addresses`. UniFi Network `10.6` reports stack members as units keyed by MAC address instead of device ID, so `member_device_ids` is resolved from the site's adopted devices on those controllers.
- `data.unifi_lag` resolves `member_device_ids` for switch stack LAGs on UniFi Network `10.6`, which identifies those members by unit MAC address.
- `scripts/check-openapi-upstream.sh` accepts `--save-spec PATH` to write the extracted `api-docs/integration.json`, and takes `--firmware-api-url`, `--product`, `--channel` and `--platform` in place of the removed apt options.

## [0.3.0] - 2026-10-04

### Security

- Bumped `golang.org/x/crypto` from `0.48.0` to `0.55.0`, resolving the open Dependabot advisories fixed in `0.52.0` for the SSH and SSH agent packages (including GHSA-5cgq-3rg8-m6cv, GHSA-jppx-rxg9-jmrx, GHSA-f5wc-c3c7-36mc, GHSA-89gr-r52h-f8rx, GHSA-x527-x647-q7gg, GHSA-vgwf-h737-ff37, and GHSA-rm3j-f69w-wqmq).
- Bumped `google.golang.org/grpc` from `1.79.3` to `1.83.2`, resolving GHSA-hrxh-6v49-42gf, GHSA-vp52-pcj8-j9qc, GHSA-qc2q-p7wx-3px3, and GHSA-2v4p-qf9q-27wj (xDS RBAC bypass, HTTP/2 DATA frame memory exhaustion, and a crash on requests missing `:authority` and `Host` headers).
- Bumped `golang.org/x/net` from `0.49.0` to `0.58.0`, resolving GHSA-5cv4-jp36-h3mw (HTML parser denial of service).

### Changed

- Updated the transitive `golang.org/x/mod`, `golang.org/x/sync`, `golang.org/x/sys`, `golang.org/x/text`, `golang.org/x/tools`, and `google.golang.org/genproto/googleapis/rpc` modules pulled in by the dependency bumps above.
- Promoted `github.com/google/uuid` to a direct requirement in `go.mod` to match its existing direct use in the provider.

## [0.2.15] - 2026-06-29

### Fixed

- Preserved UniFi Network metadata when translating generated network details into the provider client model.

## [0.2.14] - 2026-06-06

### Fixed

- Fixed the weekly OpenAPI upstream check so application package-only version bumps do not open provider snapshot drift issues when the upstream artifact does not include a newer `api-docs/integration.json`.

## [0.2.13] - 2026-05-25

### Fixed

- Fixed legacy DHCP reservation API URL derivation when `api_url` already ends in `/proxy/network/integration`.
- Fixed `unifi_dhcp_reservation` refresh behavior so missing legacy client records are removed from Terraform state and can be recreated on the next apply.

## [0.2.12] - 2026-05-05

### Changed

- Refreshed the committed UniFi Network integration OpenAPI snapshot from `10.2.105` to `10.3.58` and regenerated the pinned `oapi-codegen` client.
- Updated OpenAPI snapshot metadata and documentation to track the `unifi-native` `10.3.58-34147-1` source package and snapshot checksum.
- Added provider support for UniFi Network `10.3.58` WiFi schema additions: open security encryption modes and standard-broadcast DNS assistance configuration.
- Kept `mdns_forwarding_enabled` explicitly managed for gateway networks even though the refreshed upstream schema now allows the controller site default when the field is omitted.

## [0.2.11] - 2026-04-20

### Fixed

- `unifi_dhcp_reservation` now auto-creates the missing legacy configured-client record for adopted UniFi infrastructure devices before applying the reservation, while retaining coverage for both pre-existing client records and the adopted-device bootstrap path.

## [0.2.10] - 2026-04-20

### Added

- Added `unifi_dhcp_reservation` for managing DHCP reservations by site and MAC address, using the legacy UniFi Network client database endpoint because the committed integration API snapshot does not expose DHCP reservation writes.

### Changed

- Extended the client to derive both the integration API base URL and the legacy `/proxy/network/api` base URL from the configured `api_url` without breaking existing `/proxy/network` and `/integration` input shapes.
- Added mock-backed provider coverage for DHCP reservation CRUD/import behavior and for `unifi_firewall_policy` rules that use `action = "ALLOW"`, `allow_return_traffic = true`, and a destination `NETWORK` filter.
- Generated docs and examples now document `unifi_dhcp_reservation` and call out that it is the current exception to the provider's otherwise integration-API-focused surface.

## [0.2.9] - 2026-04-19

### Changed

- Reworked the Terraform Registry provider overview so the generated `docs/index.md` leads with public-facing guidance on what the provider manages, the required UniFi integration API setup, and the main configuration prerequisites.
- Pinned GitHub Actions Terraform setup to `1.5.7` and updated the Go test workflow to run provider tests against the installed Terraform binary instead of auto-downloading a CLI during test execution.

## [0.2.8] - 2026-04-17

### Changed

- Fixed release checksum generation so `terraform-provider-unifi_<version>_SHA256SUMS` records zip asset names without a leading `./`, matching the filenames attached to GitHub releases and accepted by Terraform Registry ingestion.

## [0.2.7] - 2026-04-17

### Changed

- Clarified the repository structure so the provider repo is explicitly documented as a provider distribution repository, not a reusable module repository.
- Added local READMEs for `examples/provider` and `examples/basic-site` so Registry-discovered nested Terraform directories are clearly described as examples rather than undocumented internal-only submodules.
- Normalized generated `docs/index.md` EOF handling in `scripts/generate-docs.sh` so `make docs-check` does not keep failing on a trailing newline drift in CI.

## [0.2.6] - 2026-04-17

### Changed

- Terraform Registry release artifacts now include the versioned provider manifest and a signed `SHA256SUMS` file so GitHub releases are ready for Registry ingestion.
- GitHub release automation now requires the `GPG_PRIVATE_KEY` and `PASSPHRASE` repository secrets and signs the published checksum file during release creation.
- README release guidance now describes the Registry-compatible release assets and the extra setup needed before the first publish under the `badgerops` namespace.

## [0.2.5] - 2026-04-17

### Changed

- Renamed internal client and translation files so the repository no longer carries `phase*` or `*_spike` implementation artifacts.
- Reworked the release-facing docs to lead with public registry usage and describe local development overrides and filesystem mirror installs without internal-only wording.
- Updated docs generation to export schema through the published `badgerops/unifi` source address instead of relying on `tfplugindocs`' `hashicorp/<name>` default.

## [0.2.4] - 2026-04-15

### Changed

- `unifi_firewall_policy` now requires `allow_return_traffic` to be set explicitly when `action = "ALLOW"` so Terraform catches a controller requirement that previously surfaced only as an API error during apply.
- `unifi_firewall_policy` now rejects `protocol_filter = { type = "NAMED_PROTOCOL", named_protocol = "tcp" }` and similar TCP/UDP variants because current UniFi controller builds only reliably accept `ICMP` for `NAMED_PROTOCOL`.

### Fixed

- Updated firewall policy examples, docs, and acceptance coverage to use the controller-safe `PRESET/TCP_UDP` protocol filter pattern for port-scoped TCP/UDP service rules.
- Documented live-controller firewall quirks around built-in zones, explicit `allow_return_traffic`, protocol filters, and policy ordering/import behavior.

## [0.2.3] - 2026-04-13

### Added

- Generated provider documentation under `docs/`, driven by Terraform schema plus checked-in provider, resource, data source, and import examples.
- `make docs-generate` and `make docs-check` for reproducible documentation generation and validation.
- GitHub Actions docs workflow to detect drift in generated docs, templates, and documentation examples.
- Checked-in docs generation inputs and local enforcement via `templates/index.md.tmpl`, `examples/README.md`, and a `pre-commit` docs drift hook.

## [0.2.2] - 2026-04-13

### Added

- `unifi_wifi_broadcast` data source for looking up WiFi broadcasts by `id` or `name` within a site.

## [0.2.1] - 2026-04-13

### Fixed

- Removed the temporary legacy-provider migration document and updated the repository docs to align with the shared BadgerOps plan and the committed UniFi OpenAPI snapshot as the source of truth.
- Added repo-local pre-commit and CI version-drift checks so README examples, the Terraform example configuration, and local validation wiring stay in sync with the current `CHANGELOG.md` release version.
- Updated Terraform example validation to derive the local mirror version from `CHANGELOG.md` instead of a hardcoded provider version.

## [0.2.0] - 2026-04-13

### Added

- Firewall policy ordering via `unifi_firewall_policy_ordering`, including support for controller ordering before and after system-defined rules.
- ACL rule ordering via `unifi_acl_rule_ordering`.
- Firewall reference data sources: `unifi_vpn_server`, `unifi_site_to_site_vpn_tunnel`, `unifi_dpi_application`, `unifi_dpi_application_category`, and `unifi_country`.
- Read support for `unifi_firewall_policy`, `unifi_dns_policy`, and `unifi_acl_rule` data sources.
- Expanded traffic matching list support for IPv4 and IPv6 address entries in addition to ports.

### Changed

- `unifi_firewall_policy` now models the full nested `source_filter` and `destination_filter` structure used by the current UniFi integration API, including port, network, MAC, IP, IPv6 IID, region, VPN, domain, DPI application, and DPI category selectors.
- Mock Terraform provider tests now run in the default `go test` path instead of being hidden behind `TF_ACC`, substantially increasing normal provider test coverage.

## [0.1.1] - 2026-04-13

### Fixed

- Network create and update requests now use raw JSON over the generated transport so required fields like `isolationEnabled`, `internetAccessEnabled`, `mdnsForwardingEnabled`, `ipv4Configuration`, and `cellularBackupEnabled` are preserved.
- Fixed imported network management under Terraform `dev_overrides`, where apply could fail with `api.request.error` because the generated OpenAPI request type dropped required update payload fields.

## [0.1.0] - 2026-04-12

### Added

- Release automation for internal provider consumption, including GitHub release assets and a Terraform filesystem mirror bundle.
- Cross-platform packaging via `scripts/build-release-artifacts.sh` and `make release-artifacts VERSION=...`.
- README guidance for local `dev_overrides` installs and CI `filesystem_mirror` installs.

### Changed

- Release publishing now derives the version and notes from this changelog and runs when changes land on `master`.

## [0.0.1] - 2026-04-12

### Added

- Initial UniFi provider implementation for the OpenAPI-backed integration API.
- Resources: `unifi_network`, `unifi_wifi_broadcast`, `unifi_firewall_zone`, `unifi_firewall_policy`, `unifi_traffic_matching_list`, `unifi_dns_policy`, `unifi_acl_rule`.
- Data sources: `unifi_site`, `unifi_device`, `unifi_network`, `unifi_firewall_zone`, `unifi_traffic_matching_list`, `unifi_radius_profile`, `unifi_device_tag`, `unifi_wan`, `unifi_switch_stack`, `unifi_mc_lag_domain`, `unifi_lag`.
- Generated OpenAPI client integration and translation boundary.
- Mock-backed and live controller-backed acceptance coverage.
- WiFi `broadcasting_device_filter` support for `DEVICE_TAGS`.
- Nix development shell, Terraform example configuration, and CI validation workflows.
