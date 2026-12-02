package incident

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type IncidentModel struct {
	ID                types.Int64  `tfsdk:"id"`
	MonitorID         types.Int64  `tfsdk:"monitor_id"`
	StatusPageID      types.Int64  `tfsdk:"status_page_id"`
	Title             types.String `tfsdk:"title"`
	Components        types.Set    `tfsdk:"component"`
	Message           types.String `tfsdk:"message"`
	Priority          types.String `tfsdk:"priority"`
	NotifySubscribers types.Bool   `tfsdk:"notify_subscribers"`
	Resolved          types.Bool   `tfsdk:"resolved"`
}

// ComponentModel is a manual status page component a status page incident
// affects.
type ComponentModel struct {
	ItemID types.Int64  `tfsdk:"item_id"`
	Status types.String `tfsdk:"status"`
}

var componentAttrTypes = map[string]attr.Type{
	"item_id": types.Int64Type,
	"status":  types.StringType,
}

var componentObjectType = types.ObjectType{AttrTypes: componentAttrTypes}
