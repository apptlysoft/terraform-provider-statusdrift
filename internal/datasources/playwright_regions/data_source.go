package playwright_regions

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

var _ datasource.DataSource = &playwrightRegionsDataSource{}

type playwrightRegionsDataSource struct {
	client *apiclient.Client
}

type playwrightRegionsDataSourceModel struct {
	ID        types.String   `tfsdk:"id"`
	Regions   []regionModel  `tfsdk:"regions"`
	Runtime   types.String   `tfsdk:"runtime"`
	Runtimes  []runtimeModel `tfsdk:"runtimes"`
	Intervals types.List     `tfsdk:"intervals"`
}

type runtimeModel struct {
	ID           types.String `tfsdk:"id"`
	Playwright   types.String `tfsdk:"playwright"`
	Node         types.String `tfsdk:"node"`
	Status       types.String `tfsdk:"status"`
	DeprecatedAt types.String `tfsdk:"deprecated_at"`
	EndOfLife    types.String `tfsdk:"end_of_life"`
	Default      types.Bool   `tfsdk:"default"`
}

type regionModel struct {
	Code        types.String `tfsdk:"code"`
	Name        types.String `tfsdk:"name"`
	RetryRegion types.String `tfsdk:"retry_region"`
}

func NewDataSource() datasource.DataSource {
	return &playwrightRegionsDataSource{}
}

func (d *playwrightRegionsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_playwright_regions"
}

func (d *playwrightRegionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches the regions a PLAYWRIGHT monitor (a browser check) can run in (the playwright.region of statusdrift_monitor), with the runtimes a check can run on (playwright.runtime) and the intervals a check can have.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Placeholder ID for Terraform state.",
				Computed:    true,
			},
			"regions": schema.ListNestedAttribute{
				Description: "List of browser check regions.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"code": schema.StringAttribute{
							Description: "The region code, used as playwright.region (e.g. \"eu-central-1\").",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "The name of the region (e.g. \"Frankfurt, DE\").",
							Computed:    true,
						},
						"retry_region": schema.StringAttribute{
							Description: "The code of the region a failed run is tried again from, before the check counts as failed.",
							Computed:    true,
						},
					},
				},
			},
			"runtime": schema.StringAttribute{
				Description: "The default runtime: the one a new browser check gets when it names none (e.g. \"2027.02\").",
				Computed:    true,
			},
			"runtimes": schema.ListNestedAttribute{
				Description: "The runtimes a browser check can run on, newest first. A runtime is a pinned set of Playwright and Node versions. A check stays on its runtime until it is changed; a deprecated runtime keeps running, and can be chosen, until its end of life, after which checks still on it move to the default runtime.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Description: "The runtime ID, used as playwright.runtime (e.g. \"2027.02\").",
							Computed:    true,
						},
						"playwright": schema.StringAttribute{
							Description: "The Playwright version (e.g. \"1.66.0\").",
							Computed:    true,
						},
						"node": schema.StringAttribute{
							Description: "The Node.js major version (e.g. \"26\").",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "current or deprecated.",
							Computed:    true,
						},
						"deprecated_at": schema.StringAttribute{
							Description: "The day (YYYY-MM-DD) the runtime is deprecated from. Null when none is set.",
							Computed:    true,
						},
						"end_of_life": schema.StringAttribute{
							Description: "The last day (YYYY-MM-DD) the runtime runs. Null when none is set.",
							Computed:    true,
						},
						"default": schema.BoolAttribute{
							Description: "Whether this is the runtime a new check gets when it names none.",
							Computed:    true,
						},
					},
				},
			},
			"intervals": schema.ListAttribute{
				Description: "The intervals a PLAYWRIGHT monitor can have, in minutes. The plan sets the shortest one an organization can use.",
				Computed:    true,
				ElementType: types.Int64Type,
			},
		},
	}
}

func (d *playwrightRegionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*apiclient.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *apiclient.Client, got: %T.", req.ProviderData),
		)
		return
	}
	d.client = client
}

func (d *playwrightRegionsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	result, err := d.client.ListPlaywrightRegions()
	if err != nil {
		resp.Diagnostics.AddError("Error listing browser check regions", err.Error())
		return
	}

	intervals, diags := types.ListValueFrom(ctx, types.Int64Type, append([]int{}, result.Intervals...))
	resp.Diagnostics.Append(diags...)

	state := playwrightRegionsDataSourceModel{
		ID:        types.StringValue("placeholder"),
		Regions:   make([]regionModel, len(result.Regions)),
		Runtime:   types.StringValue(result.Runtime),
		Runtimes:  make([]runtimeModel, len(result.Runtimes)),
		Intervals: intervals,
	}
	for i, runtime := range result.Runtimes {
		state.Runtimes[i] = runtimeModel{
			ID:           types.StringValue(runtime.ID),
			Playwright:   types.StringValue(runtime.Playwright),
			Node:         types.StringValue(runtime.Node),
			Status:       types.StringValue(runtime.Status),
			DeprecatedAt: helpers.StringValue(runtime.DeprecatedAt),
			EndOfLife:    helpers.StringValue(runtime.EndOfLife),
			Default:      types.BoolValue(runtime.Default),
		}
	}
	for i, region := range result.Regions {
		state.Regions[i] = regionModel{
			Code:        types.StringValue(region.Code),
			Name:        types.StringValue(region.Name),
			RetryRegion: types.StringValue(region.RetryRegion),
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
