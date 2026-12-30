// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
)

// A share ID identifies a session's access to a vault, not the vault: another
// session sees the same vault, items and members under a different one. The
// Locate methods find the share ID to use in the current session. They return
// shareID itself while the session still sees it, and ErrNotFound only when
// every visible vault was checked.

// LocateItem returns the share ID under which the session sees an item.
func (c *cliClient) LocateItem(ctx context.Context, itemID, shareID string) (string, error) {
	vaults, visible, err := c.listVaultsAndCheck(ctx, shareID)
	if err != nil || visible {
		return shareID, err
	}
	c.itemSharesMu.Lock()
	defer c.itemSharesMu.Unlock()
	// Indexed once: after a session change, every item needs it.
	if c.itemShares == nil {
		index := map[string]string{}
		for _, v := range vaults {
			ids, err := c.listItemIDs(ctx, v.ShareID)
			if err != nil {
				return "", fmt.Errorf("failed to search vault %q for item %q: %w", v.Name, itemID, err)
			}
			for _, id := range ids {
				index[id] = v.ShareID
			}
		}
		c.itemShares = index
	}
	if found, ok := c.itemShares[itemID]; ok {
		return found, nil
	}
	return "", fmt.Errorf("item %q in the vaults of this session: %w", itemID, passcli.ErrNotFound)
}

// LocateVaultMember returns the share ID under which the session sees the
// vault that has the given member.
func (c *cliClient) LocateVaultMember(ctx context.Context, shareID, memberShareID string) (string, error) {
	vaults, visible, err := c.listVaultsAndCheck(ctx, shareID)
	if err != nil || visible {
		return shareID, err
	}
	var failed error
	for _, v := range vaults {
		members, err := c.ListVaultMembers(ctx, v.ShareID)
		if err != nil {
			failed = err // e.g. no right to list members: another vault may match
			continue
		}
		for _, m := range members {
			if m.MemberShareID == memberShareID {
				return v.ShareID, nil
			}
		}
	}
	if failed != nil && !errors.Is(failed, passcli.ErrNotFound) {
		return "", failed
	}
	return "", fmt.Errorf("member %q in the vaults of this session: %w", memberShareID, passcli.ErrNotFound)
}

func (c *cliClient) listVaultsAndCheck(ctx context.Context, shareID string) (vaults []passcli.VaultJSON, visible bool, err error) {
	vaults, err = c.ListVaults(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, v := range vaults {
		if v.ShareID == shareID {
			return vaults, true, nil
		}
	}
	return vaults, false, nil
}

// listItemIDs lists the IDs of all items of a vault, trashed ones included.
func (c *cliClient) listItemIDs(ctx context.Context, shareID string) ([]string, error) {
	stdout, err := c.run(ctx, "item", "list", "--share-id="+shareID, "--output=json")
	if errors.Is(err, passcli.ErrNotFound) {
		return nil, nil // vault deleted since it was listed
	}
	if err != nil {
		return nil, err
	}
	var resp struct {
		Items *[]passcli.ItemRawJSON `json:"items"`
	}
	if err := json.Unmarshal(stdout, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse items JSON: %w", err)
	}
	if resp.Items == nil {
		return nil, fmt.Errorf("item list returned no items array")
	}
	ids := make([]string, len(*resp.Items))
	for i, item := range *resp.Items {
		ids[i] = item.ID
	}
	return ids, nil
}
