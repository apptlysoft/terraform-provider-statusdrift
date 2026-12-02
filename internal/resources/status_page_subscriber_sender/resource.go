package status_page_subscriber_sender

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

var (
	_ resource.Resource                = &statusPageSubscriberSenderResource{}
	_ resource.ResourceWithImportState = &statusPageSubscriberSenderResource{}
)

type statusPageSubscriberSenderResource struct {
	client *apiclient.Client
}

func NewResource() resource.Resource {
	return &statusPageSubscriberSenderResource{}
}

func (r *statusPageSubscriberSenderResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page_subscriber_sender"
}

func (r *statusPageSubscriberSenderResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages the sender of the emails a StatusDrift status page sends its subscribers: a Reply-To address, and a From address on your own domain. A status page has one sender, so use one of these resources per page. A From address is used once its domain is verified: publish the DNS records in dns_records, and StatusDrift checks them on its own. Destroying the resource clears both addresses.",
		Attributes: map[string]schema.Attribute{
			"status_page_id": schema.Int64Attribute{
				Description: "The ID of the status page.",
				Required:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.RequiresReplace(),
				},
			},
			"reply_to": schema.StringAttribute{
				Description: "The Reply-To address of subscriber emails. Needs a plan that includes it.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 254),
				},
			},
			"from_email": schema.StringAttribute{
				Description: "A From address on your own domain. Needs a plan that includes custom senders. Until the domain is verified, emails come from StatusDrift with this address as Reply-To.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 254),
				},
			},
			"sending_from": schema.StringAttribute{
				Description: "The address emails are sent from right now: from_email once its domain is verified, null for the StatusDrift address.",
				Computed:    true,
			},
			"sending_reply_to": schema.StringAttribute{
				Description: "The Reply-To on emails right now: reply_to, or from_email while that cannot be used yet.",
				Computed:    true,
			},
			"domain_name": schema.StringAttribute{
				Description: "The domain of from_email; null without one.",
				Computed:    true,
			},
			"domain_status": schema.StringAttribute{
				Description: "The verification status of the domain: pending, verified or failing; null without a From address.",
				Computed:    true,
			},
			"dns_records": schema.ListNestedAttribute{
				Description: "The DNS records to publish for the domain of from_email. Empty without a From address.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"purpose": schema.StringAttribute{
							Description: "What the record is for: dkim or return_path.",
							Computed:    true,
						},
						"type": schema.StringAttribute{
							Description: "The record type: TXT or CNAME.",
							Computed:    true,
						},
						"host": schema.StringAttribute{
							Description: "The host name of the record.",
							Computed:    true,
						},
						"value": schema.StringAttribute{
							Description: "The value of the record.",
							Computed:    true,
						},
						"required": schema.BoolAttribute{
							Description: "Whether the record is required to send (DKIM is; the Return-Path record is recommended).",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (r *statusPageSubscriberSenderResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *statusPageSubscriberSenderResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan StatusPageSubscriberSenderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.set(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageSubscriberSenderResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan StatusPageSubscriberSenderModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.set(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// set sends both addresses (the API replaces both) and maps the answer.
func (r *statusPageSubscriberSenderResource) set(ctx context.Context, plan *StatusPageSubscriberSenderModel, diags *diag.Diagnostics) {
	statusPageID := int(plan.StatusPageID.ValueInt64())

	sender, err := r.client.SetStatusPageSubscriberSender(statusPageID, apiclient.StatusPageSubscriberSenderInput{
		ReplyTo:   helpers.StringPtr(plan.ReplyTo),
		FromEmail: helpers.StringPtr(plan.FromEmail),
	})
	if err != nil {
		diags.AddError(
			"Error Setting Status Page Subscriber Sender",
			fmt.Sprintf("Could not set the subscriber email sender of status page %d: %s", statusPageID, err),
		)
		return
	}

	// The configured addresses are kept as written (the API lower-cases them).
	replyTo, fromEmail := plan.ReplyTo, plan.FromEmail
	diags.Append(apiToModel(sender, plan)...)
	plan.ReplyTo, plan.FromEmail = replyTo, fromEmail
}

func (r *statusPageSubscriberSenderResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state StatusPageSubscriberSenderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(state.StatusPageID.ValueInt64())

	sender, err := r.client.GetStatusPageSubscriberSender(statusPageID)
	if err != nil {
		if apiclient.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Status Page Subscriber Sender",
			fmt.Sprintf("Could not read the subscriber email sender of status page %d: %s", statusPageID, err),
		)
		return
	}

	replyTo, fromEmail := state.ReplyTo, state.FromEmail
	resp.Diagnostics.Append(apiToModel(sender, &state)...)
	// Keep the spelling of the configuration when only the letter case differs.
	if sameAddress(replyTo, state.ReplyTo) {
		state.ReplyTo = replyTo
	}
	if sameAddress(fromEmail, state.FromEmail) {
		state.FromEmail = fromEmail
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageSubscriberSenderResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state StatusPageSubscriberSenderModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	statusPageID := int(state.StatusPageID.ValueInt64())

	_, err := r.client.SetStatusPageSubscriberSender(statusPageID, apiclient.StatusPageSubscriberSenderInput{})
	if err != nil {
		if apiclient.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError(
			"Error Clearing Status Page Subscriber Sender",
			fmt.Sprintf("Could not clear the subscriber email sender of status page %d: %s", statusPageID, err),
		)
	}
}

func (r *statusPageSubscriberSenderResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("The import ID is the status page ID, a numeric value, got: %q", req.ID),
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), id)...)
}

func sameAddress(a, b types.String) bool {
	if a.IsNull() || a.IsUnknown() || b.IsNull() || b.IsUnknown() {
		return false
	}
	return strings.EqualFold(a.ValueString(), b.ValueString())
}

func apiToModel(sender *apiclient.StatusPageSubscriberSender, m *StatusPageSubscriberSenderModel) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ReplyTo = helpers.StringValue(sender.ReplyTo)
	m.FromEmail = helpers.StringValue(sender.FromEmail)
	m.SendingFrom = helpers.StringValue(sender.SendingFrom)
	m.SendingReplyTo = helpers.StringValue(sender.SendingReplyTo)

	records := []attr.Value{}
	if sender.Domain != nil {
		m.DomainName = types.StringValue(sender.Domain.Name)
		m.DomainStatus = types.StringValue(sender.Domain.Status)
		for _, rec := range sender.Domain.Records {
			obj, d := types.ObjectValue(dnsRecordAttrTypes, map[string]attr.Value{
				"purpose":  types.StringValue(rec.Purpose),
				"type":     types.StringValue(rec.Type),
				"host":     types.StringValue(rec.Host),
				"value":    types.StringValue(rec.Value),
				"required": types.BoolValue(rec.Required),
			})
			diags.Append(d...)
			records = append(records, obj)
		}
	} else {
		m.DomainName = types.StringNull()
		m.DomainStatus = types.StringNull()
	}

	list, d := types.ListValue(dnsRecordObjectType, records)
	diags.Append(d...)
	m.DNSRecords = list

	return diags
}
