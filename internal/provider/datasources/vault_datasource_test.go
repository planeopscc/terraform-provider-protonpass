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

// readVault runs the data source's Read with name as configuration, against a
// fake CLI whose "vault list" returns vaultList (or fails with cliErr).
func readVault(t *testing.T, name, vaultList string, cliErr error) (*datasource.ReadResponse, VaultDataModel) {
	t.Helper()
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(vaultList), Err: cliErr},
	})
	d := &VaultDataSource{client: testutil.NewFakeClient(t, runner)}

	schemaResp := &datasource.SchemaResponse{}
	d.Schema(context.Background(), datasource.SchemaRequest{}, schemaResp)

	// Terraform sends computed attributes as unknown/null in the config; only name is set.
	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(vaultObjType, map[string]tftypes.Value{
		"name":     tftypes.NewValue(tftypes.String, name),
		"share_id": tftypes.NewValue(tftypes.String, nil),
		"vault_id": tftypes.NewValue(tftypes.String, nil),
	})}
	resp := &datasource.ReadResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(vaultObjType, nil)}}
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
	resp, got := readVault(t, "Work", twoVaults, nil)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if got.ShareID.ValueString() != "share-def-456" || got.VaultID.ValueString() != "vault-def-456" || got.Name.ValueString() != "Work" {
		t.Errorf("unexpected state: %+v", got)
	}
}

func TestVaultDataSource_NotFound(t *testing.T) {
	resp, _ := readVault(t, "Nope", twoVaults, nil)
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Vault not found" {
		t.Errorf("expected 'Vault not found' error, got: %v", resp.Diagnostics)
	}
}

func TestVaultDataSource_NameIsCaseSensitive(t *testing.T) {
	resp, _ := readVault(t, "work", twoVaults, nil)
	if !resp.Diagnostics.HasError() {
		t.Error("expected lookup of 'work' not to match vault 'Work'")
	}
}

func TestVaultDataSource_DuplicateNames(t *testing.T) {
	dupes := `{"vaults": [
		{"share_id": "share-1", "vault_id": "vault-1", "name": "Shared"},
		{"share_id": "share-2", "vault_id": "vault-2", "name": "Shared"}
	]}`
	resp, _ := readVault(t, "Shared", dupes, nil)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for ambiguous vault name")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	if !strings.Contains(detail, "share-1") || !strings.Contains(detail, "share-2") {
		t.Errorf("expected both share IDs in error detail, got: %s", detail)
	}
}

func TestVaultDataSource_CLIError(t *testing.T) {
	resp, _ := readVault(t, "Work", "", &passcli.CLIError{ExitCode: 1, Stderr: "internal server error"})
	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Failed to list vaults" {
		t.Errorf("expected 'Failed to list vaults' error, got: %v", resp.Diagnostics)
	}
}
