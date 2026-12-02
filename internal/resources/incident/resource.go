package incident

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

var (
	_ resource.Resource                   = &incidentResource{}
	_ resource.ResourceWithImportState    = &incidentResource{}
	_ resource.ResourceWithValidateConfig = &incidentResource{}
)

type incidentResource struct {
	client *apiclient.Client
}

func NewResource() resource.Resource {
	return &incidentResource{}
}

func (r *incidentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_incident"
}

func (r *incidentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a StatusDrift incident: either on a monitor (monitor_id), or reported on a custom status page about its manual components (status_page_id, title and component blocks).",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description: "The unique identifier of the incident.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"monitor_id": schema.Int64Attribute{
				Description: "The ID of the monitor this incident belongs to. Exactly one of monitor_id or status_page_id is required.",
				Optional:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
				Validators: []validator.Int64{
					int64validator.ExactlyOneOf(path.MatchRoot("status_page_id")),
				},
			},
			"status_page_id": schema.Int64Attribute{
				Description: "The ID of a custom status page: the incident is reported on that page, about its manual components. Needs title and at least one component block.",
				Optional:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"title": schema.StringAttribute{
				Description: "The title of a status page incident, shown on the page. Required with status_page_id; not used for a monitor incident (it is named after the monitor).",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 255),
				},
			},
			"message": schema.StringAttribute{
				Description: "The initial incident message. Internal for a monitor incident; public (the first update on the page) for a status page incident.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(10000),
				},
			},
			"priority": schema.StringAttribute{
				Description: "The incident priority: low, medium, high, or critical.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("low", "medium", "high", "critical"),
				},
			},
			"notify_subscribers": schema.BoolAttribute{
				Description: "Whether the subscribers of status pages that show this incident are notified when it is created and when it is resolved (when subscriptions are on). Subscribers are notified when this is not set.",
				Optional:    true,
			},
			"resolved": schema.BoolAttribute{
				Description: "Whether the incident has been resolved. Set to true to resolve the incident. Resolving a status page incident returns its components to operational.",
				Computed:    true,
				Optional:    true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
		},
		Blocks: map[string]schema.Block{
			"component": schema.SetNestedBlock{
				Description: "Manual components a status page incident affects, with the status each gets while the incident is open. At least one is required with status_page_id. Can be changed while the incident is open.",
				Validators: []validator.Set{
					setvalidator.SizeAtMost(100),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"item_id": schema.Int64Attribute{
							Description: "The ID of the section item (a statusdrift_status_page_section_item of type component) on the status page.",
							Required:    true,
						},
						"status": schema.StringAttribute{
							Description: "The status of the component while the incident is open. Valid values: maintenance, degraded, partial_outage, major_outage.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf("maintenance", "degraded", "partial_outage", "major_outage"),
							},
						},
					},
				},
			},
		},
	}
}

// ValidateConfig checks the attributes that belong to each kind of incident.
func (r *incidentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data IncidentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.MonitorID.IsUnknown() || data.StatusPageID.IsUnknown() {
		return
	}

	hasComponents := !data.Components.IsNull() && !data.Components.IsUnknown() && len(data.Components.Elements()) > 0

	if !data.StatusPageID.IsNull() {
		if data.Title.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("title"),
				"Missing Required Attribute",
				"The 'title' attribute is required for an incident reported on a status page (status_page_id).",
			)
		}
		if !hasComponents && !data.Components.IsUnknown() {
			resp.Diagnostics.AddAttributeError(
				path.Root("component"),
				"Missing Component",
				"An incident reported on a status page (status_page_id) needs at least one 'component' block.",
			)
		}
		return
	}

	if !data.MonitorID.IsNull() {
		if !data.Title.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("title"),
				"Unsupported Attribute",
				"The 'title' attribute is only used with status_page_id. A monitor incident is named after its monitor.",
			)
		}
		if hasComponents {
			resp.Diagnostics.AddAttributeError(
				path.Root("component"),
				"Unsupported Block",
				"'component' blocks are only used with status_page_id.",
			)
		}
	}
}

func (r *incidentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *incidentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan IncidentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	components, diags := componentsFromModel(ctx, plan.Components)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	input := apiclient.IncidentInput{
		MonitorID:         helpers.IntPtr(plan.MonitorID),
		StatusPageID:      helpers.IntPtr(plan.StatusPageID),
		Title:             helpers.StringPtr(plan.Title),
		Components:        components,
		Message:           helpers.StringPtr(plan.Message),
		Priority:          helpers.StringPtr(plan.Priority),
		NotifySubscribers: helpers.BoolPtr(plan.NotifySubscribers),
	}

	incident, err := r.client.CreateIncident(input)
	if err != nil {
		resp.Diagnostics.AddError("Error creating incident", err.Error())
		return
	}

	// Only take ID from the response; keep plan values for message/priority
	// since the API Create response may omit them.
	plan.ID = types.Int64Value(int64(incident.ID))

	// Create always returns an unresolved incident. If the plan wants it
	// resolved, call the resolve endpoint.
	if !plan.Resolved.IsNull() && plan.Resolved.ValueBool() {
		_, err := r.client.ResolveIncident(int(plan.ID.ValueInt64()), helpers.BoolPtr(plan.NotifySubscribers))
		if err != nil {
			// The incident exists: keep it in state so it is not created twice.
			plan.Resolved = types.BoolValue(false)
			resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			resp.Diagnostics.AddError("Error resolving incident after create", err.Error())
			return
		}
		plan.Resolved = types.BoolValue(true)
	} else {
		plan.Resolved = types.BoolValue(false)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *incidentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state IncidentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := int(state.ID.ValueInt64())
	incident, err := r.client.GetIncident(id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading incident", err.Error())
		return
	}

	mapIncidentToState(incident, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *incidentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan IncidentModel
	var state IncidentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := int(state.ID.ValueInt64())

	// The components of a status page incident can be replaced while it is
	// open; a resolved incident no longer holds any.
	if !plan.StatusPageID.IsNull() && !state.Resolved.ValueBool() && !plan.Components.Equal(state.Components) {
		components, diags := componentsFromModel(ctx, plan.Components)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		if _, err := r.client.SetIncidentComponents(id, components); err != nil {
			resp.Diagnostics.AddError("Error setting incident components", err.Error())
			return
		}
	}

	// When resolved transitions to true, call the resolve endpoint.
	if !plan.Resolved.IsNull() && !plan.Resolved.IsUnknown() &&
		plan.Resolved.ValueBool() && !state.Resolved.ValueBool() {
		_, err := r.client.ResolveIncident(id, helpers.BoolPtr(plan.NotifySubscribers))
		if err != nil {
			// Ignore "already resolved" — idempotent
			if !apiclient.IsBadRequest(err) {
				resp.Diagnostics.AddError("Error resolving incident", err.Error())
				return
			}
		}
	}

	// Keep plan values — the API responses may omit message/priority.
	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *incidentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state IncidentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := int(state.ID.ValueInt64())
	err := r.client.DeleteIncident(id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Error deleting incident", err.Error())
	}
}

func (r *incidentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Could not parse ID %q as integer: %s", req.ID, err))
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.Int64Value(id))...)
}

func mapIncidentToState(incident *apiclient.Incident, state *IncidentModel) {
	state.ID = types.Int64Value(int64(incident.ID))
	state.MonitorID = helpers.Int64Value(incident.MonitorID)
	state.StatusPageID = helpers.Int64Value(incident.StatusPageID)
	state.Resolved = types.BoolValue(incident.Resolved || incident.ResolvedAt != nil)

	if incident.StatusPageID != nil {
		// A status page incident is named by its title.
		state.Title = types.StringValue(incident.Name)

		// A resolved incident has let go of its components: keep what was
		// configured rather than reporting them as removed.
		if !state.Resolved.ValueBool() && len(incident.Components) > 0 {
			values := make([]attr.Value, 0, len(incident.Components))
			for _, c := range incident.Components {
				values = append(values, types.ObjectValueMust(componentAttrTypes, map[string]attr.Value{
					"item_id": types.Int64Value(int64(c.ItemID)),
					"status":  types.StringValue(c.Status),
				}))
			}
			state.Components = types.SetValueMust(componentObjectType, values)
		}
	}

	if incident.Message != nil {
		state.Message = types.StringValue(*incident.Message)
	}
	// else: API returned nil — preserve existing state value

	if incident.Priority != nil {
		state.Priority = types.StringValue(*incident.Priority)
	}
	// else: API returned nil — preserve existing state value
}

// componentsFromModel converts the component blocks to their API form.
func componentsFromModel(ctx context.Context, set types.Set) ([]apiclient.IncidentComponent, diag.Diagnostics) {
	var diags diag.Diagnostics
	if set.IsNull() || set.IsUnknown() {
		return nil, diags
	}

	var models []ComponentModel
	diags.Append(set.ElementsAs(ctx, &models, false)...)
	if diags.HasError() {
		return nil, diags
	}

	components := make([]apiclient.IncidentComponent, 0, len(models))
	for _, m := range models {
		components = append(components, apiclient.IncidentComponent{
			ItemID: int(m.ItemID.ValueInt64()),
			Status: m.Status.ValueString(),
		})
	}
	return components, diags
}
