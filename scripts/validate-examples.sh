#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROVIDER_HOST="registry.terraform.io"
PROVIDER_NAMESPACE="badgerops"
PROVIDER_NAME="unifi"

cd "${ROOT_DIR}"

if [[ -z "${PROVIDER_VERSION:-}" ]]; then
  PROVIDER_VERSION="$(
    awk '
      /^## \[[0-9]+\.[0-9]+\.[0-9]+\]/ {
        version = $0
        sub(/^## \[/, "", version)
        sub(/\].*$/, "", version)
        print version
        exit
      }
    ' CHANGELOG.md
  )"
fi

if [[ -z "${PROVIDER_VERSION}" ]]; then
  echo "unable to determine provider version from CHANGELOG.md" >&2
  exit 1
fi

if command -v terraform >/dev/null 2>&1 && terraform version 2>/dev/null | grep -q '^Terraform v'; then
  :
elif [[ -x /usr/bin/terraform ]] && /usr/bin/terraform version 2>/dev/null | grep -q '^Terraform v'; then
  export PATH="/usr/bin:${PATH}"
else
  echo "HashiCorp Terraform CLI not found in PATH or /usr/bin/terraform" >&2
  exit 1
fi

tmp_root="$(mktemp -d "${TMPDIR:-/tmp}/unifi-validate-examples.XXXXXX")"
trap 'rm -rf "${tmp_root}"' EXIT

if [[ -z "${TF_CLI_CONFIG_FILE:-}" || ! -r "${TF_CLI_CONFIG_FILE}" ]]; then
  target_os="$(go env GOOS)"
  target_arch="$(go env GOARCH)"
  mirror_dir="${tmp_root}/mirror/${PROVIDER_HOST}/${PROVIDER_NAMESPACE}/${PROVIDER_NAME}/${PROVIDER_VERSION}/${target_os}_${target_arch}"
  terraformrc_file="${tmp_root}/terraformrc"

  mkdir -p "${mirror_dir}"
  go build -o "${mirror_dir}/terraform-provider-${PROVIDER_NAME}_v${PROVIDER_VERSION}" .

  cat > "${terraformrc_file}" <<EOF
provider_installation {
  filesystem_mirror {
    path    = "${tmp_root}/mirror"
    include = ["${PROVIDER_NAMESPACE}/${PROVIDER_NAME}"]
  }
  direct {
    exclude = ["${PROVIDER_NAMESPACE}/${PROVIDER_NAME}"]
  }
}
EOF

  export TF_CLI_CONFIG_FILE="${terraformrc_file}"
fi

example_dirs=()
while IFS= read -r dir; do
  example_dirs+=("${dir}")
done < <(find "${ROOT_DIR}/examples" -type f -name '*.tf' -print | sed 's|/[^/]*$||' | sort -u)

if [[ "${#example_dirs[@]}" -eq 0 ]]; then
  echo "no example directories containing .tf files found under examples/" >&2
  exit 1
fi

failed=0
validated=0

for dir in "${example_dirs[@]}"; do
  rel_dir="${dir#"${ROOT_DIR}/"}"
  work_dir="$(mktemp -d "${tmp_root}/example.XXXXXX")"

  cp -R "${dir}/." "${work_dir}/"
  rm -rf "${work_dir}/.terraform" "${work_dir}/.terraform.lock.hcl"

  if ! grep -Eq '^[[:space:]]*required_providers[[:space:]]*\{' "${work_dir}"/*.tf; then
    cat > "${work_dir}/versions.tf" <<EOF
terraform {
  required_providers {
    ${PROVIDER_NAME} = {
      source  = "${PROVIDER_NAMESPACE}/${PROVIDER_NAME}"
      version = "${PROVIDER_VERSION}"
    }
  }
}
EOF
  fi

  echo "Validating ${rel_dir}..."
  if ! terraform -chdir="${work_dir}" init -backend=false -input=false >/dev/null; then
    echo "FAIL (init): ${rel_dir}" >&2
    failed=$((failed + 1))
    continue
  fi

  if ! terraform -chdir="${work_dir}" validate; then
    echo "FAIL (validate): ${rel_dir}" >&2
    failed=$((failed + 1))
    continue
  fi

  validated=$((validated + 1))
done

if [[ "${failed}" -gt 0 ]]; then
  echo "Example validation failed: ${failed} failed, ${validated} passed." >&2
  exit 1
fi

echo "Validated ${validated} example directories successfully."
