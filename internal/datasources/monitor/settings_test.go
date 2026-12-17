package monitor

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
)

func TestSettingsMatchTheSchema(t *testing.T) {
	ctx := context.Background()
	var resp datasource.SchemaResponse
	NewDataSource().Schema(ctx, datasource.SchemaRequest{}, &resp)

	for name, attrTypes := range map[string]types.ObjectType{
		"page_speed": {AttrTypes: pageSpeedAttrTypes},
		"playwright": {AttrTypes: playwrightAttrTypes},
	} {
		attribute, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Fatalf("the schema has no %s", name)
		}
		if !attribute.GetType().Equal(attrTypes) {
			t.Errorf("%s: schema type %s, value type %s", name, attribute.GetType(), attrTypes)
		}
	}
}

func TestPlaywrightValue(t *testing.T) {
	ctx := context.Background()
	script := "import { test } from '@playwright/test'"
	baseURL := "https://example.com"
	endOfLife := "2027-04-30"

	var diags diag.Diagnostics
	obj := playwrightValue(ctx, &apiclient.Playwright{
		Region:           "eu-central-1",
		RetryRegion:      "eu-west-2",
		Runtime:          "2027.01",
		RuntimeEndOfLife: &endOfLife,
		Script:           &script,
		EnvVars: []apiclient.PlaywrightEnvVar{
			{Name: "TOTP_SECRET", Secret: true},
			{Name: "BASE_URL", Value: &baseURL},
			{Name: "LOGIN_PASSWORD", Secret: true},
		},
	}, &diags)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}

	attrs := obj.Attributes()
	if got := attrs["script"].(types.String).ValueString(); got != script {
		t.Errorf("script = %q", got)
	}
	if got := attrs["retry_region"].(types.String).ValueString(); got != "eu-west-2" {
		t.Errorf("retry_region = %q", got)
	}
	if got := attrs["runtime"].(types.String).ValueString(); got != "2027.01" {
		t.Errorf("runtime = %q", got)
	}
	if got := attrs["runtime_end_of_life"].(types.String).ValueString(); got != endOfLife {
		t.Errorf("runtime_end_of_life = %q", got)
	}
	current := playwrightValue(ctx, &apiclient.Playwright{Region: "eu-central-1", Runtime: "2027.02"}, &diags)
	if !current.Attributes()["runtime_end_of_life"].IsNull() {
		t.Error("a runtime that is not deprecated must have a null runtime_end_of_life")
	}
	wantVars, _ := types.MapValueFrom(ctx, types.StringType, map[string]string{"BASE_URL": baseURL})
	if !attrs["env_vars"].Equal(wantVars) {
		t.Errorf("env_vars = %s, want %s", attrs["env_vars"], wantVars)
	}
	wantNames, _ := types.ListValueFrom(ctx, types.StringType, []string{"LOGIN_PASSWORD", "TOTP_SECRET"})
	if !attrs["secret_env_var_names"].Equal(wantNames) {
		t.Errorf("secret_env_var_names = %s, want %s", attrs["secret_env_var_names"], wantNames)
	}

	if !playwrightValue(ctx, nil, &diags).IsNull() {
		t.Error("a monitor that is no browser check must have a null playwright")
	}
}

func TestPageSpeedValue(t *testing.T) {
	score := 80
	cls := 0.1
	pairID := "pair-1"

	var diags diag.Diagnostics
	obj := pageSpeedValue(&apiclient.PageSpeed{Device: "mobile", Region: "eu-central-1", PairID: &pairID, MinPerformanceScore: &score, MaxCls: &cls, BreachesToAlert: 2}, &diags)
	if diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}

	attrs := obj.Attributes()
	if attrs["device"].(types.String).ValueString() != "mobile" || attrs["min_performance_score"].(types.Int64).ValueInt64() != 80 || attrs["max_cls"].(types.Float64).ValueFloat64() != 0.1 || attrs["pair_id"].(types.String).ValueString() != pairID {
		t.Errorf("unexpected page speed settings: %s", obj)
	}
	if !attrs["max_lcp_ms"].IsNull() || !attrs["max_tbt_ms"].IsNull() {
		t.Errorf("thresholds that are not set must be null: %s", obj)
	}

	if !pageSpeedValue(nil, &diags).IsNull() {
		t.Error("a monitor that is no page speed monitor must have a null page_speed")
	}
}
