package status_page_section_item

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

const (
	typeMonitor   = "monitor"
	typeComponent = "component"
)

var (
	_ resource.Resource                   = &statusPageSectionItemResource{}
	_ resource.ResourceWithImportState    = &statusPageSectionItemResource{}
	_ resource.ResourceWithValidateConfig = &statusPageSectionItemResource{}
	_ resource.ResourceWithModifyPlan     = &statusPageSectionItemResource{}
)

type statusPageSectionItemResource struct {
	client *apiclient.Client
}

func NewResource() resource.Resource {
	return &statusPageSectionItemResource{}
}

func (r *statusPageSectionItemResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page_section_item"
}

func (r *statusPageSectionItemResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an item within a StatusDrift status page section: a monitor, or a manual component whose status is set by hand (a service with no monitor, such as a third-party provider).",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description: "The unique identifier of the section item.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"status_page_id": schema.Int64Attribute{
				Description: "The ID of the status page the section belongs to.",
				Required:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"section_id": schema.Int64Attribute{
				Description: "The ID of the section this item belongs to.",
				Required:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"type": schema.StringAttribute{
				Description: "What the item shows: monitor (needs monitor_id), or component for a manual component with no monitor (needs display_name). Cannot be changed after creation. Defaults to monitor.",
				Optional:    true,
				Computed:    true,
				Default:     stringdefault.StaticString(typeMonitor),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(typeMonitor, typeComponent),
				},
			},
			"monitor_id": schema.Int64Attribute{
				Description: "The ID of the monitor to display. Required when type is monitor, not allowed when type is component. Page speed monitors cannot be shown on a status page.",
				Optional:    true,
			},
			"display_name": schema.StringAttribute{
				Description: "The name shown on the page. Optional for a monitor (its own name is used when empty), required for a manual component.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 255),
				},
			},
			"start_date": schema.StringAttribute{
				Description: "For a manual component: the day its service started (YYYY-MM-DD). Its history bars and uptime count from this day; days before it show no data. When not set, the history starts on the day the item was added. Not allowed for a monitor item.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.RegexMatches(
						regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`),
						"must be a date in the format YYYY-MM-DD",
					),
				},
			},
			"position": schema.Int64Attribute{
				Description: "The display position of the item within the section (0 or greater). When not set, a new item is added at the end.",
				Optional:    true,
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
				Validators: []validator.Int64{
					int64validator.AtLeast(0),
				},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the item is shown on the page.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"status": schema.StringAttribute{
				Description: "The status of a manual component. Valid values: operational, maintenance, degraded, partial_outage, major_outage. Leave it unset to only read the current status: it also changes when the status is set in the app or by a status page incident (statusdrift_incident), and a configured value is enforced on every apply. Not allowed for a monitor item, whose status comes from its monitor.",
				Optional:    true,
				Computed:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("operational", "maintenance", "degraded", "partial_outage", "major_outage"),
				},
			},
			"effective_name": schema.StringAttribute{
				Description: "The name shown on the page: the display name, or the monitor name.",
				Computed:    true,
			},
		},
	}
}

// ValidateConfig checks the attributes that belong to each item type.
func (r *statusPageSectionItemResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data StatusPageSectionItemModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.Type.IsUnknown() {
		return
	}

	itemType := typeMonitor
	if !data.Type.IsNull() {
		itemType = data.Type.ValueString()
	}

	if itemType == typeComponent {
		if data.DisplayName.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("display_name"),
				"Missing Required Attribute",
				"The 'display_name' attribute is required for a manual component (type \"component\").",
			)
		}
		if !data.MonitorID.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("monitor_id"),
				"Unsupported Attribute",
				"A manual component (type \"component\") has no monitor. Remove 'monitor_id', or use type \"monitor\".",
			)
		}
		return
	}

	if data.MonitorID.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("monitor_id"),
			"Missing Required Attribute",
			"The 'monitor_id' attribute is required for a monitor item (type \"monitor\").",
		)
	}
	if !data.StartDate.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("start_date"),
			"Unsupported Attribute",
			"The 'start_date' attribute is only used for a manual component (type \"component\").",
		)
	}
	if !data.Status.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("status"),
			"Unsupported Attribute",
			"The 'status' attribute is only used for a manual component (type \"component\"). The status of a monitor item comes from its monitor.",
		)
	}
}

// ModifyPlan keeps the planned values of the read-only parts of the item
// stable. The status of a monitor item is always null, which
// UseStateForUnknown would not carry over, so it is handled here.
func (r *statusPageSectionItemResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	// Nothing to do when the resource is being destroyed.
	if req.Plan.Raw.IsNull() {
		return
	}

	var config, plan StatusPageSectionItemModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var state StatusPageSectionItemModel
	isNew := req.State.Raw.IsNull()
	if !isNew {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
		// A change of page, section or type replaces the item.
		isNew = !plan.StatusPageID.Equal(state.StatusPageID) ||
			!plan.SectionID.Equal(state.SectionID) ||
			!plan.Type.Equal(state.Type)
	}

	// A new item: a monitor item never has a status of its own.
	if isNew {
		if !plan.Type.IsUnknown() && plan.Type.ValueString() == typeMonitor {
			resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("status"), types.StringNull())...)
		}
		return
	}

	// Status not configured: it stays whatever it is.
	if config.Status.IsNull() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("status"), state.Status)...)
	}

	// The name on the page only changes with the display name or the monitor.
	if plan.DisplayName.Equal(state.DisplayName) && plan.MonitorID.Equal(state.MonitorID) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("effective_name"), state.EffectiveName)...)
	}
}

func (r *statusPageSectionItemResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*apiclient.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *apiclient.Client, got: %T.", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *statusPageSectionItemResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan StatusPageSectionItemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(plan.StatusPageID.ValueInt64())
	sectionID := int(plan.SectionID.ValueInt64())
	wantedStatus := plan.Status

	tflog.Debug(ctx, "Creating status page section item", map[string]interface{}{
		"status_page_id": statusPageID,
		"section_id":     sectionID,
		"type":           plan.Type.ValueString(),
	})

	item, err := r.client.CreateStatusPageSectionItem(statusPageID, sectionID, modelToInput(&plan))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Status Page Section Item",
			fmt.Sprintf("Could not create status page section item: %s", err),
		)
		return
	}
	apiToModel(item, &plan)

	// A new component starts operational; set the configured status if it differs.
	if statusNeedsSetting(wantedStatus, item) {
		updated, err := r.client.SetStatusPageComponentStatus(statusPageID, sectionID, item.ID, wantedStatus.ValueString())
		if err != nil {
			// The item exists: keep it in state so it is not created twice.
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.AddError(
				"Error Setting Component Status",
				fmt.Sprintf("The item was created, but its status could not be set: %s", err),
			)
			return
		}
		apiToModel(updated, &plan)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageSectionItemResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state StatusPageSectionItemModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(state.StatusPageID.ValueInt64())
	sectionID := int(state.SectionID.ValueInt64())
	id := int(state.ID.ValueInt64())

	item, err := r.client.GetStatusPageSectionItem(statusPageID, sectionID, id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			tflog.Warn(ctx, "Status page section item not found, removing from state", map[string]interface{}{
				"status_page_id": statusPageID,
				"section_id":     sectionID,
				"id":             id,
			})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Status Page Section Item",
			fmt.Sprintf("Could not read status page section item %d: %s", id, err),
		)
		return
	}

	apiToModel(item, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageSectionItemResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan StatusPageSectionItemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(plan.StatusPageID.ValueInt64())
	sectionID := int(plan.SectionID.ValueInt64())
	id := int(plan.ID.ValueInt64())
	wantedStatus := plan.Status

	item, err := r.client.UpdateStatusPageSectionItem(statusPageID, sectionID, id, modelToInput(&plan))
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Status Page Section Item",
			fmt.Sprintf("Could not update status page section item %d: %s", id, err),
		)
		return
	}
	apiToModel(item, &plan)

	if statusNeedsSetting(wantedStatus, item) {
		updated, err := r.client.SetStatusPageComponentStatus(statusPageID, sectionID, id, wantedStatus.ValueString())
		if err != nil {
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.AddError(
				"Error Setting Component Status",
				fmt.Sprintf("Could not set the status of status page section item %d: %s", id, err),
			)
			return
		}
		apiToModel(updated, &plan)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageSectionItemResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state StatusPageSectionItemModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(state.StatusPageID.ValueInt64())
	sectionID := int(state.SectionID.ValueInt64())
	id := int(state.ID.ValueInt64())

	err := r.client.DeleteStatusPageSectionItem(statusPageID, sectionID, id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Status Page Section Item",
			fmt.Sprintf("Could not delete status page section item %d: %s", id, err),
		)
	}
}

func (r *statusPageSectionItemResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 3 {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected import ID in format '{status_page_id}/{section_id}/{item_id}', got: %q", req.ID),
		)
		return
	}

	ids := make([]int64, len(parts))
	for i, part := range parts {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			resp.Diagnostics.AddError(
				"Invalid Import ID",
				fmt.Sprintf("Could not parse %q as integer: %s", part, err),
			)
			return
		}
		ids[i] = id
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), ids[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("section_id"), ids[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), ids[2])...)
}

// statusNeedsSetting reports whether a configured component status differs
// from what the API reports for the item.
func statusNeedsSetting(wanted types.String, item *apiclient.StatusPageSectionItem) bool {
	if wanted.IsNull() || wanted.IsUnknown() || item.Type != typeComponent {
		return false
	}
	return item.Status == nil || *item.Status != wanted.ValueString()
}

func modelToInput(m *StatusPageSectionItemModel) apiclient.StatusPageSectionItemInput {
	return apiclient.StatusPageSectionItemInput{
		Type:        m.Type.ValueString(),
		MonitorID:   helpers.IntPtr(m.MonitorID),
		DisplayName: helpers.StringPtr(m.DisplayName),
		StartDate:   helpers.StringPtr(m.StartDate),
		Position:    helpers.IntPtr(m.Position),
		Enabled:     m.Enabled.ValueBool(),
	}
}

func apiToModel(item *apiclient.StatusPageSectionItem, m *StatusPageSectionItemModel) {
	m.ID = types.Int64Value(int64(item.ID))
	m.Type = types.StringValue(item.Type)
	m.MonitorID = helpers.Int64Value(item.MonitorID)
	m.DisplayName = helpers.StringValue(item.DisplayName)
	m.StartDate = helpers.StringValue(item.StartDate)
	m.Position = types.Int64Value(int64(item.Position))
	m.Enabled = types.BoolValue(item.Enabled)
	m.Status = helpers.StringValue(item.Status)
	m.EffectiveName = types.StringValue(item.EffectiveName)
}
