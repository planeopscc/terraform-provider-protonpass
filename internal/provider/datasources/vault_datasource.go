// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package datasources

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
)

var _ datasource.DataSource = &VaultDataSource{}

// VaultDataSource looks up a single vault by its name.
type VaultDataSource struct {
	client client.Client
}

func NewVaultDataSource() datasource.DataSource { return &VaultDataSource{} }

func (d *VaultDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vault"
}

func (d *VaultDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up a single Proton Pass vault by name. Fails if no vault, or more than one vault, has that name.",
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{
				MarkdownDescription: "Exact name of the vault to look up (case-sensitive).",
				Required:            true,
			},
			"share_id": schema.StringAttribute{
				MarkdownDescription: "Share ID of the vault.",
				Computed:            true,
			},
			"vault_id": schema.StringAttribute{
				MarkdownDescription: "Vault ID.",
				Computed:            true,
			},
		},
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
	// Read the user's configuration (only "name" is set at this point).
	var data VaultDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := data.Name.ValueString()

	vaults, err := d.client.ListVaults(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Failed to list vaults", err.Error())
		return
	}

	// Collect every vault whose name matches: names are not unique in Proton Pass.
	var matches []VaultDataModel
	for _, v := range vaults {
		if v.Name == name {
			matches = append(matches, VaultDataModel{
				ShareID: types.StringValue(v.ShareID),
				VaultID: types.StringValue(v.VaultID),
				Name:    types.StringValue(v.Name),
			})
		}
	}

	switch len(matches) {
	case 0:
		resp.Diagnostics.AddError("Vault not found", fmt.Sprintf("No vault named %q was found.", name))
		return
	case 1:
		resp.Diagnostics.Append(resp.State.Set(ctx, &matches[0])...)
	default:
		ids := make([]string, len(matches))
		for i, m := range matches {
			ids[i] = m.ShareID.ValueString()
		}
		resp.Diagnostics.AddError("Multiple vaults found",
			fmt.Sprintf("%d vaults are named %q (share IDs: %s). Rename them so the name is unique, or use the protonpass_vaults data source and filter by share_id.",
				len(matches), name, strings.Join(ids, ", ")))
	}
}
