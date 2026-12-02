data "protonpass_vault" "personal" {
  name = "Personal"
}

output "personal_share_id" {
  value = data.protonpass_vault.personal.share_id
}
