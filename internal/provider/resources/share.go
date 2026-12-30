// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package resources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
)

// followShare calls read with the share ID in state. If that fails because the
// state was written by a session with other share IDs, it calls read again with
// the one locate returns.
func followShare[T any](shareID string, read func(shareID string) (T, error), locate func() (string, error)) (T, string, error) {
	result, err := read(shareID)
	if err == nil || passcli.IsAuthError(err) {
		return result, shareID, err
	}
	current, locateErr := locate()
	switch {
	case locateErr == nil && current == shareID:
		return result, shareID, err // the share is fine: a genuine failure
	case locateErr == nil:
		result, err = read(current)
		return result, current, err
	case passcli.IsNotFound(locateErr):
		return result, shareID, fmt.Errorf("%w (the current pass-cli session does not see share ID %q, nor this object in another vault)", err, shareID)
	default:
		// Not wrapping err: it may be a not-found, which is unconfirmed here.
		return result, shareID, fmt.Errorf("%v; searching the other vaults failed: %w", err, locateErr)
	}
}

// readItemFollowingShare reads an item; its ShareID is the one to keep in state.
func readItemFollowingShare(ctx context.Context, c client.Client, itemID, shareID string) (*passcli.ItemJSON, error) {
	item, current, err := followShare(shareID,
		func(s string) (*passcli.ItemJSON, error) { return c.ReadItem(ctx, itemID, s) },
		func() (string, error) { return c.LocateItem(ctx, itemID, shareID) })
	if err != nil {
		return nil, err
	}
	if current != shareID {
		item.ShareID = current
	}
	return item, nil
}

// checkNewShareVisible rejects a plan that changes share_id to one the session
// does not see, e.g. hardcoded from another session: the replacement would
// destroy the object, then fail to create it.
func checkNewShareVisible(ctx context.Context, c client.Client, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if c == nil || req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var planned, current types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("share_id"), &planned)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("share_id"), &current)...)
	if resp.Diagnostics.HasError() || planned.IsUnknown() || planned.Equal(current) {
		return
	}
	if _, err := c.ReadVault(ctx, planned.ValueString()); passcli.IsNotFound(err) {
		resp.Diagnostics.AddAttributeError(path.Root("share_id"), "Share ID not visible",
			fmt.Sprintf("The current pass-cli session sees no vault with share ID %q. Share IDs differ between sessions: "+
				"use the protonpass_vault data source, by name or vault_id, instead of a hardcoded share ID. "+
				"The current share ID of this resource is %q.", planned.ValueString(), current.ValueString()))
	} else if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("share_id"), "Failed to check the new share ID", err.Error())
	}
}
