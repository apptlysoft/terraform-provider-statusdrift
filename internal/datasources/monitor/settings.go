package monitor

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

var pageSpeedAttrTypes = map[string]attr.Type{
	"device":                types.StringType,
	"region":                types.StringType,
	"min_performance_score": types.Int64Type,
	"max_lcp_ms":            types.Int64Type,
	"max_cls":               types.Float64Type,
	"max_tbt_ms":            types.Int64Type,
	"breaches_to_alert":     types.Int64Type,
	"pair_id":               types.StringType,
}

var playwrightAttrTypes = map[string]attr.Type{
	"script":               types.StringType,
	"region":               types.StringType,
	"retry_region":         types.StringType,
	"runtime":              types.StringType,
	"runtime_end_of_life":  types.StringType,
	"env_vars":             types.MapType{ElemType: types.StringType},
	"secret_env_var_names": types.ListType{ElemType: types.StringType},
}

func pageSpeedSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: "Page speed settings of a PAGESPEED monitor. Null for other monitor types.",
		Computed:    true,
		Attributes: map[string]schema.Attribute{
			"device": schema.StringAttribute{
				Description: "The device the page is audited as: mobile or desktop.",
				Computed:    true,
			},
			"region": schema.StringAttribute{
				Description: "The region the audit runs in (e.g. \"eu-central-1\").",
				Computed:    true,
			},
			"min_performance_score": schema.Int64Attribute{
				Description: "The Lighthouse performance score below which an audit is a breach. Null when not set.",
				Computed:    true,
			},
			"max_lcp_ms": schema.Int64Attribute{
				Description: "The Largest Contentful Paint, in milliseconds, above which an audit is a breach. Null when not set.",
				Computed:    true,
			},
			"max_cls": schema.Float64Attribute{
				Description: "The Cumulative Layout Shift above which an audit is a breach. Null when not set.",
				Computed:    true,
			},
			"max_tbt_ms": schema.Int64Attribute{
				Description: "The Total Blocking Time, in milliseconds, above which an audit is a breach. Null when not set.",
				Computed:    true,
			},
			"breaches_to_alert": schema.Int64Attribute{
				Description: "Consecutive breaching audits before an incident opens.",
				Computed:    true,
			},
			"pair_id": schema.StringAttribute{
				Description: "The ID the desktop and the mobile monitor of a page share. Null for a monitor that is not paired.",
				Computed:    true,
			},
		},
	}
}

func playwrightSchema() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: "Browser check settings of a PLAYWRIGHT monitor. Null for other monitor types.",
		Computed:    true,
		Attributes: map[string]schema.Attribute{
			"script": schema.StringAttribute{
				Description: "The Playwright script the check runs. Null when the API key may not edit the monitor.",
				Computed:    true,
			},
			"region": schema.StringAttribute{
				Description: "The region the check runs in (e.g. \"eu-central-1\").",
				Computed:    true,
			},
			"retry_region": schema.StringAttribute{
				Description: "The region a failed run is tried again from, before the check counts as failed.",
				Computed:    true,
			},
			"runtime": schema.StringAttribute{
				Description: "The runtime the script runs on: a pinned set of Playwright and Node versions (e.g. \"2027.02\").",
				Computed:    true,
			},
			"runtime_end_of_life": schema.StringAttribute{
				Description: "The last day (YYYY-MM-DD) the runtime runs, when it is deprecated; after it the check moves to the default runtime. Null for a runtime that is not deprecated.",
				Computed:    true,
			},
			"env_vars": schema.MapAttribute{
				Description: "Environment variables of the script that are not secret. Values the API does not return, because the API key may not edit the monitor, are left out.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"secret_env_var_names": schema.ListAttribute{
				Description: "Names of the secret environment variables of the script, sorted. The API never returns their values.",
				Computed:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func pageSpeedValue(ps *apiclient.PageSpeed, diags *diag.Diagnostics) types.Object {
	if ps == nil {
		return types.ObjectNull(pageSpeedAttrTypes)
	}
	maxCls := types.Float64Null()
	if ps.MaxCls != nil {
		maxCls = types.Float64Value(*ps.MaxCls)
	}
	obj, d := types.ObjectValue(pageSpeedAttrTypes, map[string]attr.Value{
		"device":                types.StringValue(ps.Device),
		"region":                types.StringValue(ps.Region),
		"min_performance_score": helpers.Int64Value(ps.MinPerformanceScore),
		"max_lcp_ms":            helpers.Int64Value(ps.MaxLcpMs),
		"max_cls":               maxCls,
		"max_tbt_ms":            helpers.Int64Value(ps.MaxTbtMs),
		"breaches_to_alert":     types.Int64Value(int64(ps.BreachesToAlert)),
		"pair_id":               helpers.StringValue(ps.PairID),
	})
	diags.Append(d...)
	return obj
}

func playwrightValue(ctx context.Context, pw *apiclient.Playwright, diags *diag.Diagnostics) types.Object {
	if pw == nil {
		return types.ObjectNull(playwrightAttrTypes)
	}

	plain := map[string]string{}
	secretNames := []string{}
	for _, v := range pw.EnvVars {
		if v.Secret {
			secretNames = append(secretNames, v.Name)
		} else if v.Value != nil {
			plain[v.Name] = *v.Value
		}
	}
	sort.Strings(secretNames)

	envVars, d := types.MapValueFrom(ctx, types.StringType, plain)
	diags.Append(d...)
	names, d := types.ListValueFrom(ctx, types.StringType, secretNames)
	diags.Append(d...)

	obj, d := types.ObjectValue(playwrightAttrTypes, map[string]attr.Value{
		"script":               helpers.StringValue(pw.Script),
		"region":               types.StringValue(pw.Region),
		"retry_region":         types.StringValue(pw.RetryRegion),
		"runtime":              types.StringValue(pw.Runtime),
		"runtime_end_of_life":  helpers.StringValue(pw.RuntimeEndOfLife),
		"env_vars":             envVars,
		"secret_env_var_names": names,
	})
	diags.Append(d...)
	return obj
}
