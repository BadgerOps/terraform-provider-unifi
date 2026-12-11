#!/usr/bin/env bash

set -euo pipefail

mode="fix"
if [[ "${1:-}" == "--check" ]]; then
  mode="check"
elif [[ $# -gt 0 ]]; then
  echo "usage: $0 [--check]" >&2
  exit 1
fi

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${repo_root}"

version="$(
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

if [[ -z "${version}" ]]; then
  echo "unable to determine current release version from CHANGELOG.md" >&2
  exit 1
fi

managed_files=(
  "README.md"
  "examples/basic-site/main.tf"
  "examples/provider/provider.tf"
  "examples/provider/README.md"
)

tmp_dir=""
if [[ "${mode}" == "check" ]]; then
  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "${tmp_dir}"' EXIT

  for file in "${managed_files[@]}"; do
    cp "${file}" "${tmp_dir}/$(echo "${file}" | tr '/' '_')"
  done
fi

python3 - "${version}" <<'PY'
from pathlib import Path
import re
import sys

version = sys.argv[1]


def update_file(path_str: str, patterns: list[tuple[str, str]]) -> None:
    path = Path(path_str)
    text = path.read_bytes().decode("utf-8")
    for pattern, replacement in patterns:
        text = re.sub(pattern, replacement, text)
    path.write_bytes(text.encode("utf-8"))


update_file(
    "README.md",
    [
        (
            r'(source = "badgerops/unifi"\n      version = ")\d+\.\d+\.\d+(")',
            rf"\g<1>{version}\g<2>",
        ),
        (
            r"(go build -o terraform-provider-unifi_v)\d+\.\d+\.\d+( \.)",
            rf"\g<1>{version}\g<2>",
        ),
        (
            r"(make release-artifacts VERSION=)\d+\.\d+\.\d+",
            rf"\g<1>{version}",
        ),
        (
            r"(make sign-release-artifacts VERSION=)\d+\.\d+\.\d+",
            rf"\g<1>{version}",
        ),
    ],
)

example_pattern = [
    (
        r'(source  = "badgerops/unifi"\n      version = ")\d+\.\d+\.\d+(")',
        rf"\g<1>{version}\g<2>",
    ),
]

for example_file in (
    "examples/basic-site/main.tf",
    "examples/provider/provider.tf",
    "examples/provider/README.md",
):
    update_file(example_file, example_pattern)
PY

if [[ "${mode}" == "check" ]]; then
  changed=0
  for file in "${managed_files[@]}"; do
    if ! cmp -s "${tmp_dir}/$(echo "${file}" | tr '/' '_')" "${file}"; then
      changed=1
      break
    fi
  done

  if [[ "${changed}" -eq 1 ]]; then
    echo "version references were updated to ${version}; stage the changes and re-run the commit" >&2
    git diff -- "${managed_files[@]}" >&2
    exit 1
  fi
fi
