// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client_test

import (
	"slices"
	"testing"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

func TestListVaults(t *testing.T) {
	fixture := testutil.LoadFixture(t, "vault_list.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	vaults, err := c.ListVaults(t.Context())
	if err != nil {
		t.Fatalf("ListVaults returned error: %v", err)
	}
	if len(vaults) != 2 {
		t.Fatalf("expected 2 vaults, got %d", len(vaults))
	}
	if vaults[0].ShareID != "share-abc-123" {
		t.Errorf("expected share ID 'share-abc-123', got %q", vaults[0].ShareID)
	}
}

// Vault names are not unique: CreateVault must use the printed share ID.
func TestCreateVault(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault create": {Stdout: []byte("share-new\n")},
		"vault list": {Stdout: []byte(`{"vaults": [
			{"vault_id": "v-old", "share_id": "share-old", "name": "Personal"},
			{"vault_id": "v-new", "share_id": "share-new", "name": "Personal"}]}`)},
	})
	vault, err := client.NewBaseClient(runner).CreateVault(t.Context(), "Personal")
	if err != nil {
		t.Fatalf("CreateVault returned error: %v", err)
	}
	if vault.ShareID != "share-new" || vault.VaultID != "v-new" {
		t.Errorf("expected the created vault, got %+v", vault)
	}
}

func TestReadVault_Found(t *testing.T) {
	fixture := testutil.LoadFixture(t, "vault_list.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	vault, err := c.ReadVault(t.Context(), "share-def-456")
	if err != nil {
		t.Fatalf("ReadVault returned error: %v", err)
	}
	if vault.Name != "Work" {
		t.Errorf("expected vault name 'Work', got %q", vault.Name)
	}
}

func TestReadVault_NotFound(t *testing.T) {
	fixture := testutil.LoadFixture(t, "vault_list.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	_, err := c.ReadVault(t.Context(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for missing vault")
	}
	if !passcli.IsNotFound(err) {
		t.Errorf("expected not-found error, got: %v", err)
	}
}

func TestVersion(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"Proton Pass CLI 2.7.1 (cae479b)\n", "v2.7.1", false},
		{"pass-cli v1.0.0", "v1.0.0", false},
		{"Proton Pass CLI 3.0.0-beta.1 (abc)", "v3.0.0-beta.1", false},
		{"Proton Pass CLI 2.7", "", true},
		{"Proton Pass CLI 2 (abc)", "", true},
		{"Proton Pass CLI 2025", "", true},
		{"Proton Pass CLI 2.2.3.1", "", true},
		{"no version here", "", true},
		{"", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
				"--version": {Stdout: []byte(tc.in)},
			})
			got, err := client.Version(t.Context(), runner)
			if (err != nil) != tc.wantErr {
				t.Errorf("Version(%q) err = %v, wantErr %v", tc.in, err, tc.wantErr)
				return
			}
			if got != tc.want {
				t.Errorf("Version(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestReadItem(t *testing.T) {
	fixture := testutil.LoadFixture(t, "item_login_read.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item view": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	item, err := c.ReadItem(t.Context(), "item-login-001", "share-abc-123")
	if err != nil {
		t.Fatalf("ReadItem returned error: %v", err)
	}
	if item.Title != "Database Credentials" {
		t.Errorf("expected title 'Database Credentials', got %q", item.Title)
	}
}

func TestReadItem_Trashed(t *testing.T) {
	fixture := testutil.LoadFixture(t, "item_login_trashed.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item view": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	item, err := c.ReadItem(t.Context(), "item-login-001", "share-abc-123")
	if err != nil {
		t.Fatalf("ReadItem returned error: %v", err)
	}
	if item.State != "Trashed" {
		t.Errorf("expected state 'Trashed', got %q", item.State)
	}
}

func TestUpdateItem(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item update": {Stdout: []byte("")},
	})
	c := client.NewBaseClient(runner)
	fields := map[string]string{"title": "New Title", "password": "new-secret"}
	err := c.UpdateItem(t.Context(), "item-001", "share-001", fields)
	if err != nil {
		t.Fatalf("UpdateItem returned error: %v", err)
	}
	hasItemID := false
	hasField := false
	for _, a := range runner.Calls[0].Args {
		if a == "--item-id=item-001" {
			hasItemID = true
		}
		if a == "--field" {
			hasField = true
		}
		if a == "--" {
			t.Errorf("unexpected positional separator '--' in args: %v", runner.Calls[0].Args)
		}
	}
	if !hasItemID {
		t.Errorf("expected --item-id=item-001 in args: %v", runner.Calls[0].Args)
	}
	if !hasField {
		t.Errorf("expected --field flag in args: %v", runner.Calls[0].Args)
	}
}

func TestDeleteItem(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item trash": {Stdout: []byte("")},
	})
	c := client.NewBaseClient(runner)
	err := c.DeleteItem(t.Context(), "item-001", "share-001", false)
	if err != nil {
		t.Fatalf("DeleteItem returned error: %v", err)
	}
}

// No "item list" response: create must not look items up by title.
func TestCreateItemReadsIDFromStdout(t *testing.T) {
	viewFixture := testutil.LoadFixture(t, "item_login_read.json")
	const shareID, itemID = "share-abc-123", "item-login-001"

	tests := []struct {
		name   string
		create func(c client.Client) (*passcli.ItemJSON, error)
	}{
		{"login", func(c client.Client) (*passcli.ItemJSON, error) {
			return c.CreateItemLogin(t.Context(), shareID, "Database Credentials", "admin", "secret", "", nil)
		}},
		{"credit-card", func(c client.Client) (*passcli.ItemJSON, error) {
			return c.CreateItemCreditCard(t.Context(), shareID, "My Visa", "John", "4111", "123", "2027-12", "5678")
		}},
		{"wifi", func(c client.Client) (*passcli.ItemJSON, error) {
			return c.CreateItemWiFi(t.Context(), shareID, "Office WiFi", "Net", "pw", "wpa2")
		}},
		{"ssh-key generate", func(c client.Client) (*passcli.ItemJSON, error) {
			return c.CreateItemSSHKey(t.Context(), shareID, "Deploy Key", "ed25519", "deploy@server")
		}},
		{"ssh-key import", func(c client.Client) (*passcli.ItemJSON, error) {
			return c.CreateItemSSHKeyImport(t.Context(), shareID, "Imported Key", "/tmp/key")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
				"item create": {Stdout: []byte(itemID + "\n")},
				"item view":   {Stdout: viewFixture},
			})
			item, err := tt.create(client.NewBaseClient(runner))
			if err != nil {
				t.Fatalf("create returned error: %v", err)
			}
			if item.ItemID != itemID {
				t.Errorf("expected item ID %q, got %q", itemID, item.ItemID)
			}
			last := runner.Calls[len(runner.Calls)-1].Args
			wantURI := "pass://" + shareID + "/" + itemID
			if last[len(last)-1] != wantURI {
				t.Errorf("expected item view of %q, got args %v", wantURI, last)
			}
		})
	}
}

func TestCreateItemEmptyStdout(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item create": {Stdout: []byte("  \n")},
	})
	_, err := client.NewBaseClient(runner).CreateItemWiFi(t.Context(), "share-abc-123", "Office WiFi", "Net", "pw", "wpa2")
	if err == nil {
		t.Fatal("expected an error when pass-cli prints no item ID")
	}
}

func TestCreateItemNote(t *testing.T) {
	viewFixture := testutil.LoadFixture(t, "item_login_read.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item create": {Stdout: []byte("item-note-001")},
		"item view":   {Stdout: viewFixture},
	})
	c := client.NewBaseClient(runner)
	item, err := c.CreateItemNote(t.Context(), "share-abc-123", "My Note", "secret")
	if err != nil {
		t.Fatalf("CreateItemNote returned error: %v", err)
	}
	// Note: item_login_read.json has title "Database Credentials"
	if item.Title != "Database Credentials" {
		t.Errorf("expected 'Database Credentials', got %q", item.Title)
	}
}

func TestCreateItemIdentity(t *testing.T) {
	viewFixture := testutil.LoadFixture(t, "item_login_read.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item create": {Stdout: []byte("item-login-001")},
		"item view":   {Stdout: viewFixture},
	})
	c := client.NewBaseClient(runner)
	tmpl := []byte(`{"title":"My Identity","full_name":"John Doe"}`)
	item, err := c.CreateItemIdentity(t.Context(), "share-abc-123", tmpl)
	if err != nil {
		t.Fatalf("CreateItemIdentity returned error: %v", err)
	}
	// Note: item_login_read.json has title "Database Credentials"
	if item.Title != "Database Credentials" {
		t.Errorf("expected 'Database Credentials', got %q", item.Title)
	}
}

func TestListItemsInVault(t *testing.T) {
	fixture := testutil.LoadFixture(t, "item_list_multi.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item list": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	items, err := c.ListItemsInVault(t.Context(), "share-abc-123")
	if err != nil {
		t.Fatalf("ListItemsInVault returned error: %v", err)
	}
	if len(items) != 6 {
		t.Fatalf("expected 6 items, got %d", len(items))
	}
	if args := runner.Calls[0].Args; !slices.Contains(args, "--filter-state=active") {
		t.Errorf("item list must exclude trashed items, got args %v", args)
	}
	// Title and type come from the top-level fields of item list.
	want := []struct{ title, typ string }{
		{"Database Credentials", "login"},
		{"My Note", "note"},
		{"My Visa", "credit-card"},
		{"Office WiFi", "wifi"},
		{"Deploy Key", "ssh-key"},
		{"My Identity", "identity"},
	}
	for i, w := range want {
		if items[i].Title != w.title || items[i].Type != w.typ {
			t.Errorf("item %d: expected (%q, %q), got (%q, %q)", i, w.title, w.typ, items[i].Title, items[i].Type)
		}
	}
}

// --- Vault Member Tests ---

func TestListVaultMembers(t *testing.T) {
	fixture := testutil.LoadFixture(t, "vault_member_list.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	members, err := c.ListVaultMembers(t.Context(), "share-abc-123")
	if err != nil {
		t.Fatalf("ListVaultMembers returned error: %v", err)
	}
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}
	if members[0].Email != "user@example.com" {
		t.Errorf("expected user@example.com, got %q", members[0].Email)
	}
}

func TestAddVaultMember(t *testing.T) {
	fixture := testutil.LoadFixture(t, "vault_member_list.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault share":  {Stdout: []byte("")},
		"vault member": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	member, err := c.AddVaultMember(t.Context(), "share-abc-123", "user@example.com", "admin")
	if err != nil {
		t.Fatalf("AddVaultMember returned error: %v", err)
	}
	if member.MemberShareID != "member-001" {
		t.Errorf("expected member-001, got %q", member.MemberShareID)
	}
}

func TestReadVaultMember_Found(t *testing.T) {
	fixture := testutil.LoadFixture(t, "vault_member_list.json")
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member": {Stdout: fixture},
	})
	c := client.NewBaseClient(runner)
	member, err := c.ReadVaultMember(t.Context(), "share-abc-123", "member-002", "")
	if err != nil {
		t.Fatalf("ReadVaultMember returned error: %v", err)
	}
	if member.Role != "readonly" {
		t.Errorf("expected readonly role, got %q", member.Role)
	}
}

func TestRemoveVaultMember(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member": {Stdout: []byte("")},
	})
	c := client.NewBaseClient(runner)
	err := c.RemoveVaultMember(t.Context(), "share-abc-123", "member-002")
	if err != nil {
		t.Fatalf("RemoveVaultMember returned error: %v", err)
	}
}

func TestUpdateVaultMemberRole(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member": {Stdout: []byte("")},
	})
	c := client.NewBaseClient(runner)
	err := c.UpdateVaultMemberRole(t.Context(), "share-abc-123", "member-001", "readonly")
	if err != nil {
		t.Fatalf("UpdateVaultMemberRole returned error: %v", err)
	}
}

// --- Alias & TOTP Tests ---

func TestCreateAlias(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item alias": {Stdout: []byte(`{"id":"alias-001","alias":"prefix.uuid@slmail.me"}`)},
	})
	c := client.NewBaseClient(runner)
	alias, err := c.CreateAlias(t.Context(), "share-abc-123", "prefix")
	if err != nil {
		t.Fatalf("CreateAlias returned error: %v", err)
	}
	if alias.ID != "alias-001" {
		t.Errorf("expected alias-001, got %q", alias.ID)
	}
}

func TestDeleteAlias(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item trash": {Stdout: []byte("")},
	})
	c := client.NewBaseClient(runner)
	// Aliases are items: they are deleted with DeleteItem.
	err := c.DeleteItem(t.Context(), "alias-001", "share-abc-123", false)
	if err != nil {
		t.Fatalf("DeleteItem (for alias) returned error: %v", err)
	}
}

// Real pass-cli output: field name -> code.
func TestGetItemTOTP_Login(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item totp": {Stdout: testutil.LoadFixture(t, "item_totp.json")},
	})
	totp, err := client.NewBaseClient(runner).GetItemTOTP(t.Context(), "item-001", "share-001")
	if err != nil {
		t.Fatalf("GetItemTOTP returned error: %v", err)
	}
	if totp.Code != "123456" {
		t.Errorf("expected code 123456, got %q", totp.Code)
	}
}

func TestGetItemTOTP_CustomFields(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item totp": {Stdout: []byte(`{"zeta": "222222", "alpha": "111111"}`)},
	})
	totp, err := client.NewBaseClient(runner).GetItemTOTP(t.Context(), "item-001", "share-001")
	if err != nil {
		t.Fatalf("GetItemTOTP returned error: %v", err)
	}
	if totp.Code != "111111" {
		t.Errorf("expected the first field by name (alpha), got %q", totp.Code)
	}
}

// A failed read-back still returns the created ID.
func TestCreateItemReadBackFailureKeepsID(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item create": {Stdout: []byte("item-new-001\n")},
		"item view":   {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: network down"}},
	})
	item, err := client.NewBaseClient(runner).CreateItemNote(t.Context(), "share-abc-123", "t", "n")
	if err == nil {
		t.Fatal("expected the read-back error")
	}
	if item == nil || item.ItemID != "item-new-001" {
		t.Fatalf("expected the created ID, got %+v", item)
	}
}

// NewClient rejects pass-cli releases older than client.MinVersion.
func TestNewClientMinimumVersion(t *testing.T) {
	tests := map[string]bool{
		"Proton Pass CLI 1.5.2 (41cf394)": false,
		"Proton Pass CLI 2.1.1 (abc)":     false,
		"Proton Pass CLI 2.1.2 (b5438c8)": true,
		"Proton Pass CLI 2.8.1 (9dde098)": true,
	}
	for version, supported := range tests {
		runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
			"--version": {Stdout: []byte(version + "\n")},
		})
		_, err := client.NewClient(t.Context(), runner)
		if (err == nil) != supported {
			t.Errorf("%s: supported=%v, got err %v", version, supported, err)
		}
	}
}

// A vault created but not read back still returns its share ID.
func TestCreateVault_ReadBackFailureKeepsID(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault create": {Stdout: []byte("share-new\n")},
		"vault list":   {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: network down"}},
	})
	vault, err := client.NewBaseClient(runner).CreateVault(t.Context(), "Prod")
	if err == nil || vault == nil || vault.ShareID != "share-new" {
		t.Fatalf("expected the share ID with an error, got %+v, %v", vault, err)
	}
}
