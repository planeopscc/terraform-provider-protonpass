---
page_title: "pass-cli Compatibility"
description: |-
  Supported versions of pass-cli for use with the protonpass provider,
  plus authentication options for CI/CD.
---

# pass-cli Compatibility

The `protonpass` provider delegates all Proton Pass operations to the
`pass-cli` binary. This guide documents which versions are supported and
how to authenticate in CI environments.

## Version Matrix

| Version | Status | Notes |
|---|---|---|
| **v2.1.2 – v2.8.1** | Supported, tested | Every release published on GitHub in this range was exercised against a live account |
| **v2.6.x** | Supported, untested | Tagged upstream, but no binary is published on GitHub; v2.5.1 and v2.7.0 behave the same for this provider |
| **older than v2.1.2** | Not supported | Rejected by the provider; not published on GitHub, cannot be tested |

The provider reads the installed version with `pass-cli --version` and
fails with a clear error below v2.1.2. It checks the session with
`pass-cli info` (`pass-cli test` was removed in v2.2.4).

To check your installed version:

```shell
pass-cli --version
```

To install or upgrade, download the binary for your platform from the
[pass-cli releases](https://github.com/protonpass/pass-cli/releases) or
follow the [pass-cli documentation](https://protonpass.github.io/pass-cli/).

## Verifying Your Session

The provider runs a health check at the start of each Terraform
operation and considers the session valid if the command exits with
code 0. To verify your session manually:

```shell
pass-cli info
```

A non-zero exit code indicates that no session is active.

## Authentication in CI/CD

### Interactive Session

For local development, authenticate once with:

```shell
pass-cli login
pass-cli info
```

`pass-cli login` opens a web login by default. The session is stored
locally and reused by subsequent `pass-cli` calls.

### Personal Access Token

For CI/CD pipelines, use a Personal Access Token (PAT) to avoid the
interactive login. Create one from an authenticated session and grant it
access to the vaults Terraform manages:

```shell
pass-cli personal-access-token create --name=terraform-ci --expiration=1m
pass-cli personal-access-token access grant \
  --personal-access-token-name=terraform-ci \
  --vault-name="<vault>" --role=manager
```

Then log in with it in the pipeline:

```shell
pass-cli login --pat "$PROTON_PASS_PERSONAL_ACCESS_TOKEN"
pass-cli info
```

> Do not hardcode the token value. Inject it via your CI secret store
> (GitHub Actions secrets, HashiCorp Vault, AWS Secrets Manager, etc.).

A PAT session has limitations to keep in mind:

- it cannot create vaults, so `protonpass_vault` resources need a regular
  session;
- it only sees the vaults it was granted, and it sees them under its own
  share ID, which differs from the share ID the vault owner sees. Look the
  vault up with the `protonpass_vault` data source, by `name` or `vault_id`,
  rather than hardcoding a share ID copied from another session. Resources
  already in state get the share ID of the current session on refresh.

## Environment Variables Reference

The `protonpass` Terraform provider itself reads none of these variables.
They are consumed by `pass-cli` during session setup, before Terraform
runs.

| Variable | Purpose | Versions |
|---|---|---|
| `PROTON_PASS_PERSONAL_ACCESS_TOKEN` | Personal Access Token | v2.1.2+ |
| `PROTON_PASS_EXTRA_PASSWORD`, `PROTON_PASS_EXTRA_PASSWORD_FILE` | Pass-specific extra password | v2.1.2+ |
| `PROTON_PASS_USERNAME`, `PROTON_PASS_PASSWORD`, `PROTON_PASS_TOTP` (and their `_FILE` variants) | Credential login | v2.1.2 – v2.4.2 only: credential login was removed in v2.5.0 |

> **Security note**: never commit a token or password to source control.
> Always inject them from a secret store at runtime.

## Example: GitHub Actions

```yaml
- name: Set up pass-cli session
  run: |
    pass-cli login --pat "$PROTON_PASS_PERSONAL_ACCESS_TOKEN"
    pass-cli info
  env:
    PROTON_PASS_PERSONAL_ACCESS_TOKEN: ${{ secrets.PROTON_PASS_PAT }}

- name: Terraform apply
  run: terraform apply -auto-approve
```

The step assumes `pass-cli` is already on the runner's `PATH`.

## Upstream Resources

- [pass-cli releases](https://github.com/protonpass/pass-cli/releases)
- [pass-cli changelog](https://github.com/protonpass/pass-cli/blob/main/CHANGELOG.md)
- [pass-cli documentation](https://protonpass.github.io/pass-cli/)
