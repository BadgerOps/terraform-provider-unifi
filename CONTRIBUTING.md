# Contributing to terraform-provider-unifi

Thank you for helping improve the UniFi Terraform provider. Bug reports, focused fixes, documentation improvements, and new provider capabilities are welcome.

## Before you start

- Search the existing issues and pull requests before opening a duplicate.
- Open an issue before starting a large feature or a change to public resource behavior.
- Report suspected vulnerabilities through [GitHub private vulnerability reporting](https://github.com/BadgerOps/terraform-provider-unifi/security/advisories/new), not a public issue.

## Development setup

The preferred environment is the pinned Nix development shell (which includes Go, HashiCorp Terraform `1.5.7`, Python 3, ShellCheck, and the other local check tools):

```bash
nix develop
```

Without Nix, install the Go version declared in `go.mod`, Terraform `1.5.7` (matching `.terraform-version`, optional if you only run `make test-unit`), GNU Make, TFLint, `golangci-lint`, `shellcheck`, and `python3`. The commands used by CI are exposed through the `Makefile`.

Create a topic branch in your fork, keep the change focused, and avoid unrelated formatting or generated-file churn.

## Adding a resource or data source

Before writing code, read [`ARCHITECTURE.md`](./ARCHITECTURE.md) to understand the package boundaries (`internal/openapi/generated`, `internal/client`, `internal/provider`) and how to pick the right controller API layer.

### 1. Choose the API layer and implement client methods

- Prefer the **Integration OpenAPI** layer (`c.apiClient` + `transcode` in `internal/client/openapi_helpers.go`) whenever the committed OpenAPI snapshot exposes the endpoint.
- Fall back to the **legacy v1** (`c.doLegacyRequest` in `internal/client/legacy.go`) or **Network v2** (`c.doV2Request` in `internal/client/wan_slas.go`) layer only when the committed integration snapshot does not support the capability.
- Keep `internal/openapi/generated` imports inside `internal/client/`; expose handwritten Go structs and methods to `internal/provider/`.
- Add unit tests in `internal/client/` using `httptest.NewServer` to verify request paths, payloads, error handling, and response decoding.

### 2. Implement the Terraform schema and CRUD / Read logic

- Add `internal/provider/resource_<name>.go` (for resources) or `internal/provider/data_source_<name>.go` (for data sources).
- **Enforced invariant — `site_id` must use `RequiresReplace`**: Every registered resource addresses controller objects through `site_id` and must define `site_id` as a `schema.StringAttribute` with `stringplanmodifier.RequiresReplace()` in `PlanModifiers`. This is enforced automatically by `TestResourceSiteIDRequiresReplace` in [`internal/provider/site_id_requires_replace_test.go`](./internal/provider/site_id_requires_replace_test.go).
- Implement `ImportState` for resources when practical, using the composite import ID convention (`<site_id>/<object_id>` or `<site_id>` for site singletons).
- Add mock-backed Terraform Plugin Testing coverage in `internal/provider/` (and live acceptance coverage when appropriate).

### 3. Register the constructor in `provider.go`

- Add the new resource constructor to `Resources` or the new data source constructor to `DataSources` in [`internal/provider/provider.go`](./internal/provider/provider.go).
- Update the `Current scope` list in [`README.md`](./README.md) when adding a new resource or data source.

### 4. Add examples and regenerate documentation

Follow the checked-in example conventions in [`examples/README.md`](./examples/README.md):

- Provider example: `examples/provider/provider.tf`
- Resource example: `examples/resources/<full_name>/resource.tf` (for example `examples/resources/unifi_wan_sla/resource.tf`)
- Resource import example: `examples/resources/<full_name>/import.sh`
- Data source example: `examples/data-sources/<full_name>/data-source.tf`

Then regenerate the `tfplugindocs` output and verify there is no drift:

```bash
make docs-generate
make docs-check
```

Commit both the example files and the generated markdown under `docs/`.

### 5. Run the full verification suite

Run `make check` before opening a pull request:

```bash
make check
```

`make check` (defined in [`Makefile`](./Makefile)) runs `actionlint`, `shellcheck`, `go-mod-tidy-check`, `govulncheck`, `gofmt-check`, `vet`, `test` (including `TestResourceSiteIDRequiresReplace`), `build`, `openapi-generated-check`, `docs-check`, `terraform-fmt-check`, and `check-version-drift`.

### Resource-authoring checklist

- [ ] Client methods and unit tests added in `internal/client/` using the appropriate API layer (`ARCHITECTURE.md`).
- [ ] Resource or data source implemented in `internal/provider/`, with `stringplanmodifier.RequiresReplace()` on `site_id` for resources (`internal/provider/site_id_requires_replace_test.go`).
- [ ] Constructor registered in `Resources` or `DataSources` in `internal/provider/provider.go`.
- [ ] Mock-backed tests added in `internal/provider/`.
- [ ] Examples added under `examples/resources/<full_name>/` or `examples/data-sources/<full_name>/` (`examples/README.md`).
- [ ] `make docs-generate` run and generated files under `docs/` committed.
- [ ] `README.md` (`Current scope`) and `CHANGELOG.md` (`## [Unreleased]`) updated.
- [ ] `make check` passes cleanly.

## Changelog and versions

Add user-visible changes to the appropriate section under `## [Unreleased]` in `CHANGELOG.md`.

Do not create a versioned changelog heading, bump provider versions, or modify release metadata in an ordinary contribution. Maintainers prepare version changes in a dedicated release pull request.

## Tests and checks

For fast offline feedback without a Terraform binary installed, run pure Go unit tests:

```bash
make test-unit
```

`make test-unit` runs `go test -short ./...`, executing pure Go tests across all packages and skipping Terraform CLI-backed provider tests.

To run the full test suite (including mock-controller Terraform CLI tests), ensure HashiCorp Terraform is installed and run `make test`. Test discovery resolves `TF_ACC_TERRAFORM_PATH` automatically when unset by searching `PATH` first (verifying HashiCorp `Terraform v`, including the Nix dev shell and `tfenv` shims) and falling back to `/usr/bin/terraform`. Set `TF_ACC_TERRAFORM_PATH=/path/to/terraform` to override discovery explicitly.

Run the checks relevant to your change. The usual local set is:

```bash
make gofmt-check
make check-version-drift
make vet
make test-unit
make test
make build
make lint
make terraform-fmt-check
make tflint
make docs-check
```

Add or update tests for behavior changes. Provider schema changes should include Terraform-level coverage where practical, not only helper-unit tests.

### Generated code and documentation

- Update provider examples when public configuration changes.
- Run `make docs-generate` and commit the resulting documentation.
- Change the OpenAPI snapshot or generated client only through the documented workflow in `internal/openapi/README.md`.
- Do not edit generated files by hand.

### Live acceptance tests

Live tests modify a real UniFi controller and run only with `TF_ACC=1`. Use an isolated test site and credentials that cannot affect production networks. See `.env.example` and run:

```bash
make testacc
```

Live credentials, API keys, controller URLs, state files, and unredacted debug logs must never be committed or pasted into an issue or pull request.

## Pull requests

A pull request should:

- Explain the user-visible problem and the chosen solution.
- Link related issues.
- Include tests and generated documentation when applicable.
- Update `CHANGELOG.md` under `Unreleased` for user-visible changes.
- Call out breaking changes, state migrations, imports, or controller-version assumptions.
- Pass all required GitHub Actions checks.
- Respond to review comments and resolve conversations before merge.

Maintainers may ask for a smaller scope when a pull request combines independent changes. By contributing, you agree that your contribution is provided under this repository's MIT license.
