---
page_title: "Running Acceptance Tests"
description: |-
  How to run the protonpass provider acceptance tests against a real
  pass-cli session, with Terraform or OpenTofu.
---

# Running Acceptance Tests

Acceptance tests for the `protonpass` provider run against a real `pass-cli`
session. They create and delete actual Proton Pass resources, so they require
a working internet connection and an authenticated account. Use a dedicated
account: the alias test creates an alias, which counts against the alias
quota.

These tests are **never required** in the public CI. They are intended for
local development and for maintainers who have access to a Proton Pass
account.

## Prerequisites

1. **Terraform >= 1.11 or OpenTofu >= 1.11** — required for write-only
   attribute support.

2. **pass-cli installed and authenticated**:

   ```shell
   pass-cli login
   pass-cli info   # must exit 0
   ```

   See the [pass-cli compatibility guide](pass-cli-compatibility.md) for
   supported versions and installation.

3. **`TF_ACC=1`** — the standard Terraform guard that gates all acceptance
   tests. Without this variable, every acceptance test is silently skipped.

## Running the Tests

```shell
TF_ACC=1 go test -v -timeout 120m -run TestAcc ./...
```

With OpenTofu instead of Terraform:

```shell
TF_ACC=1 \
TF_ACC_TERRAFORM_PATH="$(which tofu)" \
TF_ACC_PROVIDER_HOST=registry.opentofu.org \
go test -v -timeout 120m -run TestAcc ./...
```

To run the tests against several pass-cli releases, each downloaded from
GitHub and checked against its published checksum:

```shell
PASS_CLI_VERSIONS="2.1.2 2.2.4 latest" make testacc-versions
```

## Environment Variables

| Variable | Required | Default | Description |
|---|---|---|---|
| `TF_ACC` | **Yes** | — | Set to any non-empty value to enable acceptance tests. |
| `PROTONPASS_ACC_CLI_PATH` | No | `pass-cli` | Path to the `pass-cli` binary, if not in `PATH`. |
| `PROTONPASS_ACC_VAULT_NAME` | With a PAT | — | Existing vault to create test items in. Personal Access Token sessions cannot create vaults; the vault tests are then skipped or fail. |
| `TF_ACC_TERRAFORM_PATH` | With OpenTofu | — | Path to the `tofu` binary. |
| `TF_ACC_PROVIDER_HOST` | With OpenTofu | `registry.terraform.io` | Set to `registry.opentofu.org`. |
| `PASS_CLI_VERSIONS` | No | `2.1.2 latest` | Releases tested by `make testacc-versions`. |
| `GO_TEST_ARGS` | No | — | Extra `go test` arguments for `make testacc-versions`, e.g. `-run TestAccItem`. |
| `PASS_CLI_CACHE_DIR` | No | `.cache/pass-cli` | Where `make testacc-versions` caches the downloaded releases. |

No secrets or credentials need to be injected as environment variables. The
`pass-cli` session established by `pass-cli login` is used automatically.

## Coverage

The tests exercise every resource and data source through Terraform or
OpenTofu: create, update, import, write-only secrets, trash, and resources
deleted outside Terraform. `protonpass_vault_member` is the exception: it
needs a second Proton account to share a vault with, so it is only covered by
unit tests.

## Test Data and Cleanup

Test resources are named with a `tf-acc-` prefix and a timestamp, and are
deleted when the test ends, whether it passes or fails. If a test is
interrupted (e.g. Ctrl+C), remove leftovers by looking for vaults and items
whose name starts with `tf-acc-`.
