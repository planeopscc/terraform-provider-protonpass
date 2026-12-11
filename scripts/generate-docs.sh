#!/usr/bin/env bash
# Copyright (c) PlaneOpsCc
# SPDX-License-Identifier: MPL-2.0
#
# Formats the examples and generates the docs with Terraform, or with OpenTofu
# when Terraform is not installed. Run from tools/ by `make generate`.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TFPLUGINDOCS=(go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate --provider-dir "$ROOT" -provider-name protonpass)

if command -v terraform >/dev/null 2>&1; then
	terraform fmt -recursive "$ROOT/examples/"
	(cd "$ROOT/tools" && "${TFPLUGINDOCS[@]}")
	exit 0
fi

command -v tofu >/dev/null 2>&1 || { echo "error: neither terraform nor tofu found" >&2; exit 1; }
tofu fmt -recursive "$ROOT/examples/"

# tfplugindocs needs Terraform to read the schema; export it with OpenTofu.
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
(cd "$ROOT" && go build -o "$work/terraform-provider-protonpass" .)
cat >"$work/tofurc" <<EOF
provider_installation {
  dev_overrides { "registry.opentofu.org/planeopscc/protonpass" = "$work" }
  direct {}
}
EOF
cat >"$work/main.tf" <<'EOF'
terraform {
  required_providers {
    protonpass = { source = "planeopscc/protonpass" }
  }
}
EOF
(cd "$work" && TF_CLI_CONFIG_FILE="$work/tofurc" tofu providers schema -json >"$work/schema.json" 2>/dev/null)
# tfplugindocs looks the schema up by provider short name.
sed -i.bak 's#"registry.opentofu.org/planeopscc/protonpass"#"protonpass"#' "$work/schema.json"
(cd "$ROOT/tools" && "${TFPLUGINDOCS[@]}" --providers-schema "$work/schema.json")
