// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package resources

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

func buildVaultMemberState(t *testing.T, r *VaultMemberResource, shareID, email, role, memberShareID string) tfsdk.State {
	t.Helper()
	schemaResp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)

	objType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"share_id":        tftypes.String,
			"email":           tftypes.String,
			"role":            tftypes.String,
			"member_share_id": tftypes.String,
		},
	}
	raw := tftypes.NewValue(objType, map[string]tftypes.Value{
		"share_id":        tftypes.NewValue(tftypes.String, shareID),
		"email":           tftypes.NewValue(tftypes.String, email),
		"role":            tftypes.NewValue(tftypes.String, role),
		"member_share_id": tftypes.NewValue(tftypes.String, memberShareID),
	})
	return tfsdk.State{Schema: schemaResp.Schema, Raw: raw}
}

// TestVaultMemberRead_NotFound_RemovesFromState verifies that a member no
// longer present in the vault's member list is removed from state silently.
func TestVaultMemberRead_NotFound_RemovesFromState(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list":   {Stdout: []byte(`{"vaults": [{"share_id": "share-abc-123"}]}`)},
		"vault member": {Stdout: []byte(`[]`)},
	})
	r := &VaultMemberResource{client: testutil.NewFakeClient(t, runner)}
	state := buildVaultMemberState(t, r, "share-abc-123", "user@example.com", "viewer", "member-gone")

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

// TestVaultMemberDelete_NotFound_IsIdempotent verifies that deleting a member
// that is already gone does not produce an error diagnostic.
func TestVaultMemberDelete_NotFound_IsIdempotent(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member remove": {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: Error removing vault member\nCaused by:\n    0: Error getting share\n    1: Share with id share-abc-123 not found"}},
		"vault member list":   {Err: &passcli.CLIError{ExitCode: 1, Stderr: "Error: Error retrieving vault members\nCaused by:\n    0: Error fetching share members\n    1: Could not perform operation. Reason: DeletedShare"}},
	})
	r := &VaultMemberResource{client: testutil.NewFakeClient(t, runner)}
	state := buildVaultMemberState(t, r, "share-abc-123", "user@example.com", "viewer", "member-001")

	req := resource.DeleteRequest{State: state}
	resp := &resource.DeleteResponse{}
	r.Delete(context.Background(), req, resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("expected no error for already-deleted member, got: %v", resp.Diagnostics)
	}
}

// TestVaultMemberUpdate_RoleChange verifies that changing the role triggers
// an UpdateVaultMemberRole CLI call.
func TestVaultMemberUpdate_RoleChange(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member": {Stdout: nil},
	})
	r := &VaultMemberResource{client: testutil.NewFakeClient(t, runner)}

	schemaResp := &resource.SchemaResponse{}
	r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)

	objType := tftypes.Object{
		AttributeTypes: map[string]tftypes.Type{
			"share_id":        tftypes.String,
			"email":           tftypes.String,
			"role":            tftypes.String,
			"member_share_id": tftypes.String,
		},
	}
	rawState := tftypes.NewValue(objType, map[string]tftypes.Value{
		"share_id":        tftypes.NewValue(tftypes.String, "share-abc-123"),
		"email":           tftypes.NewValue(tftypes.String, "user@example.com"),
		"role":            tftypes.NewValue(tftypes.String, "viewer"),
		"member_share_id": tftypes.NewValue(tftypes.String, "member-001"),
	})
	rawPlan := tftypes.NewValue(objType, map[string]tftypes.Value{
		"share_id":        tftypes.NewValue(tftypes.String, "share-abc-123"),
		"email":           tftypes.NewValue(tftypes.String, "user@example.com"),
		"role":            tftypes.NewValue(tftypes.String, "editor"), // changed
		"member_share_id": tftypes.NewValue(tftypes.String, "member-001"),
	})

	req := resource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: schemaResp.Schema, Raw: rawPlan},
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: rawState},
	}
	resp := &resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema, Raw: rawState}}
	r.Update(context.Background(), req, resp)

	if resp.Diagnostics.HasError() {
		t.Errorf("unexpected error: %v", resp.Diagnostics)
	}

	found := false
	for _, call := range runner.Calls {
		if len(call.Args) >= 2 && call.Args[0] == "vault" && call.Args[1] == "member" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected vault member update CLI call when role changes, but none was made")
	}
}

// Once a pending invite is accepted, Read resolves it to the real member so
// that destroy can remove them.
func TestVaultMemberRead_AcceptedInviteResolves(t *testing.T) {
	runner := testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault member": {Stdout: []byte(`[{"member_share_id": "member-001", "email": "user@example.com", "role": "viewer"}]`)},
	})
	r := &VaultMemberResource{client: testutil.NewFakeClient(t, runner)}
	state := buildVaultMemberState(t, r, "share-abc-123", "user@example.com", "viewer", "pending-user@example.com")

	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	var got VaultMemberResourceModel
	resp.State.Get(context.Background(), &got)
	if got.MemberShareID.ValueString() != "member-001" {
		t.Errorf("expected the accepted member ID, got %q", got.MemberShareID.ValueString())
	}
}
