# Items can be imported using the vault share_id and the item_id, separated by a colon.
# Import stores the item's secrets in state; for a secret managed through its
# *_wo attribute, the next apply removes it from state.
terraform import protonpass_item.example "share_id:item_id"
