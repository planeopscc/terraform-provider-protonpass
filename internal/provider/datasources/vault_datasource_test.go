// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package datasources

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

var vaultObjType = tftypes.Object{AttributeTypes: map[string]tftypes.Type{
	"name":     tftypes.String,
	"share_id": tftypes.String,
	"vault_id": tftypes.String,
}}

// vaultConfig builds a configuration; nil attributes are left unset.
func vaultConfig(name, vaultID, shareID any) tfsdk.Config {
	schemaResp := &datasource.SchemaResponse{}
	(&VaultDataSource{}).Schema(context.Background(), datasource.SchemaRequest{}, schemaResp)
	return tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(vaultObjType, map[string]tftypes.Value{
		"name":     tftypes.NewValue(tftypes.String, name),
		"share_id": tftypes.NewValue(tftypes.String, shareID),
		"vault_id": tftypes.NewValue(tftypes.String, vaultID),
	})}
}

// readVault runs the data source's Read with config, against a fake CLI whose
// "vault list" returns vaultList (or fails with cliErr).
func readVault(t *testing.T, config tfsdk.Config, vaultList string, cliErr error) (*datasource.ReadResponse, VaultDataModel) {
	t.Helper()
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(vaultList), Err: cliErr},
	})
	d := &VaultDataSource{client: testutil.NewFakeClient(t, runner)}

	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: config.Schema, Raw: tftypes.NewValue(vaultObjType, nil)}}
	d.Read(context.Background(), datasource.ReadRequest{Config: config}, resp)

	var got VaultDataModel
	if !resp.Diagnostics.HasError() {
		resp.Diagnostics.Append(resp.State.Get(context.Background(), &got)...)
	}
	return resp, got
}

const twoVaults = `{"vaults": [
	{"share_id": "share-abc-123", "vault_id": "vault-abc-123", "name": "Personal"},
	{"share_id": "share-def-456", "vault_id": "vault-def-456", "name": "Work"}
]}`

func TestVaultDataSource_FoundByName(t *testing.T) {
	resp, got := readVault(t, vaultConfig("Work", nil, nil), twoVaults, nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if got.ShareID.ValueString() != "share-def-456" || got.VaultID.ValueString() != "vault-def-456" || got.Name.ValueString() != "Work" {
		t.Errorf("unexpected state: %+v", got)
	}
}

func TestVaultDataSource_NotFound(t *testing.T) {
	resp, _ := readVault(t, vaultConfig("Nope", nil, nil), twoVaults, nil)
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Vault not found" {
		t.Errorf("expected 'Vault not found' error, got: %v", resp.Diagnostics)
	}
}

func TestVaultDataSource_NameIsCaseSensitive(t *testing.T) {
	resp, _ := readVault(t, vaultConfig("work", nil, nil), twoVaults, nil)
	if !resp.Diagnostics.HasError() {
		t.Error("expected lookup of 'work' not to match vault 'Work'")
	}
}

func TestVaultDataSource_DuplicateNames(t *testing.T) {
	dupes := `{"vaults": [
		{"share_id": "share-1", "vault_id": "vault-1", "name": "Shared"},
		{"share_id": "share-2", "vault_id": "vault-2", "name": "Shared"}
	]}`
	resp, _ := readVault(t, vaultConfig("Shared", nil, nil), dupes, nil)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for ambiguous vault name")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(detail, "vault-1") || !strings.Contains(detail, "vault-2") {
		t.Errorf("expected both vault IDs in error detail, got: %s", detail)
	}
}

func TestVaultDataSource_CLIError(t *testing.T) {
	resp, _ := readVault(t, vaultConfig("Work", nil, nil), "", &passcli.CLIError{ExitCode: 1, Stderr: "internal server error"})
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Failed to list vaults" {
		t.Errorf("expected 'Failed to list vaults' error, got: %v", resp.Diagnostics)
	}
}

func TestVaultDataSource_FoundByShareID(t *testing.T) {
	// The name is shared by both vaults: only the share ID tells them apart.
	dupes := `{"vaults": [
		{"share_id": "share-1", "vault_id": "vault-1", "name": "Shared"},
		{"share_id": "share-2", "vault_id": "vault-2", "name": "Shared"}
	]}`
	resp, got := readVault(t, vaultConfig(nil, nil, "share-2"), dupes, nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if got.ShareID.ValueString() != "share-2" || got.VaultID.ValueString() != "vault-2" || got.Name.ValueString() != "Shared" {
		t.Errorf("unexpected state: %+v", got)
	}
}

func TestVaultDataSource_ShareIDNotFound(t *testing.T) {
	resp, _ := readVault(t, vaultConfig(nil, nil, "share-nope"), twoVaults, nil)
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Vault not found" {
		t.Errorf("expected 'Vault not found' error, got: %v", resp.Diagnostics)
	}
}

func TestVaultDataSource_ShareIDCLIError(t *testing.T) {
	resp, _ := readVault(t, vaultConfig(nil, nil, "share-abc-123"), "", &passcli.CLIError{ExitCode: 1, Stderr: "internal server error"})
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Failed to list vaults" {
		t.Errorf("expected 'Failed to list vaults' error, got: %v", resp.Diagnostics)
	}
}

func TestVaultDataSource_ConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		desc                   string
		name, vaultID, shareID any
		wantErr                bool
	}{
		{"name only", "Work", nil, nil, false},
		{"vault_id only", nil, "vault-1", nil, false},
		{"share_id only", nil, nil, "share-1", false},
		{"name and share_id", "Work", nil, "share-1", true},
		{"vault_id and share_id", nil, "vault-1", "share-1", true},
		{"none", nil, nil, nil, true},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			resp := &datasource.ValidateConfigResponse{}
			for _, v := range (&VaultDataSource{}).ConfigValidators(context.Background()) {
				v.ValidateDataSource(context.Background(), datasource.ValidateConfigRequest{Config: vaultConfig(tc.name, tc.vaultID, tc.shareID)}, resp)
			}
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Errorf("HasError() = %v, want %v: %v", resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

// The same vault seen under two share IDs: vault_id finds the current one.
func TestVaultDataSource_VaultIDFollowsShareID(t *testing.T) {
	for _, shareID := range []string{"share-old", "share-new"} {
		list := `{"vaults": [
			{"share_id": "share-other", "vault_id": "vault-2", "name": "Team"},
			{"share_id": "` + shareID + `", "vault_id": "vault-1", "name": "Team"}
		]}`
		resp, got := readVault(t, vaultConfig(nil, "vault-1", nil), list, nil)
		if resp.Diagnostics.HasError() {
			t.Fatalf("unexpected error: %v", resp.Diagnostics)
		}
		if got.ShareID.ValueString() != shareID || got.VaultID.ValueString() != "vault-1" || got.Name.ValueString() != "Team" {
			t.Errorf("unexpected state: %+v", got)
		}
	}
}

func TestVaultDataSource_VaultIDNotFound(t *testing.T) {
	resp, _ := readVault(t, vaultConfig(nil, "vault-nope", nil), twoVaults, nil)
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Vault not found" {
		t.Errorf("expected 'Vault not found' error, got: %v", resp.Diagnostics)
	}
}
