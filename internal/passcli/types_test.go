// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package passcli

import (
	"encoding/json"
	"testing"
)

func TestFlattenItemListEntry(t *testing.T) {
	// item list entries have no content.
	tests := map[string]string{
		"login":       "login",
		"note":        "note",
		"credit_card": "credit-card",
		"wifi":        "wifi",
		"ssh_key":     "ssh-key",
		"identity":    "identity",
	}
	for listType, want := range tests {
		item := FlattenItem(ItemRawJSON{ID: "i1", Title: "T", ItemType: listType})
		if item.Type != want {
			t.Errorf("item_type %q: expected type %q, got %q", listType, want, item.Type)
		}
		if item.Title != "T" {
			t.Errorf("item_type %q: expected title %q, got %q", listType, "T", item.Title)
		}
	}
}

func TestFlattenItemViewContentWins(t *testing.T) {
	// item view content takes precedence.
	raw := ItemRawJSON{
		ID:       "i1",
		Title:    "top-level",
		ItemType: "note",
		Content: ItemContentJSON{
			Title:   "from content",
			Content: ItemTypedContent{Login: &LoginContentJSON{Username: "u"}},
		},
	}
	item := FlattenItem(raw)
	if item.Type != "login" || item.Title != "from content" || item.Username != "u" {
		t.Errorf("unexpected flatten result: type=%q title=%q username=%q", item.Type, item.Title, item.Username)
	}
}

func TestFlattenItemWithoutItemTypeKeepsNoteDefault(t *testing.T) {
	// Without item_type, keep the "note" default.
	item := FlattenItem(ItemRawJSON{ID: "i1", Content: ItemContentJSON{Title: "n"}})
	if item.Type != "note" {
		t.Errorf("expected type %q, got %q", "note", item.Type)
	}
}

func TestFlattenItemAliasEmail(t *testing.T) {
	item := FlattenItem(ItemRawJSON{ID: "a1", AliasEmail: "x.y@passmail.net"})
	if item.AliasEmail != "x.y@passmail.net" {
		t.Errorf("expected alias email, got %q", item.AliasEmail)
	}
}

// An alias has the same type whether it comes from item view or item list.
func TestFlattenItemAliasKind(t *testing.T) {
	var view ItemRawJSON
	if err := json.Unmarshal([]byte(`{"id": "a1", "content": {"title": "x", "content": {"Alias": null}}}`), &view); err != nil {
		t.Fatal(err)
	}
	fromView := FlattenItem(view)
	fromList := FlattenItem(ItemRawJSON{ID: "a1", Title: "x", ItemType: "alias"})
	if fromView.Type != "alias" || fromList.Type != "alias" {
		t.Errorf("view type %q, list type %q, want alias", fromView.Type, fromList.Type)
	}
}
