# Look up a vault by name
data "protonpass_vault" "personal" {
  name = "Personal"
}

# Look up a vault by vault ID, e.g. when several vaults have the same name
data "protonpass_vault" "shared" {
  vault_id = "your-vault-id"
}

output "personal_share_id" {
  value = data.protonpass_vault.personal.share_id
}
