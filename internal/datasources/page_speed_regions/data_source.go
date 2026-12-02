package page_speed_regions

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
)

var _ datasource.DataSource = &pageSpeedRegionsDataSource{}

type pageSpeedRegionsDataSource struct {
	client *apiclient.Client
}

type pageSpeedRegionsDataSourceModel struct {
	ID      types.String  `tfsdk:"id"`
	Regions []regionModel `tfsdk:"regions"`
}

type regionModel struct {
	Code types.String `tfsdk:"code"`
	Name types.String `tfsdk:"name"`
}

func NewDataSource() datasource.DataSource {
	return &pageSpeedRegionsDataSource{}
}

func (d *pageSpeedRegionsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_page_speed_regions"
}

func (d *pageSpeedRegionsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches the regions a PAGESPEED monitor can be audited from (the page_speed.region of statusdrift_monitor).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Placeholder ID for Terraform state.",
				Computed:    true,
			},
			"regions": schema.ListNestedAttribute{
				Description: "List of page speed regions.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"code": schema.StringAttribute{
							Description: "The region code, used as page_speed.region (e.g. \"eu-central-1\").",
							Computed:    true,
						},
						"name": schema.StringAttribute{
							Description: "The name of the region (e.g. \"Frankfurt, DE\").",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *pageSpeedRegionsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *pageSpeedRegionsDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	regions, err := d.client.ListPageSpeedRegions()
	if err != nil {
		resp.Diagnostics.AddError("Error listing page speed regions", err.Error())
		return
	}

	state := pageSpeedRegionsDataSourceModel{
		ID:      types.StringValue("placeholder"),
		Regions: make([]regionModel, len(regions)),
	}
	for i, region := range regions {
		state.Regions[i] = regionModel{
			Code: types.StringValue(region.Code),
			Name: types.StringValue(region.Name),
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
