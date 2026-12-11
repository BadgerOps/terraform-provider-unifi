# terraform-provider-unifi

Terraform provider for UniFi Network site configuration via the official Integration API (API key auth).

**Using the provider?** Start here:

- [Terraform Registry docs](https://registry.terraform.io/providers/BadgerOps/unifi/latest/docs)
- [Getting started](https://registry.terraform.io/providers/BadgerOps/unifi/latest/docs/guides/getting-started)
- [Compared to legacy UniFi providers](https://registry.terraform.io/providers/BadgerOps/unifi/latest/docs/guides/vs-legacy-providers)
- [Zone-based firewall](https://registry.terraform.io/providers/BadgerOps/unifi/latest/docs/guides/zone-based-firewall)
- End-to-end example: [`examples/basic-site`](./examples/basic-site)

**Pull requests are welcome.** Docs fixes, examples, bug reports with repros, and focused resource improvements all help — see [CONTRIBUTING.md](./CONTRIBUTING.md). If you are unsure whether an idea fits, open an issue first and we will help scope it.

```hcl
terraform {
  required_providers {
    unifi = {
      source  = "badgerops/unifi"
      version = "~> 0.5"
    }
  }
}

provider "unifi" {
  api_url = var.api_url
  api_key = var.api_key
}
```

This repository tracks the committed UniFi Network OpenAPI snapshot and targets the OpenAPI-backed integration endpoints shipped by current UniFi Network releases. It intentionally focuses on durable configuration workflows instead of the older private controller API and operational actions.

This repository is the source for the `badgerops/unifi` Terraform provider. It is not intended to be consumed as a Terraform module package. If BadgerOps publishes reusable Terraform modules built on top of this provider, they should live in separate repositories named with the standard module pattern `terraform-<provider>-<name>`.

## Current scope

- Provider: `badgerops/unifi`
- Data sources:
  - `unifi_site`
  - `unifi_port_forward`
  - `unifi_device`
  - `unifi_network`
  - `unifi_wifi_broadcast`
  - `unifi_firewall_zone`
  - `unifi_firewall_policy`
  - `unifi_traffic_matching_list`
  - `unifi_dns_policy`
  - `unifi_acl_rule`
  - `unifi_vpn_server`
  - `unifi_site_to_site_vpn_tunnel`
  - `unifi_dpi_application`
  - `unifi_dpi_application_category`
  - `unifi_country`
  - `unifi_radius_profile`
  - `unifi_device_tag`
  - `unifi_wan`
  - `unifi_switch_stack`
  - `unifi_mc_lag_domain`
  - `unifi_lag`
- Resources:
  - `unifi_network`
  - `unifi_wifi_broadcast`
  - `unifi_firewall_zone`
  - `unifi_firewall_policy`
  - `unifi_firewall_policy_ordering`
  - `unifi_dhcp_reservation`
  - `unifi_port_forward`
  - `unifi_setting_ips_suppression`
  - `unifi_setting_remote_syslog`
  - `unifi_setting_ntp`
  - `unifi_wan_sla`
  - `unifi_setting_snmp`
  - `unifi_setting_device_management`
  - `unifi_device_port_override`
  - `unifi_device_management_network`
  - `unifi_traffic_matching_list`
  - `unifi_dns_policy`
  - `unifi_acl_rule`
  - `unifi_acl_rule_ordering`

The implementation focuses on the common documented fields for those resources and keeps DTO mapping explicit rather than exposing raw JSON passthrough. Firewall policy ordering and ACL rule ordering are managed through dedicated resources because the controller exposes separate ordering endpoints and treats the per-object `index` as read-only state. `unifi_radius_profile`, `unifi_device_tag`, `unifi_wan`, `unifi_switch_stack`, `unifi_mc_lag_domain`, and `unifi_lag` are data sources because the current shipped integration API only exposes read-only endpoints for them.

Most resources and data sources use the official **Integration OpenAPI** (`/integration`). Where UniFi Network `10.6.109` does not expose a capability in the committed integration OpenAPI snapshot, the provider uses two additional controller API layers:

- **Legacy local Network API (v1)**: `unifi_dhcp_reservation`, `unifi_port_forward` (resource and data source), `unifi_setting_ips_suppression`, `unifi_setting_remote_syslog`, `unifi_setting_ntp`, `unifi_setting_snmp`, `unifi_setting_device_management`, `unifi_device_management_network`, and `unifi_device_port_override`. For DHCP reservations on adopted UniFi devices, the provider bootstraps the missing configured-client record before applying the reservation. See the [port forwarding example](examples/resources/unifi_port_forward/resource.tf).
- **Network v2 API**: `unifi_wan_sla` (`/v2/api/site/<site>/wan-slas`), derived from the legacy API base URL.

For package boundaries, API layer selection, and URL normalization details, see [`ARCHITECTURE.md`](./ARCHITECTURE.md).

## Firewall Prerequisite

Zone-based firewall support must be enabled manually in the UniFi Network UI before Terraform can manage:

- `unifi_firewall_zone`
- `unifi_firewall_policy`
- `unifi_firewall_policy_ordering`

If zone-based firewall is not enabled on the target site, the controller returns `api.firewall.zone-based-firewall-not-configured` and the firewall resources/data sources in this provider will not work for that site.

## Known UniFi Firewall Quirks

Current UniFi controller builds have a few behaviors worth planning around:

- Treat the system `Internal` zone as read-only. Moving networks by `zone_id` works, but explicit updates to built-in zone membership may be rejected by the controller.
- Set `allow_return_traffic` explicitly on every `ALLOW` firewall policy. Some controller builds reject filtered `ALLOW` rules when this field is omitted, even if the intended value is `false`.
- `protocol_filter = { type = "NAMED_PROTOCOL" }` is currently only reliable for `ICMP`. For TCP or UDP service policies, prefer `protocol_filter = { type = "PRESET", preset_name = "TCP_UDP" }` combined with a nested destination `port_filter`.
- `unifi_firewall_policy_ordering` can manage an existing zone pair correctly, but some controllers appear more reliable when ordering is imported or aligned after policy creation instead of being created first from a blank state.
- Legacy user-defined firewall policies created outside Terraform may be difficult to import if the controller list endpoints do not expose stable policy IDs.

## OpenAPI Snapshot

The repo includes a committed OpenAPI snapshot under [`internal/openapi/spec`](./internal/openapi/spec) and a generated client/model package under [`internal/openapi/generated`](./internal/openapi/generated).

Current codegen status:

- pinned generator: `oapi-codegen` `v2.6.0`
- committed snapshot: UniFi Network API `10.6.109`
- committed generation scope: full snapshot
- generation inputs:
  - [`internal/openapi/oapi-codegen.yaml`](./internal/openapi/oapi-codegen.yaml)
  - [`internal/openapi/overlay.yaml`](./internal/openapi/overlay.yaml)

Because upstream `oapi-codegen` still does not claim full OpenAPI `3.1` support, the repo keeps the upstream snapshot untouched and applies an OpenAPI Overlay at generation time to downgrade the declared document version to `3.0.3`. [`internal/client`](./internal/client) consumes [`internal/openapi/generated`](./internal/openapi/generated) directly and maps between generated DTOs and handwritten client types via `transcode` in [`internal/client/openapi_helpers.go`](./internal/client/openapi_helpers.go); `internal/provider` depends only on `internal/client`.

To keep the provider aligned with upstream controller releases, the repository also includes a weekly upstream snapshot check. That workflow watches the official UniFi APT feed for new stable package versions and opens or updates a GitHub issue when the committed snapshot likely needs to be refreshed. If Ubiquiti ships the integration OpenAPI document directly in the package, the same check also compares the packaged snapshot contents against the committed manifest.

## Generated Docs

Schema-driven provider docs are generated into [`docs`](./docs) with `tfplugindocs`.

Generation inputs come from:

- Terraform schema definitions in [`internal/provider`](./internal/provider)
- provider/resource/data source examples under [`examples/provider`](./examples/provider), [`examples/resources`](./examples/resources), and [`examples/data-sources`](./examples/data-sources)
- resource import examples under [`examples/resources`](./examples/resources)
- provider landing-page template under [`templates/index.md.tmpl`](./templates/index.md.tmpl)
- Registry guides under [`templates/guides`](./templates/guides)

The checked-in example contract is documented in [`examples/README.md`](./examples/README.md). Each provider object should have a minimal public-facing example that shows the intended Terraform workflow, not an internal test fixture.

The example directories under [`examples`](./examples) exist to drive generated provider documentation and to provide operator reference configurations. They are examples inside the provider repository, not versioned module entrypoints for Registry consumption.

Generation workflow:

1. Update the schema implementation in [`internal/provider`](./internal/provider).
2. Add or update the matching example files in [`examples`](./examples).
3. Run `make docs-generate` to regenerate `docs/`.
4. Run `make docs-check` to confirm there is no drift in generated docs, templates, or documentation example inputs.
5. Commit both the code changes and the generated markdown.

Useful commands:

```bash
make docs-generate
make docs-check
make openapi-check-upstream
```

Enforcement:

- CI runs `make docs-check` on pull requests and on pushes to the default branch
- [`.pre-commit-config.yaml`](./.pre-commit-config.yaml) can run the same docs check locally before commit

## Install From The Registry

Released versions are published under `badgerops/unifi` and can be installed directly from the Terraform Registry.

```hcl
terraform {
  required_providers {
    unifi = {
      source = "badgerops/unifi"
      version = "0.7.0"
    }
  }
}

provider "unifi" {
  api_url        = var.api_url
  api_key        = var.api_key
  allow_insecure = var.allow_insecure
}
```

## Test Release Candidates

Release candidates are opt-in versions such as `0.6.0-rc.1`. Install them with an exact constraint (`version = "= 0.6.0-rc.1"`); normal stable version ranges do not select RCs. See the [RC testing guide](./docs/guides/release-candidates.md) for installation, validation, reporting results, and moving back to stable. These version numbers are examples.

Maintainers: see [publishing and promoting releases](./.github/RELEASING.md).

## Local Development Overrides

For local development, use a Terraform CLI development override that points at a directory containing a locally built provider binary:

```hcl
# ~/.terraformrc or $TF_CLI_CONFIG_FILE
provider_installation {
  dev_overrides {
    "badgerops/unifi" = "/absolute/path/to/terraform-provider-unifi"
  }
  direct {}
}
```

Then build the binary in the repo root:

```bash
go build -o terraform-provider-unifi_v0.7.0 .
```

## Filesystem Mirror Installs

Each GitHub release includes:

- platform archives named `terraform-provider-unifi_<version>_<os>_<arch>.zip`
- a Registry manifest asset named `terraform-provider-unifi_<version>_manifest.json`
- `terraform-provider-unifi_<version>_SHA256SUMS` plus the detached signature file `terraform-provider-unifi_<version>_SHA256SUMS.sig`
- a `terraform-provider-unifi_<version>_terraform-mirror.tar.gz` bundle for air-gapped or mirrored Terraform installs

The manually dispatched release workflow accepts an RC version or promotes a published RC to stable. It runs the shared CI checks, reads notes from `[Unreleased]` at the selected source commit, builds the cross-platform archives, packages the filesystem mirror bundle, and signs the checksum file for Terraform Registry ingestion. Merging to `master` does not publish a release.

Before the first Registry publish under the `badgerops` namespace:

- add an ASCII-armored public GPG key in the Terraform Registry signing key settings for `badgerops`
- configure the `GPG_PRIVATE_KEY` and `PASSPHRASE` repository secrets in GitHub Actions

Extract that mirror bundle and point Terraform at it:

```hcl
# terraform.rc
provider_installation {
  filesystem_mirror {
    path    = "/opt/terraform/providers"
    include = ["badgerops/unifi"]
  }
  direct {
    exclude = ["badgerops/unifi"]
  }
}
```

Then in CI:

```bash
export TF_CLI_CONFIG_FILE="$PWD/terraform.rc"
terraform init
terraform plan
```

The filesystem mirror bundle uses Terraform's packed layout: `registry.terraform.io/badgerops/unifi/terraform-provider-unifi_<version>_<os>_<arch>.zip`. Set the mirror path to the extracted `terraform-mirror` directory.

## Imports

Resources that belong to a site use composite import IDs:

- `unifi_network`: `<site_id>/<network_id>`
- `unifi_wifi_broadcast`: `<site_id>/<wifi_broadcast_id>`
- `unifi_firewall_zone`: `<site_id>/<firewall_zone_id>`
- `unifi_firewall_policy`: `<site_id>/<firewall_policy_id>`
- `unifi_firewall_policy_ordering`: `<site_id>/<source_zone_id>/<destination_zone_id>`
- `unifi_traffic_matching_list`: `<site_id>/<traffic_matching_list_id>`
- `unifi_dns_policy`: `<site_id>/<dns_policy_id>`
- `unifi_acl_rule`: `<site_id>/<acl_rule_id>`
- `unifi_acl_rule_ordering`: `<site_id>`

## Development

If you use Nix, enter the pinned development shell with:

```bash
nix develop
```

The provider supports HashiCorp Terraform `>= 1.5.0`. CI validates the minimum supported release (`1.5.0`) and the maintained release (`1.5.7`). The Nix development shell provides HashiCorp Terraform `1.5.7` (matching `.terraform-version`), Python 3, Go, ShellCheck, and the other local check tools out of the box, with OpenTofu also available as `tofu`. Outside Nix, you can install Terraform `1.5.7` directly or via `tfenv` using `.terraform-version`.

For fast offline checks without a Terraform binary installed, run `make test-unit` (`go test -short ./...`), which runs pure Go tests and skips Terraform CLI tests. Both `make test` and `make testacc` resolve `TF_ACC_TERRAFORM_PATH` automatically when unset by searching `PATH` first (verifying HashiCorp `Terraform v`, including the Nix dev shell and `tfenv` shims) and falling back to `/usr/bin/terraform`; set `TF_ACC_TERRAFORM_PATH` explicitly to override the binary path.

If you use `direnv`, the flake also provides `direnv` in the dev shell. A simple local setup is:

```bash
# .envrc
use flake

export TF_ACC=1
export UNIFI_API_URL=https://unifi.example.com
export UNIFI_API_KEY=replace-me
export UNIFI_ALLOW_INSECURE=false
export UNIFI_TEST_SITE_NAME=Terraform Acceptance
export UNIFI_TEST_NAME_PREFIX=acctest-
```

Then run:

```bash
direnv allow
```

`make testacc` will use `.envrc` when `direnv` is available and will use the `terraform` binary from `PATH` (falling back to `/usr/bin/terraform`) unless `TF_ACC_TERRAFORM_PATH` is explicitly set.

Useful local commands:

```bash
make fmt
make test-unit
make test
make build
make check
make sync-version
make check-version-drift
make docs-generate
make docs-check
make release-artifacts VERSION=0.7.0
make sign-release-artifacts VERSION=0.7.0
make terraform-fmt-check
make openapi-generate
make testacc
```

`make check` mirrors the required repository checks: workflow and shell linting, module and generated-code drift, vulnerability scanning, formatting, vetting, unit tests, builds, documentation generation, Terraform formatting, and release-version consistency. Terraform/TFLint example validation runs separately in CI across the supported Terraform versions.

If you use `pre-commit`, install the repo hooks with:

```bash
pre-commit install
```

The version-drift hook derives the current release from [`CHANGELOG.md`](./CHANGELOG.md) and updates checked-in references before the commit is finalized.

The [`examples/basic-site`](./examples/basic-site) configuration exercises the provider source address used by the final registry namespace and is validated in CI via a Terraform development override.

### Pull Requests

Every pull request must update [`CHANGELOG.md`](./CHANGELOG.md).

- Add changes under `[Unreleased]`; maintainers choose versions when publishing candidates.
- Update the stable version heading and references in a housekeeping PR after stable promotion.
- Add a concise summary of the user-visible changes shipped by the PR.

## Live Acceptance Tests

The repo also includes live controller-backed acceptance tests under `internal/provider`. These are separate from the mock-backed provider tests and only run when `TF_ACC=1` is set.

Recommended local setup:

```bash
cp .env.example .env.testacc
make testacc
```

If you already use `.env` for another tool such as Docker Compose, keep acceptance settings in a separate file or in `.envrc`.

Required environment variables:

- `UNIFI_API_URL`
- `UNIFI_API_KEY`
- exactly one of `UNIFI_TEST_SITE_ID` or `UNIFI_TEST_SITE_NAME`

Optional environment variables:

- `UNIFI_ALLOW_INSECURE`
- `UNIFI_TEST_NAME_PREFIX`
- `UNIFI_TEST_WIFI_PASSPHRASE`
- `UNIFI_TEST_ENABLE_ZONE_FIREWALL`

Use a dedicated disposable UniFi site for these tests. The live suite creates and destroys real resources.

The weekly `Live Acceptance` workflow uses the protected `acceptance` environment. Configure `UNIFI_API_URL`, `UNIFI_API_KEY`, and optionally `UNIFI_TEST_WIFI_PASSPHRASE` as environment secrets. Configure exactly one of `UNIFI_TEST_SITE_ID` or `UNIFI_TEST_SITE_NAME` as an environment variable; the optional firewall and port-forward variables follow the names above. Do not point this workflow at a production site.

To verify legacy port-forward writes separately, set `UNIFI_TEST_PORT_FORWARD_IP` to an internal IPv4 address on that disposable site and run `TF_ACC=1 go test ./internal/provider -run '^TestAccLiveResourcePortForward$' -v`. This test creates disabled rules, exercises single ports, ranges, comma lists, update, data-source lookup, import, and destroy. Mock tests alone do not verify controller write semantics.

Live test behavior:

- core coverage always runs: `unifi_site`, `unifi_network`, `unifi_traffic_matching_list`, `unifi_dns_policy`, `unifi_acl_rule`
- switch inventory coverage runs when the target site has at least one adopted device with the `switching` feature
- WiFi broadcast coverage is skipped unless `UNIFI_TEST_WIFI_PASSPHRASE` is set; when enabled it also exercises `broadcasting_device_filter` with `DEVICE_TAGS`
- zone firewall coverage is skipped unless `UNIFI_TEST_ENABLE_ZONE_FIREWALL=1` is set
- inventory-backed data sources such as `unifi_wan`, `unifi_radius_profile`, `unifi_device_tag`, `unifi_switch_stack`, `unifi_mc_lag_domain`, and `unifi_lag` skip when the target site has no matching objects
