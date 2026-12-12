// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package datasources

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
)

var _ datasource.DataSource = &ItemsDataSource{}

type ItemsDataSource struct {
	client client.Client
}

type ItemsDataSourceModel struct {
	ShareID types.String    `tfsdk:"share_id"`
	Type    types.String    `tfsdk:"type"`
	Items   []ItemDataModel `tfsdk:"items"`
}

type ItemDataModel struct {
	ItemID     types.String `tfsdk:"item_id"`
	ShareID    types.String `tfsdk:"share_id"`
	Title      types.String `tfsdk:"title"`
	Type       types.String `tfsdk:"type"`
	CreateTime types.String `tfsdk:"create_time"`
	ModifyTime types.String `tfsdk:"modify_time"`
}

func NewItemsDataSource() datasource.DataSource {
	return &ItemsDataSource{}
}

func (d *ItemsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_items"
}

func (d *ItemsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the active (not trashed) items of a Proton Pass vault.",
		Attributes: map[string]schema.Attribute{
			"share_id": schema.StringAttribute{
				MarkdownDescription: "Share ID of the vault to list items from.",
				Required:            true,
			},
			"type": schema.StringAttribute{
				MarkdownDescription: "Filter items by type (e.g., login, note, credit-card, wifi, identity, ssh-key).",
				Optional:            true,
			},
			"items": schema.ListNestedAttribute{
				MarkdownDescription: "List of items in the vault.",
				Computed:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"item_id":     schema.StringAttribute{Computed: true, MarkdownDescription: "Unique identifier of the item."},
						"share_id":    schema.StringAttribute{Computed: true, MarkdownDescription: "Share ID of the vault."},
						"title":       schema.StringAttribute{Computed: true, MarkdownDescription: "Title of the item."},
						"type":        schema.StringAttribute{Computed: true, MarkdownDescription: "Type of the item."},
						"create_time": schema.StringAttribute{Computed: true, MarkdownDescription: "Creation timestamp."},
						"modify_time": schema.StringAttribute{Computed: true, MarkdownDescription: "Last modification timestamp."},
					},
				},
			},
		},
	}
}

func (d *ItemsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *ItemsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ItemsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	items, err := d.client.ListItemsInVault(ctx, data.ShareID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Failed to list items", err.Error())
		return
	}

	filterType := data.Type.ValueString()

	result := make([]ItemDataModel, 0, len(items))
	for _, item := range items {
		if filterType != "" && item.Type != filterType {
			continue
		}

		result = append(result, ItemDataModel{
			ItemID:     types.StringValue(item.ItemID),
			ShareID:    types.StringValue(item.ShareID),
			Title:      types.StringValue(item.Title),
			Type:       types.StringValue(item.Type),
			CreateTime: types.StringValue(item.CreateTime),
			ModifyTime: types.StringValue(item.ModifyTime),
		})
	}
	data.Items = result

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
