// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"golang.org/x/mod/semver"
)

// Client provides high-level Proton Pass operations on top of pass-cli.
type Client interface {
	HealthCheck(ctx context.Context) error

	ListVaults(ctx context.Context) ([]passcli.VaultJSON, error)
	CreateVault(ctx context.Context, name string) (*passcli.VaultJSON, error)
	ReadVault(ctx context.Context, shareID string) (*passcli.VaultJSON, error)
	UpdateVault(ctx context.Context, shareID, newName string) error
	DeleteVault(ctx context.Context, shareID string) error

	AddVaultMember(ctx context.Context, shareID, email, role string) (*passcli.VaultMemberJSON, error)
	ListVaultMembers(ctx context.Context, shareID string) ([]passcli.VaultMemberJSON, error)
	ReadVaultMember(ctx context.Context, shareID, memberShareID, email string) (*passcli.VaultMemberJSON, error)
	RemoveVaultMember(ctx context.Context, shareID, memberShareID string) error
	UpdateVaultMemberRole(ctx context.Context, shareID, memberShareID, role string) error

	GetItemTOTP(ctx context.Context, itemID, shareID string) (*passcli.ItemTOTPJSON, error)
	CreateAlias(ctx context.Context, shareID, prefix string) (*passcli.AliasCreateJSON, error)

	ListItemsInVault(ctx context.Context, shareID string) ([]passcli.ItemJSON, error)
	GetItem(ctx context.Context, itemID, title, shareID string) (*passcli.ItemRawJSON, error)
	ReadItem(ctx context.Context, itemID, shareID string) (*passcli.ItemJSON, error)
	UpdateItem(ctx context.Context, itemID, shareID string, fields map[string]string) error
	DeleteItem(ctx context.Context, itemID, shareID string, destroyPermanently bool) error

	CreateItemLogin(ctx context.Context, shareID, title, username, password, email string, urls []string) (*passcli.ItemJSON, error)
	CreateItemNote(ctx context.Context, shareID, title, note string) (*passcli.ItemJSON, error)
	CreateItemCreditCard(ctx context.Context, shareID, title, cardholderName, cardNumber, cvv, expirationDate, pin string) (*passcli.ItemJSON, error)
	CreateItemWiFi(ctx context.Context, shareID, title, ssid, password, security string) (*passcli.ItemJSON, error)
	CreateItemIdentity(ctx context.Context, shareID string, templateJSON []byte) (*passcli.ItemJSON, error)
	CreateItemSSHKey(ctx context.Context, shareID, title, keyType, comment string) (*passcli.ItemJSON, error)
	CreateItemSSHKeyImport(ctx context.Context, shareID, title, privateKeyPath string) (*passcli.ItemJSON, error)
}

// MinVersion is the oldest supported pass-cli release.
const MinVersion = "v2.1.2"

// cliClient implements Client with pass-cli.
type cliClient struct {
	runner passcli.Runner
	// classifyErr turns a raw pass-cli failure into an error kind
	// (passcli.ErrNotFound, passcli.ErrAuth); nil leaves errors untouched.
	classifyErr func(*passcli.CLIError) error
}

var _ Client = (*cliClient)(nil)

// run executes pass-cli through the runner and classifies its failures.
// Every method must call it instead of c.runner.Run.
func (c *cliClient) run(ctx context.Context, args ...string) ([]byte, error) {
	stdout, _, err := c.runner.Run(ctx, args...)
	var cliErr *passcli.CLIError
	if c.classifyErr != nil && errors.As(err, &cliErr) {
		err = c.classifyErr(cliErr)
	}
	return stdout, err
}

// errorRule maps pass-cli stderr fragments (lowercase) to an error kind.
type errorRule struct {
	kind      error
	fragments []string
}

// errorRules are unambiguous stderr messages, observed on every release
// from 2.1.2 to 2.8.1. Ambiguous ones are confirmed by confirmItemGone.
var errorRules = []errorRule{
	{passcli.ErrAuth, []string{
		"requires an authenticated client", // any command without a session
	}},
	{passcli.ErrNotFound, []string{
		"reason: deletedshare",       // deleted vault: item list/create, vault member list
		"no item found with title: ", // item view by title
	}},
}

// ambiguousNotFound are stderr messages seen for deleted items and vaults, but
// also for shares another session can see or transient API errors.
var ambiguousNotFound = []string{
	"422 unprocessable entity", // deleted item: item view/update/trash/delete
	"could not find vault",     // item view in a deleted or unknown vault
	"error getting share",      // deleted or unknown vault: vault/item delete
}

func isAmbiguousNotFound(err error) bool {
	var cliErr *passcli.CLIError
	if !errors.As(err, &cliErr) {
		return false
	}
	stderr := strings.ToLower(cliErr.Stderr)
	return slices.ContainsFunc(ambiguousNotFound, func(f string) bool { return strings.Contains(stderr, f) })
}

// confirmItemGone turns an ambiguous failure into ErrNotFound only when the
// vault is reported deleted, or lists fine without the item (trashed included).
func (c *cliClient) confirmItemGone(ctx context.Context, itemID, shareID string, cause error) error {
	if !isAmbiguousNotFound(cause) {
		return cause
	}
	stdout, err := c.run(ctx, "item", "list", "--share-id="+shareID, "--output=json")
	if errors.Is(err, passcli.ErrNotFound) {
		return fmt.Errorf("%w: %w", passcli.ErrNotFound, cause)
	}
	if err != nil {
		return cause
	}
	var resp struct {
		Items []passcli.ItemRawJSON `json:"items"`
	}
	if json.Unmarshal(stdout, &resp) != nil {
		return cause
	}
	for _, item := range resp.Items {
		if item.ID == itemID {
			return cause
		}
	}
	return fmt.Errorf("%w: %w", passcli.ErrNotFound, cause)
}

// classifyByStderr builds a classifyErr function from rules, checked in order.
// A matching error is wrapped as "<kind>: <original>", so both
// errors.Is(err, kind) and errors.As(err, &cliErr) keep working.
func classifyByStderr(rules []errorRule) func(*passcli.CLIError) error {
	return func(e *passcli.CLIError) error {
		lower := strings.ToLower(e.Stderr)
		for _, rule := range rules {
			for _, fragment := range rule.fragments {
				if strings.Contains(lower, fragment) {
					return fmt.Errorf("%w: %w", rule.kind, e)
				}
			}
		}
		return e
	}
}

// NewClient returns a Client after checking the pass-cli version is supported.
func NewClient(ctx context.Context, runner passcli.Runner) (Client, error) {
	version, err := Version(ctx, runner)
	if err != nil {
		return nil, fmt.Errorf("detecting pass-cli version: %w", err)
	}
	if semver.Compare(version, MinVersion) < 0 {
		return nil, fmt.Errorf("pass-cli %s is not supported, upgrade to %s or later", version, MinVersion)
	}
	return &cliClient{runner: runner, classifyErr: classifyByStderr(errorRules)}, nil
}

// HealthCheck runs `pass-cli info`, which fails without a session.
func (c *cliClient) HealthCheck(ctx context.Context) error {
	_, err := c.run(ctx, "info")
	return err
}

// versionPattern matches a full MAJOR.MINOR.PATCH version, e.g. in
// "Proton Pass CLI 2.7.1 (cae479b)".
var versionPattern = regexp.MustCompile(`(?:^|\s)v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?)(?:\s|$)`)

// Version returns the pass-cli version as a canonical semver string (e.g. "v2.7.1"),
// suitable for use with golang.org/x/mod/semver.Compare.
func Version(ctx context.Context, runner passcli.Runner) (string, error) {
	stdout, _, err := runner.Run(ctx, "--version")
	if err != nil {
		return "", err
	}

	if m := versionPattern.FindStringSubmatch(string(stdout)); m != nil && semver.IsValid("v"+m[1]) {
		return semver.Canonical("v" + m[1]), nil
	}
	return "", fmt.Errorf("could not parse pass-cli version from %q", strings.TrimSpace(string(stdout)))
}

// --- Vault operations ---

// ListVaults returns all vaults.
func (c *cliClient) ListVaults(ctx context.Context) ([]passcli.VaultJSON, error) {
	stdout, err := c.run(ctx, "vault", "list", "--output=json")
	if err != nil {
		return nil, err
	}
	var resp struct {
		Vaults []passcli.VaultJSON `json:"vaults"`
	}
	if err := json.Unmarshal(stdout, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse vault list JSON: %w", err)
	}
	return resp.Vaults, nil
}

// CreateVault creates a new vault and returns its details.
func (c *cliClient) CreateVault(ctx context.Context, name string) (*passcli.VaultJSON, error) {
	// vault create prints the new share ID; names are not unique.
	stdout, err := c.run(ctx, "vault", "create", "--name="+name)
	if err != nil {
		return nil, fmt.Errorf("failed to create vault: %w", err)
	}
	shareID := strings.TrimSpace(string(stdout))
	if shareID == "" || strings.ContainsAny(shareID, " \t\n") {
		return nil, fmt.Errorf("pass-cli printed no share ID after creating vault %q", name)
	}
	return c.ReadVault(ctx, shareID)
}

// ReadVault reads a vault by share ID.
func (c *cliClient) ReadVault(ctx context.Context, shareID string) (*passcli.VaultJSON, error) {
	vaults, err := c.ListVaults(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range vaults {
		if v.ShareID == shareID {
			return &v, nil
		}
	}
	return nil, fmt.Errorf("vault with share_id %q: %w", shareID, passcli.ErrNotFound)
}

// UpdateVault renames a vault.
func (c *cliClient) UpdateVault(ctx context.Context, shareID, newName string) error {
	_, err := c.run(ctx, "vault", "update", "--share-id="+shareID, "--name="+newName)
	if err != nil {
		return fmt.Errorf("failed to rename vault: %w", err)
	}
	return nil
}

// DeleteVault deletes a vault.
func (c *cliClient) DeleteVault(ctx context.Context, shareID string) error {
	_, err := c.run(ctx, "vault", "delete", "--share-id="+shareID)
	if err != nil && isAmbiguousNotFound(err) {
		// Gone only if the session no longer lists it.
		if _, rerr := c.ReadVault(ctx, shareID); errors.Is(rerr, passcli.ErrNotFound) {
			err = fmt.Errorf("%w: %w", passcli.ErrNotFound, err)
		}
	}
	if err != nil {
		return fmt.Errorf("failed to delete vault: %w", err)
	}
	return nil
}

// --- Vault Member operations ---

// AddVaultMember invites a user to a vault.
func (c *cliClient) AddVaultMember(ctx context.Context, shareID, email, role string) (*passcli.VaultMemberJSON, error) {
	_, err := c.run(ctx, "vault", "share", "--share-id="+shareID, "--role="+role, email)
	if err != nil {
		if strings.Contains(err.Error(), "InvalidValue") || strings.Contains(err.Error(), "NotAllowed") {
			tflog.Warn(ctx, "API returned error during vault share, but invite was likely sent", map[string]interface{}{"error": err.Error()})
		} else {
			return nil, fmt.Errorf("failed to add member %q to vault %q: %w", email, shareID, err)
		}
	}
	// Since `vault share` may not output standard JSON directly or we need the full updated list,
	// let's fetch the member list and filter.
	members, err := c.ListVaultMembers(ctx, shareID)
	if err == nil {
		for _, m := range members {
			if strings.EqualFold(m.Email, email) {
				return &m, nil
			}
		}
	}

	// Workaround: newly invited users who haven't accepted don't appear in the list.
	// We return a synthetic ID so Terraform can track the resource state.
	return &passcli.VaultMemberJSON{
		MemberShareID: "pending-" + email,
		Email:         email,
		Role:          role,
	}, nil
}

// ListVaultMembers gets all members of a vault.
func (c *cliClient) ListVaultMembers(ctx context.Context, shareID string) ([]passcli.VaultMemberJSON, error) {
	stdout, err := c.run(ctx, "vault", "member", "list", "--share-id="+shareID, "--output=json")
	if err != nil {
		return nil, fmt.Errorf("failed to list members for vault %q: %w", shareID, err)
	}

	var members []passcli.VaultMemberJSON
	if err := json.Unmarshal(stdout, &members); err != nil {
		return nil, fmt.Errorf("failed to parse vault members JSON: %w", err)
	}

	return members, nil
}

// ReadVaultMember finds a specific member by their share ID or email.
func (c *cliClient) ReadVaultMember(ctx context.Context, shareID, memberShareID, email string) (*passcli.VaultMemberJSON, error) {
	members, err := c.ListVaultMembers(ctx, shareID)
	if err != nil {
		return nil, err
	}

	for _, m := range members {
		if m.MemberShareID == memberShareID || (email != "" && strings.EqualFold(m.Email, email)) {
			return &m, nil
		}
	}

	if strings.HasPrefix(memberShareID, "pending-") {
		// Retain the synthetic state if the user is still pending
		return &passcli.VaultMemberJSON{
			MemberShareID: memberShareID,
			Email:         strings.TrimPrefix(memberShareID, "pending-"),
			Role:          "unknown", // We might not know the exact role, but keeping state is paramount
		}, nil
	}

	return nil, fmt.Errorf("member %q in vault %q: %w", memberShareID, shareID, passcli.ErrNotFound)
}

// RemoveVaultMember removes a user from a vault.
func (c *cliClient) RemoveVaultMember(ctx context.Context, shareID, memberShareID string) error {
	if strings.HasPrefix(memberShareID, "pending-") {
		// We cannot delete a pending invite via the CLI currently
		tflog.Warn(ctx, "Skipping deletion of pending vault invite", map[string]interface{}{
			"member_share_id": memberShareID,
		})
		return nil
	}

	_, err := c.run(ctx, "vault", "member", "remove", "--share-id="+shareID, "--member-share-id="+memberShareID)
	if err != nil && isAmbiguousNotFound(err) {
		// Gone only if the vault is deleted or no longer lists the member.
		if _, rerr := c.ReadVaultMember(ctx, shareID, memberShareID, ""); errors.Is(rerr, passcli.ErrNotFound) {
			err = fmt.Errorf("%w: %w", passcli.ErrNotFound, err)
		}
	}
	if err != nil {
		return fmt.Errorf("failed to remove vault member %q: %w", memberShareID, err)
	}
	return nil
}

// UpdateVaultMemberRole updates a user's role on a vault.
func (c *cliClient) UpdateVaultMemberRole(ctx context.Context, shareID, memberShareID, role string) error {
	if strings.HasPrefix(memberShareID, "pending-") {
		tflog.Warn(ctx, "Skipping role update for pending vault invite", map[string]interface{}{
			"member_share_id": memberShareID,
		})
		return nil
	}

	_, err := c.run(ctx, "vault", "member", "update", "--share-id="+shareID, "--member-share-id="+memberShareID, "--role="+role)
	if err != nil {
		return fmt.Errorf("failed to update vault member %q role to %q: %w", memberShareID, role, err)
	}
	return nil
}

// GetItemTOTP retrieves the current TOTP code for an item.
func (c *cliClient) GetItemTOTP(ctx context.Context, itemID, shareID string) (*passcli.ItemTOTPJSON, error) {
	args := []string{"item", "totp",
		"--item-id=" + itemID,
		"--share-id=" + shareID,
		"--output=json",
	}

	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get TOTP for item %q: %w", itemID, err)
	}

	// Output maps each TOTP field name to its code, e.g. {"totp": "123456",
	// "totp_uri": "123456"} for a login (both names are the same field).
	var codes map[string]string
	if err := json.Unmarshal(stdout, &codes); err != nil {
		return nil, fmt.Errorf("failed to parse TOTP response JSON: %w", err)
	}
	for _, name := range []string{"totp", "totp_uri"} {
		if code, ok := codes[name]; ok {
			return &passcli.ItemTOTPJSON{Code: code}, nil
		}
	}
	names := slices.Sorted(maps.Keys(codes))
	if len(names) == 0 {
		return nil, fmt.Errorf("no TOTP code for item %q: %w", itemID, passcli.ErrNotFound)
	}
	return &passcli.ItemTOTPJSON{Code: codes[names[0]]}, nil
}

// CreateAlias creates a new Hide-My-Email alias.
func (c *cliClient) CreateAlias(ctx context.Context, shareID, prefix string) (*passcli.AliasCreateJSON, error) {
	args := []string{"item", "alias", "create",
		"--share-id=" + shareID,
		"--prefix=" + prefix,
		"--output=json",
	}

	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to create alias %q: %w", prefix, err)
	}

	var aliasResp passcli.AliasCreateJSON
	if err := json.Unmarshal(stdout, &aliasResp); err != nil {
		return nil, fmt.Errorf("failed to parse alias response JSON: %w", err)
	}

	return &aliasResp, nil
}

// --- Item operations ---

// ListItemsInVault lists the active items of a vault (item list includes trashed ones by default).
func (c *cliClient) ListItemsInVault(ctx context.Context, shareID string) ([]passcli.ItemJSON, error) {
	stdout, err := c.run(ctx, "item", "list", "--share-id="+shareID, "--filter-state=active", "--output=json")
	if err != nil {
		return nil, fmt.Errorf("failed to list items: %w", err)
	}
	var resp struct {
		Items []passcli.ItemRawJSON `json:"items"`
	}
	if err := json.Unmarshal(stdout, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse items JSON: %w", err)
	}
	result := make([]passcli.ItemJSON, len(resp.Items))
	for i, raw := range resp.Items {
		result[i] = passcli.FlattenItem(raw)
	}
	return result, nil
}

// GetItem returns the full raw JSON for a single item.
// It can use either itemID or title (title is less reliable if duplicates exist, but useful right after creation).
func (c *cliClient) GetItem(ctx context.Context, itemID, title, shareID string) (*passcli.ItemRawJSON, error) {
	var args []string
	if itemID != "" {
		uri := fmt.Sprintf("pass://%s/%s", shareID, itemID)
		args = []string{"item", "view", "--output=json", "--", uri}
	} else if title != "" {
		args = []string{"item", "view", "--output=json", "--share-id=" + shareID, "--item-title=" + title}
	} else {
		return nil, fmt.Errorf("must provide either itemID or title")
	}

	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get item: %w", err)
	}

	var resp passcli.ItemViewResponse
	if err := json.Unmarshal(stdout, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse item view JSON: %w", err)
	}
	return &resp.Item, nil
}

// readCreatedItem reads back the item whose ID `item create` prints on stdout.
// If the read fails, it still returns the ID so the caller can track the item.
func (c *cliClient) readCreatedItem(ctx context.Context, stdout []byte, shareID, kind string) (*passcli.ItemJSON, error) {
	itemID := strings.TrimSpace(string(stdout))
	if itemID == "" || strings.ContainsAny(itemID, " \t\n") {
		return nil, fmt.Errorf("pass-cli printed no item ID after creating %s item", kind)
	}
	item, err := c.ReadItem(ctx, itemID, shareID)
	if err != nil {
		return &passcli.ItemJSON{ItemID: itemID, ShareID: shareID}, err
	}
	return item, nil
}

// CreateItemLogin creates a new login item.
func (c *cliClient) CreateItemLogin(ctx context.Context, shareID, title, username, password, email string, urls []string) (*passcli.ItemJSON, error) {
	args := []string{"item", "create", "login",
		"--share-id=" + shareID,
		"--title=" + title,
	}
	if username != "" {
		args = append(args, "--username="+username)
	}
	if password != "" {
		args = append(args, "--password="+password)
	}
	if email != "" {
		args = append(args, "--email="+email)
	}
	for _, u := range urls {
		args = append(args, "--url="+u)
	}
	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to create login item: %w", err)
	}
	return c.readCreatedItem(ctx, stdout, shareID, "login")
}

// ReadItem reads an item by ID and share ID. Works for all item types.
func (c *cliClient) ReadItem(ctx context.Context, itemID, shareID string) (*passcli.ItemJSON, error) {
	uri := fmt.Sprintf("pass://%s/%s", shareID, itemID)
	stdout, err := c.run(ctx, "item", "view", "--output=json", "--", uri)
	if err != nil {
		err = c.confirmItemGone(ctx, itemID, shareID, err)
		return nil, fmt.Errorf("failed to read item %q: %w", itemID, err)
	}

	// item view wraps in {"item": {...}, "attachments": [...]}
	var viewResp struct {
		Item passcli.ItemRawJSON `json:"item"`
	}
	if err := json.Unmarshal(stdout, &viewResp); err != nil {
		return nil, fmt.Errorf("failed to parse item view JSON: %w", err)
	}
	if viewResp.Item.ID == "" {
		return nil, fmt.Errorf("item view returned no item for %q", itemID)
	}
	flat := passcli.FlattenItem(viewResp.Item)
	return &flat, nil
}

// UpdateItem updates an existing item using --field key=value pairs. Works for all item types.
func (c *cliClient) UpdateItem(ctx context.Context, itemID, shareID string, fields map[string]string) error {
	args := []string{"item", "update",
		"--share-id=" + shareID,
		"--item-id=" + itemID,
	}
	for k, v := range fields {
		args = append(args, "--field", fmt.Sprintf("%s=%s", k, v))
	}

	_, err := c.run(ctx, args...)
	if err != nil {
		return fmt.Errorf("failed to update item %q: %w", itemID, err)
	}
	return nil
}

// DeleteItem moves an item to the trash or deletes it permanently.
func (c *cliClient) DeleteItem(ctx context.Context, itemID, shareID string, destroyPermanently bool) error {
	cmd := "trash"
	if destroyPermanently {
		cmd = "delete"
	}
	_, err := c.run(ctx, "item", cmd, "--item-id="+itemID, "--share-id="+shareID)
	if err != nil {
		err = c.confirmItemGone(ctx, itemID, shareID, err)
		return fmt.Errorf("failed to %s item %q: %w", cmd, itemID, err)
	}
	return nil
}

// --- Item Note operations ---

// CreateItemNote creates a new note item.
func (c *cliClient) CreateItemNote(ctx context.Context, shareID, title, note string) (*passcli.ItemJSON, error) {
	args := []string{"item", "create", "note",
		"--share-id=" + shareID,
		"--title=" + title,
	}
	if note != "" {
		args = append(args, "--note="+note)
	}
	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to create note item: %w", err)
	}
	return c.readCreatedItem(ctx, stdout, shareID, "note")
}

// --- Item Credit Card operations ---

// CreateItemCreditCard creates a new credit card item.
func (c *cliClient) CreateItemCreditCard(ctx context.Context, shareID, title, cardholderName, cardNumber, cvv, expirationDate, pin string) (*passcli.ItemJSON, error) {
	args := []string{"item", "create", "credit-card",
		"--share-id=" + shareID,
		"--title=" + title,
	}
	if cardholderName != "" {
		args = append(args, "--cardholder-name="+cardholderName)
	}
	if cardNumber != "" {
		args = append(args, "--number="+cardNumber)
	}
	if cvv != "" {
		args = append(args, "--cvv="+cvv)
	}
	if expirationDate != "" {
		args = append(args, "--expiration-date="+expirationDate)
	}
	if pin != "" {
		args = append(args, "--pin="+pin)
	}
	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to create credit card item: %w", err)
	}
	return c.readCreatedItem(ctx, stdout, shareID, "credit card")
}

// --- Item WiFi operations ---

// CreateItemWiFi creates a new WiFi item.
func (c *cliClient) CreateItemWiFi(ctx context.Context, shareID, title, ssid, password, security string) (*passcli.ItemJSON, error) {
	args := []string{"item", "create", "wifi",
		"--share-id=" + shareID,
		"--title=" + title,
	}
	if ssid != "" {
		args = append(args, "--ssid="+ssid)
	}
	if password != "" {
		args = append(args, "--password="+password)
	}
	if security != "" {
		args = append(args, "--security="+security)
	}
	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to create WiFi item: %w", err)
	}
	return c.readCreatedItem(ctx, stdout, shareID, "WiFi")
}

// --- Item Identity operations ---

// CreateItemIdentity creates a new identity item from a JSON template.
func (c *cliClient) CreateItemIdentity(ctx context.Context, shareID string, templateJSON []byte) (*passcli.ItemJSON, error) {
	tmpFile, err := passcli.WriteTempFile("protonpass-identity-*.json", templateJSON)
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmpFile)

	// Extract title from template.
	var tmpl map[string]string
	if err := json.Unmarshal(templateJSON, &tmpl); err != nil {
		return nil, fmt.Errorf("failed to parse template JSON: %w", err)
	}

	stdout, err := c.run(ctx, "item", "create", "identity",
		"--share-id="+shareID,
		"--from-template="+tmpFile,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create identity item: %w", err)
	}

	return c.readCreatedItem(ctx, stdout, shareID, "identity")
}

// --- Item SSH Key operations ---

// CreateItemSSHKey creates a new SSH key item.
func (c *cliClient) CreateItemSSHKey(ctx context.Context, shareID, title, keyType, comment string) (*passcli.ItemJSON, error) {
	args := []string{"item", "create", "ssh-key", "generate",
		"--share-id=" + shareID,
		"--title=" + title,
	}
	if keyType != "" {
		args = append(args, "--key-type="+keyType)
	}
	if comment != "" {
		args = append(args, "--comment="+comment)
	}
	stdout, err := c.run(ctx, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SSH key item: %w", err)
	}
	return c.readCreatedItem(ctx, stdout, shareID, "SSH key")
}

// CreateItemSSHKeyImport imports an SSH key from a private key file.
func (c *cliClient) CreateItemSSHKeyImport(ctx context.Context, shareID, title, privateKeyPath string) (*passcli.ItemJSON, error) {
	stdout, err := c.run(ctx, "item", "create", "ssh-key", "import",
		"--share-id="+shareID,
		"--title="+title,
		"--from-private-key="+privateKeyPath,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to import SSH key item: %w", err)
	}
	return c.readCreatedItem(ctx, stdout, shareID, "SSH key")
}
