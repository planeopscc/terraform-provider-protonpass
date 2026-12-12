// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package passcli_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

// accVault returns the vault named by PROTONPASS_ACC_VAULT_NAME (needed for
// PAT sessions, which cannot create vaults), or a new temporary vault.
func accVault(t *testing.T, c client.Client) (shareID string, temporary bool) {
	t.Helper()
	ctx := t.Context()
	if name := os.Getenv("PROTONPASS_ACC_VAULT_NAME"); name != "" {
		vaults, err := c.ListVaults(ctx)
		if err != nil {
			t.Fatalf("ListVaults: %v", err)
		}
		for _, v := range vaults {
			if v.Name == name {
				return v.ShareID, false
			}
		}
		t.Fatalf("vault %q (PROTONPASS_ACC_VAULT_NAME) not visible to this session", name)
	}
	name := fmt.Sprintf("tf-acc-items-%d", time.Now().UnixMilli())
	v, err := c.CreateVault(ctx, name)
	if err != nil {
		t.Fatalf("CreateVault(%q): %v", name, err)
	}
	return v.ShareID, true
}

// TestAcc_ItemLifecycle runs every item type through create, list and update,
// then trashes and deletes the login and checks the not-found errors.
func TestAcc_ItemLifecycle(t *testing.T) {
	testutil.SkipIfNotAcc(t)
	c := testutil.NewAccClient(t)
	ctx := t.Context()
	if err := c.HealthCheck(ctx); err != nil {
		t.Skipf("pass-cli session not active: %v — run 'pass-cli login' first", err)
	}

	shareID, temporary := accVault(t, c)
	suffix := time.Now().UnixMilli()
	title := func(kind string) string { return fmt.Sprintf("tf-acc-%s-%d", kind, suffix) }

	// Fake values only.
	tests := []struct {
		kind   string // provider type name
		create func() (*passcli.ItemJSON, error)
		update map[string]string // fields recognised natively by pass-cli
		check  func(*passcli.ItemJSON) string
	}{
		{
			kind: "login",
			create: func() (*passcli.ItemJSON, error) {
				return c.CreateItemLogin(ctx, shareID, title("login"), "acc-user", "acc-pass-1", "acc@example.com", []string{"https://example.com"})
			},
			update: map[string]string{"username": "acc-user-2"},
			check:  func(i *passcli.ItemJSON) string { return i.Username },
		},
		{
			kind: "note",
			create: func() (*passcli.ItemJSON, error) {
				return c.CreateItemNote(ctx, shareID, title("note"), "acc note")
			},
			update: map[string]string{"note": "acc note 2"},
			check:  func(i *passcli.ItemJSON) string { return i.Note },
		},
		{
			kind: "credit-card",
			create: func() (*passcli.ItemJSON, error) {
				return c.CreateItemCreditCard(ctx, shareID, title("cc"), "Acc Holder", "4111111111111111", "123", "2030-01", "0000")
			},
			update: map[string]string{"cardholder_name": "Acc Holder 2"},
			check:  func(i *passcli.ItemJSON) string { return i.CardholderName },
		},
		{
			kind: "wifi",
			create: func() (*passcli.ItemJSON, error) {
				return c.CreateItemWiFi(ctx, shareID, title("wifi"), "acc-ssid", "acc-wifi-pass", "wpa2")
			},
			update: map[string]string{"ssid": "acc-ssid-2"},
			check:  func(i *passcli.ItemJSON) string { return i.SSID },
		},
		{
			kind: "ssh-key",
			create: func() (*passcli.ItemJSON, error) {
				return c.CreateItemSSHKey(ctx, shareID, title("ssh"), "ed25519", "acc@example.com")
			},
			update: map[string]string{"title": title("ssh") + "-2"},
			check:  func(i *passcli.ItemJSON) string { return i.Title },
		},
		{
			kind: "identity",
			create: func() (*passcli.ItemJSON, error) {
				tmpl := fmt.Sprintf(`{"title":%q,"full_name":"Acc Identity"}`, title("identity"))
				return c.CreateItemIdentity(ctx, shareID, []byte(tmpl))
			},
			update: map[string]string{"full_name": "Acc Identity 2"},
			check:  func(i *passcli.ItemJSON) string { return i.FullName },
		},
	}

	created := map[string]*passcli.ItemJSON{}
	t.Cleanup(func() {
		cctx := context.Background()
		for _, item := range created {
			_ = c.DeleteItem(cctx, item.ItemID, shareID, true)
		}
		if temporary {
			if err := c.DeleteVault(cctx, shareID); err != nil {
				t.Logf("cleanup: DeleteVault: %v", err)
			}
		}
	})

	for _, tt := range tests {
		item, err := tt.create()
		if item != nil && item.ItemID != "" {
			created[tt.kind] = item // cleaned up even if the read-back failed
		}
		if err != nil {
			t.Fatalf("create %s: %v", tt.kind, err)
		}
		if item.ItemID == "" || item.Type != tt.kind {
			t.Errorf("create %s: got id=%q type=%q", tt.kind, item.ItemID, item.Type)
		}
	}

	// Title and type must be right without item content.
	listed, err := c.ListItemsInVault(ctx, shareID)
	if err != nil {
		t.Fatalf("ListItemsInVault: %v", err)
	}
	byID := map[string]passcli.ItemJSON{}
	for _, i := range listed {
		byID[i.ItemID] = i
	}
	for kind, item := range created {
		got, ok := byID[item.ItemID]
		if !ok {
			t.Errorf("list: %s item %q missing", kind, item.ItemID)
			continue
		}
		if got.Title != item.Title || got.Type != kind {
			t.Errorf("list: %s item: got title=%q type=%q, want title=%q type=%q", kind, got.Title, got.Type, item.Title, kind)
		}
	}

	for _, tt := range tests {
		item := created[tt.kind]
		if err := c.UpdateItem(ctx, item.ItemID, shareID, tt.update); err != nil {
			t.Errorf("update %s: %v", tt.kind, err)
			continue
		}
		got, err := c.ReadItem(ctx, item.ItemID, shareID)
		if err != nil {
			t.Errorf("read %s after update: %v", tt.kind, err)
			continue
		}
		for _, want := range tt.update {
			if tt.check(got) != want {
				t.Errorf("update %s: got %q, want %q", tt.kind, tt.check(got), want)
			}
		}
	}

	// Trashed items are read as Trashed and no longer listed.
	login := created["login"]
	if err := c.DeleteItem(ctx, login.ItemID, shareID, false); err != nil {
		t.Fatalf("trash login: %v", err)
	}
	if got, err := c.ReadItem(ctx, login.ItemID, shareID); err != nil || got.State != "Trashed" {
		t.Errorf("trashed login: state=%v err=%v", got, err)
	}
	if listed, err := c.ListItemsInVault(ctx, shareID); err != nil {
		t.Fatalf("ListItemsInVault: %v", err)
	} else {
		for _, i := range listed {
			if i.ItemID == login.ItemID {
				t.Errorf("trashed login still listed")
			}
		}
	}

	// Permanent delete, then not-found errors.
	if err := c.DeleteItem(ctx, login.ItemID, shareID, true); err != nil {
		t.Fatalf("delete login: %v", err)
	}
	delete(created, "login")
	if _, err := c.ReadItem(ctx, login.ItemID, shareID); !passcli.IsNotFound(err) {
		t.Errorf("ReadItem of deleted item: want not-found, got %v", err)
	}
	if err := c.DeleteItem(ctx, login.ItemID, shareID, true); !passcli.IsNotFound(err) {
		t.Errorf("DeleteItem of deleted item: want not-found, got %v", err)
	}

	if temporary {
		for _, item := range created {
			_ = c.DeleteItem(ctx, item.ItemID, shareID, true)
		}
		created = map[string]*passcli.ItemJSON{}
		if err := c.DeleteVault(ctx, shareID); err != nil {
			t.Fatalf("DeleteVault: %v", err)
		}
		temporary = false
		if _, err := c.ListItemsInVault(ctx, shareID); !passcli.IsNotFound(err) {
			t.Errorf("ListItemsInVault of deleted vault: want not-found, got %v", err)
		}
		if _, err := c.ListVaultMembers(ctx, shareID); !passcli.IsNotFound(err) {
			t.Errorf("ListVaultMembers of deleted vault: want not-found, got %v", err)
		}
	}
}
