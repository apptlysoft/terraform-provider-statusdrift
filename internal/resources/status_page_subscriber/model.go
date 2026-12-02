package status_page_subscriber

import "github.com/hashicorp/terraform-plugin-framework/types"

type StatusPageSubscriberModel struct {
	ID                  types.Int64  `tfsdk:"id"`
	StatusPageID        types.Int64  `tfsdk:"status_page_id"`
	Channel             types.String `tfsdk:"channel"`
	Target              types.String `tfsdk:"target"`
	Label               types.String `tfsdk:"label"`
	ContactEmail        types.String `tfsdk:"contact_email"`
	ComponentMonitorIDs types.Set    `tfsdk:"component_monitor_ids"`
	ComponentItemIDs    types.Set    `tfsdk:"component_item_ids"`
	Status              types.String `tfsdk:"status"`
	WebhookSecret       types.String `tfsdk:"webhook_secret"`
}
