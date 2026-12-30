// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package resources

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/testutil"
)

// The state was written by a session seeing vault-1 as share-old; the current
// one sees it as share-new, next to an unrelated vault.
const newSessionVaults = `{"vaults": [
	{"share_id": "share-other", "vault_id": "vault-2", "name": "Team"},
	{"share_id": "share-new", "vault_id": "vault-1", "name": "Team"}
]}`

var forbidden = &passcli.CLIError{ExitCode: 1, Stderr: "Error: Invalid status code: 403 Forbidden"}

func itemState(t *testing.T, itemID, shareID string) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	schemaResp := &resource.SchemaResponse{}
	(&ItemResource{}).Schema(ctx, resource.SchemaRequest{}, schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
	if diags := state.Set(ctx, &ItemResourceModel{
		ItemID:  types.StringValue(itemID),
		ShareID: types.StringValue(shareID),
		Type:    types.StringValue("note"),
		Title:   types.StringValue("t"),
		URLs:    types.ListNull(types.StringType),
	}); diags.HasError() {
		t.Fatalf("building state: %v", diags)
	}
	return state
}

func itemResponses(otherVault testutil.FakeResponse) map[string]testutil.FakeResponse {
	return map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(newSessionVaults)},
		"item view --output=json -- pass://share-old/item-1": {Err: forbidden},
		"item view --output=json -- pass://share-new/item-1": {Stdout: []byte(
			`{"item": {"id": "item-1", "share_id": "share-new", "state": "Active", "content": {"title": "t", "content": {"Note": null}}}}`)},
		"item list --share-id=share-other --output=json": otherVault,
		"item list --share-id=share-new --output=json":   {Stdout: []byte(`{"items": [{"id": "item-1"}]}`)},
	}
}

func readItemState(t *testing.T, itemID string, responses map[string]testutil.FakeResponse) *resource.ReadResponse {
	t.Helper()
	r := &ItemResource{client: testutil.NewFakeClient(t, testutil.NewFakeRunner(responses))}
	state := itemState(t, itemID, "share-old")
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	return resp
}

func TestItemRead_FollowsShareOfNewSession(t *testing.T) {
	resp := readItemState(t, "item-1", itemResponses(testutil.FakeResponse{Stdout: []byte(`{"items": []}`)}))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	var got ItemResourceModel
	resp.State.Get(context.Background(), &got)
	if got.ShareID.ValueString() != "share-new" || got.ItemID.ValueString() != "item-1" {
		t.Errorf("share_id=%q item_id=%q", got.ShareID.ValueString(), got.ItemID.ValueString())
	}
}

// The session has no access to the item: fail, but never drop it from state.
func TestItemRead_InvisibleItemStaysInState(t *testing.T) {
	resp := readItemState(t, "item-unknown", map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(newSessionVaults)},
		"item view":  {Err: forbidden},
		"item list":  {Stdout: []byte(`{"items": []}`)},
	})
	if !resp.Diagnostics.HasError() || resp.State.Raw.IsNull() {
		t.Errorf("expected an error and the item kept in state, got: %v", resp.Diagnostics)
	}
}

// A not-found is not trusted until every visible vault was searched.
func TestItemRead_UnfinishedSearchKeepsState(t *testing.T) {
	responses := itemResponses(testutil.FakeResponse{Err: &passcli.CLIError{ExitCode: 1, Stderr: "network down"}})
	responses["item view --output=json -- pass://share-old/item-1"] = testutil.FakeResponse{
		Err: &passcli.CLIError{ExitCode: 1, Stderr: "Reason: DeletedShare"}}
	resp := readItemState(t, "item-1", responses)
	if !resp.Diagnostics.HasError() || resp.State.Raw.IsNull() {
		t.Errorf("expected an error and the item kept in state, got: %v", resp.Diagnostics)
	}
}

func TestAliasRead_FollowsShareOfNewSession(t *testing.T) {
	r := &AliasResource{client: testutil.NewFakeClient(t, testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(newSessionVaults)},
		"item view --output=json -- pass://share-old/alias-1": {Err: forbidden},
		"item view --output=json -- pass://share-new/alias-1": {Stdout: []byte(
			`{"item": {"id": "alias-1", "share_id": "share-new", "state": "Active", "content": {"title": "a", "content": {"Alias": null}}}}`)},
		"item list --share-id=share-other --output=json": {Stdout: []byte(`{"items": []}`)},
		"item list --share-id=share-new --output=json":   {Stdout: []byte(`{"items": [{"id": "alias-1"}]}`)},
	}))}
	state := buildAliasState(t, r, "alias-1", "share-old", "pfx", "pfx@passmail.net")
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	var got AliasResourceModel
	resp.State.Get(context.Background(), &got)
	if len(resp.Diagnostics) != 0 || got.ShareID.ValueString() != "share-new" {
		t.Errorf("share_id=%q, diagnostics: %v", got.ShareID.ValueString(), resp.Diagnostics)
	}
}

func TestVaultRead_FollowsShareOfNewSession(t *testing.T) {
	r := &VaultResource{client: testutil.NewFakeClient(t, testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(newSessionVaults)},
	}))}
	state := buildVaultState(t, r, "share-old", "vault-1", "Team")
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	var got VaultResourceModel
	resp.State.Get(context.Background(), &got)
	if resp.Diagnostics.HasError() || got.ShareID.ValueString() != "share-new" || got.VaultID.ValueString() != "vault-1" {
		t.Errorf("got %+v, diagnostics: %v", got, resp.Diagnostics)
	}
}

func TestVaultMemberRead_FollowsShareOfNewSession(t *testing.T) {
	members := func(id string) testutil.FakeResponse {
		return testutil.FakeResponse{Stdout: []byte(`[{"member_share_id": "` + id + `", "email": "a@example.com", "role": "manager"}]`)}
	}
	r := &VaultMemberResource{client: testutil.NewFakeClient(t, testutil.NewFakeRunner(map[string]testutil.FakeResponse{
		"vault list": {Stdout: []byte(newSessionVaults)},
		"vault member list --share-id=share-old --output=json": {Err: forbidden},
		// Same person, other vault: must not match.
		"vault member list --share-id=share-other --output=json": members("member-2"),
		"vault member list --share-id=share-new --output=json":   members("member-1"),
	}))}
	state := buildVaultMemberState(t, r, "share-old", "a@example.com", "manager", "member-1")
	resp := &resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	var got VaultMemberResourceModel
	resp.State.Get(context.Background(), &got)
	if resp.Diagnostics.HasError() || got.ShareID.ValueString() != "share-new" || got.MemberShareID.ValueString() != "member-1" {
		t.Errorf("got %+v, diagnostics: %v", got, resp.Diagnostics)
	}
}

func TestItemModifyPlan_NewShareMustBeVisible(t *testing.T) {
	for planned, wantErr := range map[string]bool{"share-new": false, "share-other": false, "share-old": true} {
		t.Run(planned, func(t *testing.T) {
			r := &ItemResource{client: testutil.NewFakeClient(t, testutil.NewFakeRunner(map[string]testutil.FakeResponse{
				"vault list": {Stdout: []byte(newSessionVaults)},
			}))}
			state, plan := itemState(t, "item-1", "share-new"), tfsdk.Plan(itemState(t, "item-1", planned))
			resp := &resource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(context.Background(), resource.ModifyPlanRequest{State: state, Plan: plan, Config: tfsdk.Config(plan)}, resp)
			if resp.Diagnostics.HasError() != wantErr {
				t.Fatalf("HasError() = %v, want %v: %v", resp.Diagnostics.HasError(), wantErr, resp.Diagnostics)
			}
			if wantErr && !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "share-old") {
				t.Errorf("unexpected detail: %v", resp.Diagnostics)
			}
		})
	}
}
