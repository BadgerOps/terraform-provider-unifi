SHELL := /usr/bin/env bash

DOCS_TRACKED_PATHS := docs templates examples/README.md examples/provider examples/resources examples/data-sources
CLIENT_COVERAGE_FLOOR ?= 85.0

.PHONY: fmt check actionlint shellcheck govulncheck go-mod-tidy-check gofmt-check terraform-fmt terraform-fmt-check vet test test-unit client-coverage-check build lint tflint validate-examples openapi-generate openapi-generated-check openapi-check-upstream docs-generate docs-check testacc release-artifacts sign-release-artifacts sync-version check-version-drift

fmt:
	go fmt ./...
	terraform fmt -recursive examples

check: actionlint shellcheck go-mod-tidy-check govulncheck gofmt-check vet test client-coverage-check build openapi-generated-check docs-check terraform-fmt-check check-version-drift

actionlint:
	go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12

shellcheck:
	shellcheck scripts/*.sh

govulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@v1.1.4 ./...

go-mod-tidy-check:
	go mod tidy
	git diff --exit-code -- go.mod go.sum

# Fails when a file needs formatting and when gofmt itself fails: with the old
# `test -z "$$(gofmt -l ...)"` an error (a syntax error, or "argument list too
# long") printed nothing and passed.
gofmt-check:
	@set -o pipefail; unformatted="$$(find . -name '*.go' -not -path './.git/*' -not -path './vendor/*' -not -path './.cache/*' -print0 | xargs -0 gofmt -l)" || { echo "gofmt failed" >&2; exit 1; }; \
	if [ -n "$$unformatted" ]; then echo "needs gofmt:" >&2; echo "$$unformatted" >&2; exit 1; fi

terraform-fmt:
	terraform fmt -recursive examples

terraform-fmt-check:
	terraform fmt -check -recursive examples

vet:
	go vet ./...

test:
	go test ./...

test-unit:
	go test -short ./...

client-coverage-check:
	@set -euo pipefail; \
	profile="$$(mktemp)"; \
	trap 'rm -f "$$profile"' EXIT; \
	go test -coverprofile="$$profile" ./internal/client; \
	total="$$(go tool cover -func="$$profile" | awk '/^total:/ {gsub(/%/, "", $$3); print $$3}')"; \
	echo "internal/client statement coverage: $${total}% (floor: $(CLIENT_COVERAGE_FLOOR)%)"; \
	awk -v total="$$total" -v floor="$(CLIENT_COVERAGE_FLOOR)" 'BEGIN { exit (total + 0 < floor + 0) ? 1 : 0 }' || { \
		echo "ERROR: internal/client coverage $${total}% is below floor $(CLIENT_COVERAGE_FLOOR)%" >&2; \
		exit 1; \
	}

build:
	go build ./...

lint:
	golangci-lint run ./...

tflint:
	tflint --chdir=examples/basic-site

validate-examples:
	./scripts/validate-examples.sh

openapi-generate:
	./scripts/generate-openapi.sh

openapi-generated-check:
	./scripts/generate-openapi.sh
	git diff --exit-code -- internal/openapi/generated

openapi-check-upstream:
	./scripts/check-openapi-upstream.sh

docs-generate:
	./scripts/generate-docs.sh

docs-check:
	./scripts/generate-docs.sh
	git diff --exit-code -- $(DOCS_TRACKED_PATHS)

sync-version:
	./scripts/sync-version.sh

check-version-drift:
	./scripts/sync-version.sh --check

testacc:
	./scripts/testacc.sh

release-artifacts:
	@test -n "$(VERSION)" || (echo "VERSION is required, for example: make release-artifacts VERSION=0.1.0" >&2; exit 1)
	./scripts/build-release-artifacts.sh "$(VERSION)"

sign-release-artifacts:
	@test -n "$(VERSION)" || (echo "VERSION is required, for example: make sign-release-artifacts VERSION=0.1.0" >&2; exit 1)
	./scripts/sign-release-artifacts.sh "$(VERSION)"
