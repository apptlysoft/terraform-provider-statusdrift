package status_page_subscriber_sender

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type StatusPageSubscriberSenderModel struct {
	StatusPageID   types.Int64  `tfsdk:"status_page_id"`
	ReplyTo        types.String `tfsdk:"reply_to"`
	FromEmail      types.String `tfsdk:"from_email"`
	SendingFrom    types.String `tfsdk:"sending_from"`
	SendingReplyTo types.String `tfsdk:"sending_reply_to"`
	DomainName     types.String `tfsdk:"domain_name"`
	DomainStatus   types.String `tfsdk:"domain_status"`
	DNSRecords     types.List   `tfsdk:"dns_records"`
}

var dnsRecordAttrTypes = map[string]attr.Type{
	"purpose":  types.StringType,
	"type":     types.StringType,
	"host":     types.StringType,
	"value":    types.StringType,
	"required": types.BoolType,
}

var dnsRecordObjectType = types.ObjectType{AttrTypes: dnsRecordAttrTypes}
