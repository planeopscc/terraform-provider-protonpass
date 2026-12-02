// Copyright (c) PlaneOpsCc
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli"
	"github.com/planeopscc/terraform-provider-protonpass/internal/passcli/client"
	"github.com/planeopscc/terraform-provider-protonpass/internal/provider/datasources"
	"github.com/planeopscc/terraform-provider-protonpass/internal/provider/resources"
)

var _ provider.Provider = &ProtonPassProvider{}

// ProtonPassProvider implements the Proton Pass Terraform provider.
type ProtonPassProvider struct {
	version string
}

// ProtonPassProviderModel describes the provider configuration.
type ProtonPassProviderModel struct {
	CLIPath     types.String `tfsdk:"cli_path"`
	Timeout     types.Int64  `tfsdk:"timeout"`
	AgentReason types.String `tfsdk:"agent_reason"`
}

func (p *ProtonPassProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "protonpass"
	resp.Version = p.version
}

func (p *ProtonPassProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Terraform provider for Proton Pass. Manages vaults and items via the pass-cli.",
		Attributes: map[string]schema.Attribute{
			"cli_path": schema.StringAttribute{
				MarkdownDescription: "Path to the pass-cli binary. Default: 'pass-cli' (from PATH).",
				Optional:            true,
			},
			"timeout": schema.Int64Attribute{
				MarkdownDescription: "Timeout in seconds for CLI commands. Default: 30.",
				Optional:            true,
			},
			"agent_reason": schema.StringAttribute{
				MarkdownDescription: "Reason string passed as `PROTON_PASS_AGENT_REASON` to pass-cli. " +
					"Required when using agent tokens (pass-cli v2.1.0+). " +
					"Must be between 1 and 300 characters. " +
					"If `PROTON_PASS_AGENT_REASON` is already set in the environment, " +
					"this value takes priority.",
				Optional: true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 300),
				},
			},
		},
	}
}

func (p *ProtonPassProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data ProtonPassProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	cliPath := "pass-cli"
	if !data.CLIPath.IsNull() && !data.CLIPath.IsUnknown() {
		cliPath = data.CLIPath.ValueString()
	}

	timeout := 30 * time.Second
	if !data.Timeout.IsNull() && !data.Timeout.IsUnknown() {
		timeout = time.Duration(data.Timeout.ValueInt64()) * time.Second
	}

	tflog.Info(ctx, "configuring protonpass provider", map[string]interface{}{
		"pass_cli_path": cliPath,
		"timeout":       timeout.String(),
	})

	var runner passcli.Runner
	if !data.AgentReason.IsNull() && !data.AgentReason.IsUnknown() {
		runner = passcli.NewExecRunnerWithEnv(cliPath, timeout,
			[]string{"PROTON_PASS_AGENT_REASON=" + data.AgentReason.ValueString()})
	} else {
		runner = passcli.NewExecRunner(cliPath, timeout)
	}
	c, err := client.NewClient(ctx, runner)
	if err != nil {
		resp.Diagnostics.AddError(
			"Proton Pass CLI Not Available",
			fmt.Sprintf("pass-cli at %q is missing, unreadable or too old. "+
				"Ensure pass-cli >= 2.1.2 is installed at this path.\n\nError: %s", cliPath, err),
		)
		return
	}

	if err := c.HealthCheck(ctx); err != nil {
		resp.Diagnostics.AddError(
			"Proton Pass CLI Not Ready",
			fmt.Sprintf("Could not verify pass-cli session. "+
				"Ensure you are logged in (pass-cli login).\n\nError: %s", err),
		)
		return
	}

	resp.DataSourceData = c
	resp.ResourceData = c
}

func (p *ProtonPassProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		resources.NewVaultResource,
		resources.NewItemResource,
		resources.NewVaultMemberResource,
		resources.NewAliasResource,
	}
}

func (p *ProtonPassProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		datasources.NewVaultsDataSource,
		datasources.NewVaultDataSource,
		datasources.NewItemsDataSource,
		datasources.NewItemDataSource,
		datasources.NewTotpDataSource,
	}
}

// New creates a new provider factory.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ProtonPassProvider{
			version: version,
		}
	}
}
