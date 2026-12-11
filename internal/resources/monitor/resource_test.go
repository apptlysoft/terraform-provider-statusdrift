package monitor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
)

func monitorSchema(t *testing.T) schema.Schema {
	t.Helper()
	var resp resource.SchemaResponse
	NewResource().Schema(context.Background(), resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", resp.Diagnostics)
	}
	return resp.Schema
}

// monitorValue is a monitor object with the given attributes and every other one null.
func monitorValue(t *testing.T, s schema.Schema, attrs map[string]tftypes.Value) tftypes.Value {
	t.Helper()
	objType, ok := s.Type().TerraformType(context.Background()).(tftypes.Object)
	if !ok {
		t.Fatal("schema type is not an object")
	}
	values := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, typ := range objType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	for name, v := range attrs {
		if _, ok := objType.AttributeTypes[name]; !ok {
			t.Fatalf("unknown attribute %q", name)
		}
		values[name] = v
	}
	return tftypes.NewValue(objType, values)
}

func str(v string) tftypes.Value { return tftypes.NewValue(tftypes.String, v) }
func num(v int64) tftypes.Value  { return tftypes.NewValue(tftypes.Number, v) }

func days(v ...int64) tftypes.Value {
	elems := make([]tftypes.Value, len(v))
	for i, d := range v {
		elems[i] = num(d)
	}
	return tftypes.NewValue(tftypes.Set{ElementType: tftypes.Number}, elems)
}

// regionMonitor is a valid configuration of the type, checked from the europe region.
func regionMonitor(monitorType string, extra map[string]tftypes.Value) map[string]tftypes.Value {
	attrs := map[string]tftypes.Value{
		"name":          str("Test"),
		"type":          str(monitorType),
		"interval":      num(5),
		"location_type": str("region"),
		"region":        str("europe"),
	}
	for k, v := range extra {
		attrs[k] = v
	}
	return attrs
}

func validate(t *testing.T, attrs map[string]tftypes.Value) []string {
	t.Helper()
	s := monitorSchema(t)
	req := resource.ValidateConfigRequest{Config: tfsdk.Config{Schema: s, Raw: monitorValue(t, s, attrs)}}
	var resp resource.ValidateConfigResponse
	NewResource().(resource.ResourceWithValidateConfig).ValidateConfig(context.Background(), req, &resp)

	var errs []string
	for _, d := range resp.Diagnostics.Errors() {
		errs = append(errs, d.Summary()+": "+d.Detail())
	}
	return errs
}

func TestValidateConfig(t *testing.T) {
	tests := []struct {
		name    string
		attrs   map[string]tftypes.Value
		wantErr string // empty: valid
	}{
		{
			name:  "TCP_CERT with host and port",
			attrs: regionMonitor("TCP_CERT", map[string]tftypes.Value{"host": str("mail.example.com"), "port": num(465)}),
		},
		{
			name:  "TCP_CERT takes a port below 10",
			attrs: regionMonitor("TCP_CERT", map[string]tftypes.Value{"host": str("mail.example.com"), "port": num(5)}),
		},
		{
			name: "TCP_CERT host and port from variables not known yet",
			attrs: regionMonitor("TCP_CERT", map[string]tftypes.Value{
				"host": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
				"port": tftypes.NewValue(tftypes.Number, tftypes.UnknownValue),
			}),
		},
		{
			name:  "HTTPS url from another resource not known yet",
			attrs: regionMonitor("HTTPS", map[string]tftypes.Value{"url": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)}),
		},
		{
			name:    "TCP_CERT needs a port",
			attrs:   regionMonitor("TCP_CERT", map[string]tftypes.Value{"host": str("mail.example.com")}),
			wantErr: "'port' attribute is required",
		},
		{
			name:    "TCP_CERT needs a host",
			attrs:   regionMonitor("TCP_CERT", map[string]tftypes.Value{"port": num(993)}),
			wantErr: "'host' attribute is required",
		},
		{
			name:    "TCP keeps ports from 10",
			attrs:   regionMonitor("TCP", map[string]tftypes.Value{"host": str("db.example.com"), "port": num(5)}),
			wantErr: "between 10 and 65535",
		},
		{
			name: "TCP_CERT with its own thresholds",
			attrs: regionMonitor("TCP_CERT", map[string]tftypes.Value{
				"host": str("mail.example.com"), "port": num(587), "cert_expiry_thresholds": days(21, 7),
			}),
		},
		{
			name:  "HTTPS_CERT with its own thresholds",
			attrs: regionMonitor("HTTPS_CERT", map[string]tftypes.Value{"url": str("https://example.com"), "cert_expiry_thresholds": days(60, 30)}),
		},
		{
			name:    "thresholds are for certificate monitors only",
			attrs:   regionMonitor("HTTPS", map[string]tftypes.Value{"url": str("https://example.com"), "cert_expiry_thresholds": days(30)}),
			wantErr: "only supported for monitor types \"HTTPS_CERT\" and \"TCP_CERT\"",
		},
		{
			name:  "confirmation region",
			attrs: regionMonitor("HTTPS", map[string]tftypes.Value{"url": str("https://example.com"), "confirmation_region": str("north_america")}),
		},
		{
			name: "confirmation region of a TCP_CERT monitor",
			attrs: regionMonitor("TCP_CERT", map[string]tftypes.Value{
				"host": str("mail.example.com"), "port": num(465), "confirmation_region": str("north_america"),
			}),
		},
		{
			name:    "confirmation region must differ from the region",
			attrs:   regionMonitor("HTTPS", map[string]tftypes.Value{"url": str("https://example.com"), "confirmation_region": str("europe")}),
			wantErr: "must differ from 'region'",
		},
		{
			name: "confirmation region needs location_type region",
			attrs: map[string]tftypes.Value{
				"name":                str("Test"),
				"type":                str("HTTPS"),
				"url":                 str("https://example.com"),
				"interval":            num(5),
				"location_type":       str("locations"),
				"location_ids":        tftypes.NewValue(tftypes.List{ElementType: tftypes.Number}, []tftypes.Value{num(1)}),
				"confirmation_region": str("north_america"),
			},
			wantErr: "needs location_type \"region\"",
		},
		{
			name:    "no confirmation region for PUSH monitors",
			attrs:   regionMonitor("PUSH", map[string]tftypes.Value{"confirmation_region": str("north_america")}),
			wantErr: "Remove 'confirmation_region'",
		},
		{
			name: "confirmation region from a variable not known yet",
			attrs: regionMonitor("HTTPS", map[string]tftypes.Value{
				"url": str("https://example.com"), "confirmation_region": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := validate(t, tt.attrs)
			if tt.wantErr == "" {
				if len(errs) > 0 {
					t.Fatalf("want no errors, got %q", errs)
				}
				return
			}
			for _, e := range errs {
				if strings.Contains(e, tt.wantErr) {
					return
				}
			}
			t.Fatalf("want an error containing %q, got %q", tt.wantErr, errs)
		})
	}
}

func TestCertExpiryThresholdsDefault(t *testing.T) {
	ctx := context.Background()
	s := monitorSchema(t)
	defaults, _ := types.SetValueFrom(ctx, types.Int64Type, []int64{30, 14, 7, 1})
	configured, _ := types.SetValueFrom(ctx, types.Int64Type, []int64{21, 7})

	tests := []struct {
		name   string
		plan   tftypes.Value
		config types.Set
		prior  types.Set // the plan value before the modifier runs
		want   types.Set
	}{
		{
			name:   "certificate monitor without thresholds gets the defaults",
			plan:   monitorValue(t, s, map[string]tftypes.Value{"type": str("TCP_CERT")}),
			config: types.SetNull(types.Int64Type),
			prior:  types.SetUnknown(types.Int64Type),
			want:   defaults,
		},
		{
			name:   "removed thresholds go back to the defaults",
			plan:   monitorValue(t, s, map[string]tftypes.Value{"type": str("HTTPS_CERT")}),
			config: types.SetNull(types.Int64Type),
			prior:  configured,
			want:   defaults,
		},
		{
			name:   "configured thresholds are kept",
			plan:   monitorValue(t, s, map[string]tftypes.Value{"type": str("TCP_CERT")}),
			config: configured,
			prior:  configured,
			want:   configured,
		},
		{
			name:   "other monitor types have none",
			plan:   monitorValue(t, s, map[string]tftypes.Value{"type": str("HTTPS")}),
			config: types.SetNull(types.Int64Type),
			prior:  types.SetUnknown(types.Int64Type),
			want:   types.SetNull(types.Int64Type),
		},
		{
			name:   "type not known yet",
			plan:   monitorValue(t, s, map[string]tftypes.Value{"type": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)}),
			config: types.SetNull(types.Int64Type),
			prior:  types.SetUnknown(types.Int64Type),
			want:   types.SetUnknown(types.Int64Type),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.SetRequest{
				ConfigValue: tt.config,
				PlanValue:   tt.prior,
				Plan:        tfsdk.Plan{Schema: s, Raw: tt.plan},
			}
			resp := &planmodifier.SetResponse{PlanValue: tt.prior}
			certExpiryThresholdsDefault{}.PlanModifySet(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tt.want) {
				t.Fatalf("plan value = %s, want %s", resp.PlanValue, tt.want)
			}
		})
	}
}

func TestModelToInputCertificateAndConfirmation(t *testing.T) {
	ctx := context.Background()
	thresholds, _ := types.SetValueFrom(ctx, types.Int64Type, []int64{7, 30, 1})

	t.Run("thresholds are sent largest first", func(t *testing.T) {
		m := &MonitorModel{
			Type:                 types.StringValue("TCP_CERT"),
			CertExpiryThresholds: thresholds,
		}
		input, diags := modelToInput(ctx, m, nil, true)
		if diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		if got := input.CertExpiryThresholds; len(got) != 3 || got[0] != 30 || got[1] != 7 || got[2] != 1 {
			t.Fatalf("certExpiryThresholds = %v, want [30 7 1]", got)
		}
	})

	t.Run("no confirmation region is sent as null", func(t *testing.T) {
		// Left out, an update would keep the monitor's confirmation region
		m := &MonitorModel{Type: types.StringValue("HTTPS")}
		input, diags := modelToInput(ctx, m, nil, false)
		if diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"confirmationRegion":null`) {
			t.Fatalf("body has no null confirmationRegion: %s", body)
		}
		if strings.Contains(string(body), "certExpiryThresholds") {
			t.Fatalf("body of an HTTPS monitor has certExpiryThresholds: %s", body)
		}
	})

	t.Run("confirmation region", func(t *testing.T) {
		m := &MonitorModel{Type: types.StringValue("HTTPS"), ConfirmationRegion: types.StringValue("north_america")}
		input, _ := modelToInput(ctx, m, nil, false)
		if input.ConfirmationRegion == nil || *input.ConfirmationRegion != "north_america" {
			t.Fatalf("confirmationRegion = %v, want north_america", input.ConfirmationRegion)
		}
	})
}

func TestAPIToModelCertificateAndConfirmation(t *testing.T) {
	ctx := context.Background()
	region := "north_america"

	m := &MonitorModel{}
	diags := apiToModel(ctx, &apiclient.Monitor{
		Type:                 "TCP_CERT",
		ConfirmationRegion:   &region,
		CertExpiryThresholds: []int{30, 14, 7, 1},
	}, m)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	want, _ := types.SetValueFrom(ctx, types.Int64Type, []int64{1, 7, 14, 30})
	if !m.CertExpiryThresholds.Equal(want) {
		t.Fatalf("cert_expiry_thresholds = %s, want %s", m.CertExpiryThresholds, want)
	}
	if m.ConfirmationRegion.ValueString() != region {
		t.Fatalf("confirmation_region = %s, want %s", m.ConfirmationRegion, region)
	}

	m = &MonitorModel{}
	diags = apiToModel(ctx, &apiclient.Monitor{Type: "HTTPS"}, m)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if !m.CertExpiryThresholds.IsNull() || !m.ConfirmationRegion.IsNull() {
		t.Fatalf("HTTPS monitor: cert_expiry_thresholds = %s, confirmation_region = %s, want both null", m.CertExpiryThresholds, m.ConfirmationRegion)
	}
}
