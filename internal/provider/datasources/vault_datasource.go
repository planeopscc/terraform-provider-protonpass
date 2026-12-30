// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package datasources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
)

var _ datasource.DataSource = &VaultDataSource{}
var _ datasource.DataSourceWithConfigValidators = &VaultDataSource{}

// VaultDataSource looks up a single vault by its name, vault ID or share ID.
type VaultDataSource struct {
	client client.Client
}

func NewVaultDataSource() datasource.DataSource { return &VaultDataSource{} }

func (d *VaultDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vault"
}

func (d *VaultDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a single Proton Pass vault by name, vault ID or share ID. Exactly one of `name`, `vault_id` and `share_id` must be set. Fails if no vault matches, or if more than one vault has the given name.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the vault. When set, the vault with exactly this name (case-sensitive) is looked up.",
				Optional:            true,
				Computed:            true,
			},
			"share_id": schema.StringAttribute{
				MarkdownDescription: "Share ID giving the current `pass-cli` session access to the vault. When set, the vault with this share ID is looked up. Another session can see the same vault under a different share ID: prefer `name` or `vault_id` over a hardcoded share ID.",
				Optional:            true,
				Computed:            true,
			},
			"vault_id": schema.StringAttribute{
				MarkdownDescription: "Internal vault ID. Unlike `share_id`, it identifies the vault itself. When set, the vault with this ID is looked up.",
				Optional:            true,
				Computed:            true,
			},
		},
	}
}

func (d *VaultDataSource) ConfigValidators(ctx context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("name"), path.MatchRoot("vault_id"), path.MatchRoot("share_id")),
	}
}

func (d *VaultDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type", fmt.Sprintf("Expected client.Client, got: %T.", req.ProviderData))
		return
	}
	d.client = c
}

func (d *VaultDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	// Read the user's configuration (exactly one attribute is set).
	var data VaultDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var matches func(v passcli.VaultJSON) bool
	var criterion string
	switch {
	case !data.VaultID.IsNull():
		id := data.VaultID.ValueString()
		matches = func(v passcli.VaultJSON) bool { return v.VaultID == id }
		criterion = fmt.Sprintf("vault ID %q", id)
	case !data.ShareID.IsNull():
		id := data.ShareID.ValueString()
		matches = func(v passcli.VaultJSON) bool { return v.ShareID == id }
		criterion = fmt.Sprintf("share ID %q", id)
	default:
		name := data.Name.ValueString()
		matches = func(v passcli.VaultJSON) bool { return v.Name == name }
		criterion = fmt.Sprintf("name %q", name)
	}

	vaults, err := d.client.ListVaults(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list vaults", err.Error())
		return
	}

	// Collect every match: names are not unique in Proton Pass.
	var found []passcli.VaultJSON
	for _, v := range vaults {
		if matches(v) {
			found = append(found, v)
		}
	}

	switch len(found) {
	case 0:
		resp.Diagnostics.AddError("Vault not found", fmt.Sprintf("The current pass-cli session sees no vault with %s.", criterion))
	case 1:
		resp.Diagnostics.Append(resp.State.Set(ctx, &VaultDataModel{
			ShareID: types.StringValue(found[0].ShareID),
			VaultID: types.StringValue(found[0].VaultID),
			Name:    types.StringValue(found[0].Name),
		})...)
	default:
		ids := make([]string, len(found))
		for i, v := range found {
			ids[i] = v.VaultID
		}
		resp.Diagnostics.AddError("Multiple vaults found",
			fmt.Sprintf("%d vaults have %s (vault IDs: %s). Set vault_id to select one of them.",
				len(found), criterion, strings.Join(ids, ", ")))
	}
}
