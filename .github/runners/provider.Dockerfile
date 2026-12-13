# Runner image for BadgerOps/terraform-provider-unifi CI (label: runners-tfprovider).
# Covers the jobs routed by LINUX_RUNNER: go.yml (test, test-list-resources,
# lint), terraform.yml (validate matrix) and docs.yml (generate).
#
# Go and Terraform are not baked in: the workflows install the exact versions
# with actions/setup-go (go.mod) and hashicorp/setup-terraform (1.5.0, 1.5.7,
# 1.14). The base image already has git, curl, jq, unzip and passwordless sudo.
#
# The COPY/RUN chmod/ENTRYPOINT lines are required by Runners.
ARG BASE_IMAGE=ghcr.io/actions/actions-runner:latest
FROM ${BASE_IMAGE}
USER root
# make         every check step (make check, docs-check, terraform-fmt-check, tflint)
# gcc/libc     cgo for go test/go build (build-essential also provides make)
# python3      scripts/tests unittest step, generate-docs.sh, sync-version.sh
# shellcheck   `make shellcheck` inside `make check`
# zip, xz      used by scripts and actions that pack archives
RUN apt-get update \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
      build-essential python3 shellcheck zip xz-utils \
 && rm -rf /var/lib/apt/lists/*
RUN make --version && gcc --version && python3 --version && shellcheck --version && git --version && unzip -v >/dev/null
COPY entrypoint.sh /usr/local/bin/runners-entrypoint.sh
RUN chmod 0755 /usr/local/bin/runners-entrypoint.sh
USER runner
ENTRYPOINT ["/usr/local/bin/runners-entrypoint.sh"]
