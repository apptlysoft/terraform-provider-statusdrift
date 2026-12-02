package status_page_section_item

import "github.com/hashicorp/terraform-plugin-framework/types"

type StatusPageSectionItemModel struct {
	ID            types.Int64  `tfsdk:"id"`
	StatusPageID  types.Int64  `tfsdk:"status_page_id"`
	SectionID     types.Int64  `tfsdk:"section_id"`
	Type          types.String `tfsdk:"type"`
	MonitorID     types.Int64  `tfsdk:"monitor_id"`
	DisplayName   types.String `tfsdk:"display_name"`
	StartDate     types.String `tfsdk:"start_date"`
	Position      types.Int64  `tfsdk:"position"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	Status        types.String `tfsdk:"status"`
	EffectiveName types.String `tfsdk:"effective_name"`
}
