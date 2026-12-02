package status_page_subscriber

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

var (
	_ resource.Resource                = &statusPageSubscriberResource{}
	_ resource.ResourceWithImportState = &statusPageSubscriberResource{}
)

type statusPageSubscriberResource struct {
	client *apiclient.Client
}

func NewResource() resource.Resource {
	return &statusPageSubscriberResource{}
}

func (r *statusPageSubscriberResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page_subscriber"
}

func (r *statusPageSubscriberResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Adds a subscriber to a StatusDrift status page: an email address, or a webhook, Slack, Microsoft Teams or Discord webhook URL that receives the updates of the page. The status page needs subscriptions enabled. A subscriber cannot be changed in place: any change replaces it. An email address still gets a confirmation email and stays pending until it is confirmed; the other channels are active right away.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description: "The unique identifier of the subscriber.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"status_page_id": schema.Int64Attribute{
				Description: "The ID of the status page.",
				Required:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"channel": schema.StringAttribute{
				Description: "The subscription channel. Valid values: email, webhook, slack, teams, discord. The channel must be included in the plan and offered on the page.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf("email", "webhook", "slack", "teams", "discord"),
				},
			},
			"target": schema.StringAttribute{
				Description: "The email address, or the webhook URL for the other channels. Webhook URLs are secrets, so the value is treated as sensitive.",
				Required:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 2000),
				},
			},
			"label": schema.StringAttribute{
				Description: "A name shown in the subscriber list, e.g. \"#ops channel\".",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtMost(120),
				},
			},
			"contact_email": schema.StringAttribute{
				Description: "An address told about failing deliveries (webhook, slack, teams and discord channels).",
				Optional:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.LengthAtMost(254),
				},
			},
			"component_monitor_ids": schema.SetAttribute{
				Description: "Monitor IDs of the components to follow. When this and component_item_ids are both unset, all components are followed.",
				Optional:    true,
				ElementType: types.Int64Type,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.RequiresReplace(),
				},
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
			"component_item_ids": schema.SetAttribute{
				Description: "Section item IDs of the manual components (statusdrift_status_page_section_item of type component) to follow.",
				Optional:    true,
				ElementType: types.Int64Type,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.RequiresReplace(),
				},
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
				},
			},
			"status": schema.StringAttribute{
				Description: "The status of the subscriber: pending (email not confirmed yet), active or deactivated (unsubscribed, or deliveries kept failing).",
				Computed:    true,
			},
			"webhook_secret": schema.StringAttribute{
				Description: "The signing secret of a webhook subscriber. Only available for subscribers created by Terraform; null after an import.",
				Computed:    true,
				Sensitive:   true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *statusPageSubscriberResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *statusPageSubscriberResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan StatusPageSubscriberModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(plan.StatusPageID.ValueInt64())

	monitorIDs, diags := intsFromSet(ctx, plan.ComponentMonitorIDs)
	resp.Diagnostics.Append(diags...)
	itemIDs, diags := intsFromSet(ctx, plan.ComponentItemIDs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	input := apiclient.StatusPageSubscriberInput{
		Channel:             plan.Channel.ValueString(),
		Target:              plan.Target.ValueString(),
		ContactEmail:        helpers.StringPtr(plan.ContactEmail),
		Label:               helpers.StringPtr(plan.Label),
		ComponentMonitorIDs: monitorIDs,
		ComponentItemIDs:    itemIDs,
	}

	tflog.Debug(ctx, "Creating status page subscriber", map[string]interface{}{
		"status_page_id": statusPageID,
		"channel":        input.Channel,
	})

	subscriber, err := r.client.CreateStatusPageSubscriber(statusPageID, input)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Status Page Subscriber",
			fmt.Sprintf("Could not add the subscriber: %s", err),
		)
		return
	}

	// The configured values are kept: the API reports only the host of a
	// webhook URL, and normalises email addresses.
	plan.ID = types.Int64Value(int64(subscriber.ID))
	plan.Status = types.StringValue(subscriber.Status)
	plan.WebhookSecret = helpers.StringValue(subscriber.WebhookSecret)

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageSubscriberResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state StatusPageSubscriberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(state.StatusPageID.ValueInt64())
	id := int(state.ID.ValueInt64())

	subscriber, err := r.client.GetStatusPageSubscriber(statusPageID, id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			tflog.Warn(ctx, "Status page subscriber not found, removing from state", map[string]interface{}{
				"status_page_id": statusPageID,
				"id":             id,
			})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Status Page Subscriber",
			fmt.Sprintf("Could not read subscriber %d of status page %d: %s", id, statusPageID, err),
		)
		return
	}

	state.Channel = types.StringValue(subscriber.Channel)
	state.Status = types.StringValue(subscriber.Status)
	state.Label = helpers.StringValue(subscriber.Label)
	state.ContactEmail = helpers.StringValue(subscriber.ContactEmail)

	// The target is only known after an import: the API reports the host of a
	// webhook URL, never the URL itself, so a configured value is kept.
	if state.Target.IsNull() {
		state.Target = types.StringValue(subscriber.Target)
	}

	var diags diag.Diagnostics
	state.ComponentMonitorIDs, diags = setFromInts(ctx, subscriber.ComponentMonitorIDs)
	resp.Diagnostics.Append(diags...)
	state.ComponentItemIDs, diags = setFromInts(ctx, subscriber.ComponentItemIDs)
	resp.Diagnostics.Append(diags...)

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never reached with a change to send: every configurable attribute
// replaces the subscriber.
func (r *statusPageSubscriberResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan StatusPageSubscriberModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageSubscriberResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state StatusPageSubscriberModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(state.StatusPageID.ValueInt64())
	id := int(state.ID.ValueInt64())

	err := r.client.DeleteStatusPageSubscriber(statusPageID, id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Status Page Subscriber",
			fmt.Sprintf("Could not remove subscriber %d of status page %d: %s", id, statusPageID, err),
		)
	}
}

func (r *statusPageSubscriberResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	if len(parts) != 2 {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected import ID in format '{status_page_id}/{subscriber_id}', got: %q", req.ID),
		)
		return
	}

	statusPageID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Could not parse status_page_id %q as integer: %s", parts[0], err))
		return
	}
	subscriberID, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid Import ID", fmt.Sprintf("Could not parse subscriber_id %q as integer: %s", parts[1], err))
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), statusPageID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), subscriberID)...)
}

func intsFromSet(ctx context.Context, set types.Set) ([]int, diag.Diagnostics) {
	var diags diag.Diagnostics
	if set.IsNull() || set.IsUnknown() {
		return nil, diags
	}
	var values []int64
	diags.Append(set.ElementsAs(ctx, &values, false)...)
	ints := make([]int, len(values))
	for i, v := range values {
		ints[i] = int(v)
	}
	return ints, diags
}

// setFromInts maps a list of IDs to a set; an empty or missing list is null
// ("all components"), which is also what an unset attribute is.
func setFromInts(ctx context.Context, values []int) (types.Set, diag.Diagnostics) {
	if len(values) == 0 {
		return types.SetNull(types.Int64Type), nil
	}
	ints := make([]int64, len(values))
	for i, v := range values {
		ints[i] = int64(v)
	}
	return types.SetValueFrom(ctx, types.Int64Type, ints)
}
