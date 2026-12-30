// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package resources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

// buildAliasState constructs a tfsdk.State for alias_resource from plain Go values.
func buildAliasState(t *testing.T, r *AliasResource, id, shareID, prefix, alias string) tfsdk.State {
	t.Helper()
	schemaResp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)

	objType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"id":                  tftypes.String,
			"share_id":            tftypes.String,
			"prefix":              tftypes.String,
			"alias":               tftypes.String,
			"destroy_permanently": tftypes.Bool,
		},
	}
	raw := tftypes.NewValue(objType, map[string]tftypes.Value{
		"id":                  tftypes.NewValue(tftypes.String, id),
		"share_id":            tftypes.NewValue(tftypes.String, shareID),
		"prefix":              tftypes.NewValue(tftypes.String, prefix),
		"alias":               tftypes.NewValue(tftypes.String, alias),
		"destroy_permanently": tftypes.NewValue(tftypes.Bool, nil), // optional, unset
	})
	return tfsdk.State{Schema: schemaResp.Schema, Raw: raw}
}

// TestAliasRead_NotFound_RemovesFromState verifies that a not-found error removes
// the resource from state without adding diagnostics.
func TestAliasRead_NotFound_RemovesFromState(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item view":  {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: Error retrieving item\nCaused by:\n    0: Error fetching item\n    1: Invalid status code: 422 Unprocessable Entity"}},
		"item list":  {Stdout: []byte(`{"items": []}`)},
		"vault list": {Stdout: []byte(`{"vaults": [{"share_id": "share-001"}]}`)},
	})
	r := &AliasResource{client: testutil.NewFakeClient(t, runner)}
	state := buildAliasState(t, r, "alias-001", "share-001", "mypfx", "mypfx@passmail.net")

	req := resource.ReadRequest{State: state}
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), req, resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("expected no error on not-found, got: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Error("expected state to be removed (null) after not-found")
	}
}

// TestAliasRead_TransientError_AddsWarning verifies that a non-not-found error
// produces a warning diagnostic and retains the existing state.
func TestAliasRead_TransientError_AddsWarning(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item view": {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: Error retrieving item\nCaused by:\n    0: Error fetching item\n    1: Invalid status code: 422 Unprocessable Entity"}},
		"item list": {Stdout: []byte(`{"items": [{"id": "alias-001"}]}`)},
	})
	r := &AliasResource{client: testutil.NewFakeClient(t, runner)}
	state := buildAliasState(t, r, "alias-001", "share-001", "mypfx", "mypfx@passmail.net")

	req := resource.ReadRequest{State: state}
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), req, resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("expected no error (warning only), got error: %v", resp.Diagnostics)
	}
	hasWarning := false
	for _, d := range resp.Diagnostics {
		if d.Severity() == diag.SeverityWarning {
			hasWarning = true
		}
	}
	if !hasWarning {
		t.Error("expected a warning diagnostic for transient read error, got none")
	}
}

// Importing a login as an alias must fail rather than manage (and later delete) it.
func TestAliasRead_NotAnAlias(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item view": {Stdout: testutil.LoadFixture(t, "item_login_read.json")},
	})
	r := &AliasResource{client: testutil.NewFakeClient(t, runner)}
	state := buildAliasState(t, r, "item-login-001", "share-001", "mypfx", "mypfx@passmail.net")

	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Error("expected an error for a login read as an alias")
	}
}

// Deleting an alias that is already trashed succeeds.
func TestAliasDelete_AlreadyTrashed(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"item trash": {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: Error trashing item\nCaused by:\n    0: Error creating trash item request\n    1: Item must be in Active state to be trashed. Current state: Trashed"}},
	})
	r := &AliasResource{client: testutil.NewFakeClient(t, runner)}
	state := buildAliasState(t, r, "alias-001", "share-002", "otherpfx", "otherpfx@passmail.net")

	resp := &resource.DeleteResponse{}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Errorf("expected no error, got %v", resp.Diagnostics)
	}
}
