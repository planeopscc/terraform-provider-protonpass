## Unreleased

### Added
- `protonpass_vault` data source: looks up a single vault by `name`,
  `vault_id` or `share_id`.

### Fixed
- Refreshing with another `pass-cli` session failed (items, aliases, members)
  or planned a duplicate vault, because share IDs differ between sessions.
  `share_id` is now updated in state instead.
- Changing `share_id` to one the session does not see is rejected at plan time
  instead of destroying the resource and failing to re-create it.

## 2.0.0 (2026-12-12)

Thanks to @GerkinDev (Alexandre Germain-Raffier) for #44, the groundwork of this
release: the pass-cli client interface, version detection, error kinds, the
multi-version acceptance script and Windows test support.

### Breaking Changes
- pass-cli >= 2.1.2 is required; older releases are rejected at provider
  configuration with a clear error. Every release from 2.1.2 to 2.8.1 was
  tested against a live account (#43, #44).
- `*_wo` attributes (`password_wo`, `note_wo`, `ssn_wo`, `passport_number_wo`,
  `license_number_wo`) now require their `*_wo_version`, and both conflict with
  the matching plain attribute.
- `protonpass_item` no longer restores a trashed item with the same title and
  type on create: re-creating or replacing an item always creates a new one.
- Changing `work_email` or `work_phone_number` on an identity, `private_key` on
  an imported SSH key, or login `urls` to a list containing a comma now
  replaces the item: pass-cli cannot apply these changes in place.
- `protonpass_alias` rejects items that are not aliases.

### Fixed
- The provider failed to configure with pass-cli >= 2.2.4, which removed
  `pass-cli test`; the session is now checked with `pass-cli info` (#43).
- Creating a login, credit card, WiFi or SSH key item failed after the item was
  created on pass-cli 2.x, leaving an orphan item; created items are now read
  back by the ID pass-cli prints, and an item whose read-back fails is kept in
  state.
- `protonpass_item` / `protonpass_items` data sources returned empty titles,
  type `note`, and trashed items.
- Items, aliases, vaults and members deleted outside Terraform are removed
  from state; only confirmed not-found errors are treated as such, so
  unrelated or transient failures no longer drop resources from state.
- Write-only secrets were stored in state.
- `protonpass_totp` always returned an empty code.
- Creating a vault whose name already exists could make Terraform track, and
  destroy, the existing vault.
- `security` on WiFi items accepts any case; `open` and `none` round-trip.
- OpenSSH private keys wrapped at 64 columns (e.g. from the tls provider) are
  imported.
- Changing `urls` on a login item failed with an inconsistent result.
- `note` was ignored on items other than notes.
- Setting an optional field to `""` failed with an inconsistent result.
- Removing a `*_wo` attribute and its version failed the next apply.
- An alias or custom item tracked as `note` keeps its type instead of being
  planned for replacement after the upgrade.
- A vault created but not read back is kept in state (and replaced on the
  next apply) instead of being duplicated.
- Deleting an alias that is already in the trash failed.
- A pass-cli timeout is reported as such instead of `signal: killed`.
- `protonpass_alias` now refreshes the alias address (pass-cli >= 2.4.0) and
  can be imported without being replaced.
- `vault_id` was lost after importing a vault; deleting an already deleted
  vault failed.
- A vault member who accepted a pending invite was never removed on destroy.
- Importing an item no longer shows a spurious diff for `destroy_permanently`,
  or a re-wrapped private key, and importing a generated SSH key with its
  generating config no longer replaces it.

### Security
- pass-cli output quoting an argument value (password, card number, PIN...)
  is redacted from error messages, without revealing short values through the
  redaction, and item view output is no longer embedded in errors.
- The `protonpass_item` data source marks `note` as sensitive.

### Added
- Acceptance tests for every resource and data source, runnable with
  Terraform or OpenTofu, and `make testacc-versions` to run them against
  several pass-cli releases (#44).
- `make generate` works with OpenTofu when Terraform is not installed.

## 1.2.0 (2026-05-25)

### Added
- `protonpass_item` data source now exposes all identity fields: `first_name`,
  `middle_name`, `last_name`, `birthdate`, `gender`, `organization`,
  `street_address`, `zip_or_postal_code`, `city`, `state_or_province`,
  `country_or_region` (#34).
- Unit tests for `vault_resource` and `vault_member_resource` covering
  not-found Read, error diagnostics, idempotent Delete, and Update paths (#36).

### Fixed
- `VaultMemberResource.Delete` is now idempotent: not-found errors are silently
  ignored, consistent with `AliasResource.Delete` (#29).
- `passcli.IsNotFound` is now used consistently for all not-found checks in
  `alias_resource` and `vault_member_resource`, replacing ad-hoc
  `strings.Contains` calls (#28).
- `ItemResource.Create` emits a warning diagnostic when a trashed item is
  restored instead of a new one being created, making the implicit behavior
  visible to operators (#35).
- `ItemDataSource.URLs` field changed from `[]types.String` to `types.List`,
  consistent with `ItemResource` (#33).
- `items_datasource` result slice initialised as empty (not nil) to guarantee
  a consistent `[]` in state when no items match (#31).
- `generate` attribute on `ssh-key` items now requires resource replacement
  when changed: `generate = true` and `generate = false` invoke different
  creation paths (`CreateItemSSHKey` vs `CreateItemSSHKeyImport`) (#32).
- `destroy_permanently` (alias + item) and `generate` (item) now default to
  `false` in state, eliminating null/false inconsistency (#30).
- `type` attribute on `protonpass_item` resource now validated with
  `stringvalidator.OneOf`, surfacing invalid types at plan time instead of CLI
  execution time (#38).

### Security
- `ItemResource` CRUD methods now call `tflog.MaskFieldValuesWithFieldKeys` for
  all sensitive field keys (`password`, `note`, `number`, `verification_number`,
  `pin`, `private_key`, `ssn`, `passport_number`, `license_number`), preventing
  accidental leakage into debug logs (#37).

## 1.1.0 (2026-05-25)

### Added
- `agent_reason` optional provider attribute: injects `PROTON_PASS_AGENT_REASON`
  into each pass-cli subprocess for agent token workflows (pass-cli v2.1.0+).
  Provider config takes priority over any same-key process environment variable.
- Acceptance test infrastructure (`TestAcc_` prefix, `TF_ACC` guard, `testutil`
  helpers) with a vault lifecycle test against a live pass-cli session.
- Documentation guides: pass-cli compatibility matrix, CI authentication
  patterns, and Terraform state security.

### Fixed
- `pass-cli item update` now uses `--item-id=<id>` (named flag) instead of
  a positional argument after `--`, which was silently ignored by the CLI.
- Health check now relies solely on the pass-cli exit code. Previously, a
  valid session was incorrectly rejected if stdout did not contain the exact
  string `"Connection successful"`.
- Secret arguments (`--field password=…`) are now fully redacted in error
  messages, covering both concatenated (`--flag=value`) and field-pair forms.
- Item import now correctly sets the resource type from the remote object
  instead of leaving it null.
- Item Read no longer silently restores trashed items; a missing item now
  returns the correct not-found signal to Terraform.

### Security
- Secret field values are never included in CLI error messages or diagnostics.
- `agent_reason` is injected via per-subprocess `cmd.Env`, not `os.Setenv`,
  avoiding any global process environment mutation.

## 1.0.1 (2026-03-11)

- Provider refactor, aliases, and TOTP support.

## 1.0.0 (2026-02-27)

- Initial release with vault and item resources/data sources.
