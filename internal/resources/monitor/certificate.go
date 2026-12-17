package monitor

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// maxCertExpiryThresholds is how many expiry thresholds a certificate monitor can have.
const maxCertExpiryThresholds = 10

// defaultCertExpiryThresholds are the days before expiry at which a certificate
// monitor alerts when it sets none of its own, as the API applies them.
var defaultCertExpiryThresholds = []int64{30, 14, 7, 1}

// locationlessMonitorTypes are not checked from locations, so they have no
// outage a confirmation region could confirm.
var locationlessMonitorTypes = map[string]bool{"PUSH": true, "PAGESPEED": true, "PLAYWRIGHT": true}

// isCertificateMonitorType reports whether monitors of the type watch a TLS
// certificate and alert at their own expiry thresholds.
func isCertificateMonitorType(monitorType string) bool {
	return monitorType == "HTTPS_CERT" || monitorType == "TCP_CERT"
}

// certExpiryThresholdsDefault plans the API's default thresholds for a
// certificate monitor that sets none, and null for every other monitor type.
// A static default cannot do this: other types must stay null.
type certExpiryThresholdsDefault struct{}

var _ planmodifier.Set = certExpiryThresholdsDefault{}

func (m certExpiryThresholdsDefault) Description(_ context.Context) string {
	return "HTTPS_CERT and TCP_CERT monitors default to 30, 14, 7 and 1 days; other monitor types have no thresholds."
}

func (m certExpiryThresholdsDefault) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m certExpiryThresholdsDefault) PlanModifySet(ctx context.Context, req planmodifier.SetRequest, resp *planmodifier.SetResponse) {
	// Configured values are used as they are; nothing is planned for a destroy.
	if !req.ConfigValue.IsNull() || req.Plan.Raw.IsNull() {
		return
	}

	var monitorType types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("type"), &monitorType)...)
	if resp.Diagnostics.HasError() || monitorType.IsUnknown() {
		return
	}

	if !isCertificateMonitorType(monitorType.ValueString()) {
		resp.PlanValue = types.SetNull(types.Int64Type)
		return
	}

	defaults, diags := types.SetValueFrom(ctx, types.Int64Type, defaultCertExpiryThresholds)
	resp.Diagnostics.Append(diags...)
	resp.PlanValue = defaults
}
