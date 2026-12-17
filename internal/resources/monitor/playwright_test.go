package monitor

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
)

const testScript = `import { test, expect } from '@playwright/test'

test('home page loads', async ({ page }) => {
  await page.goto(process.env.BASE_URL)
  await expect(page).toHaveTitle(/Example/)
})
`

func envVars(vars map[string]string) tftypes.Value {
	elems := make(map[string]tftypes.Value, len(vars))
	for k, v := range vars {
		elems[k] = str(v)
	}
	return tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, elems)
}

// playwrightSettings is a playwright attribute with the given settings and
// every other one null.
func playwrightSettings(settings map[string]tftypes.Value) tftypes.Value {
	attrTypes := map[string]tftypes.Type{
		"script":          tftypes.String,
		"region":          tftypes.String,
		"runtime":         tftypes.String,
		"env_vars":        tftypes.Map{ElementType: tftypes.String},
		"secret_env_vars": tftypes.Map{ElementType: tftypes.String},
	}
	values := make(map[string]tftypes.Value, len(attrTypes))
	for name, typ := range attrTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	for name, v := range settings {
		values[name] = v
	}
	return tftypes.NewValue(tftypes.Object{AttributeTypes: attrTypes}, values)
}

// browserCheck is a valid PLAYWRIGHT monitor with the given settings on top.
func browserCheck(settings, extra map[string]tftypes.Value) map[string]tftypes.Value {
	pw := map[string]tftypes.Value{"script": str(testScript), "region": str("eu-central-1")}
	for k, v := range settings {
		pw[k] = v
	}
	attrs := map[string]tftypes.Value{
		"name":          str("Login flow"),
		"type":          str("PLAYWRIGHT"),
		"interval":      num(15),
		"location_type": str("locations"),
		"playwright":    playwrightSettings(pw),
	}
	for k, v := range extra {
		attrs[k] = v
	}
	return attrs
}

func TestValidatePlaywright(t *testing.T) {
	unknown := tftypes.NewValue(tftypes.String, tftypes.UnknownValue)

	tooMany := map[string]string{}
	for i := 0; i < maxPlaywrightEnvVars; i++ {
		tooMany["VAR_"+strings.Repeat("A", i+1)] = "x"
	}

	tests := []struct {
		name    string
		attrs   map[string]tftypes.Value
		wantErr string // empty: valid
	}{
		{name: "script and region", attrs: browserCheck(nil, nil)},
		{
			name: "plain and secret variables",
			attrs: browserCheck(map[string]tftypes.Value{
				"env_vars":        envVars(map[string]string{"BASE_URL": "https://example.com"}),
				"secret_env_vars": envVars(map[string]string{"LOGIN_PASSWORD": "hunter2"}),
			}, nil),
		},
		{
			name:  "script and a secret not known yet",
			attrs: browserCheck(map[string]tftypes.Value{"script": unknown, "secret_env_vars": tftypes.NewValue(tftypes.Map{ElementType: tftypes.String}, map[string]tftypes.Value{"TOKEN": unknown})}, nil),
		},
		{
			name: "needs the playwright attribute",
			attrs: map[string]tftypes.Value{
				"name": str("Login flow"), "type": str("PLAYWRIGHT"), "interval": num(15), "location_type": str("locations"),
			},
			wantErr: "'playwright' attribute is required",
		},
		{
			name:    "playwright is for PLAYWRIGHT monitors only",
			attrs:   regionMonitor("HTTPS", map[string]tftypes.Value{"url": str("https://example.com"), "playwright": playwrightSettings(map[string]tftypes.Value{"script": str(testScript), "region": str("eu-central-1")})}),
			wantErr: "only supported for monitor type \"PLAYWRIGHT\"",
		},
		{
			name:    "runs in its own region",
			attrs:   browserCheck(nil, map[string]tftypes.Value{"location_type": str("region"), "region": str("europe")}),
			wantErr: "A PLAYWRIGHT monitor needs location_type \"locations\". It runs in its playwright region.",
		},
		{
			name:    "no locations",
			attrs:   browserCheck(nil, map[string]tftypes.Value{"location_ids": tftypes.NewValue(tftypes.List{ElementType: tftypes.Number}, []tftypes.Value{num(1)})}),
			wantErr: "Remove 'location_ids' and 'location_names'",
		},
		{name: "every 5 minutes", attrs: browserCheck(nil, map[string]tftypes.Value{"interval": num(5)})},
		{name: "every 3 hours", attrs: browserCheck(nil, map[string]tftypes.Value{"interval": num(180)})},
		{
			name:    "not every minute",
			attrs:   browserCheck(nil, map[string]tftypes.Value{"interval": num(1)}),
			wantErr: "PLAYWRIGHT monitors support intervals",
		},
		{
			name:    "alerts on the first failed check",
			attrs:   browserCheck(nil, map[string]tftypes.Value{"checks_down_to_alert": num(3)}),
			wantErr: "Remove 'checks_down_to_alert'",
		},
		{name: "one check to alert, spelled out", attrs: browserCheck(nil, map[string]tftypes.Value{"checks_down_to_alert": num(1)})},
		{
			name:    "empty script",
			attrs:   browserCheck(map[string]tftypes.Value{"script": str("  \n")}, nil),
			wantErr: "The script is empty.",
		},
		{
			name:    "script without the import",
			attrs:   browserCheck(map[string]tftypes.Value{"script": str("test('x', async () => {})")}, nil),
			wantErr: "must import from '@playwright/test'",
		},
		{
			name:    "script without a test",
			attrs:   browserCheck(map[string]tftypes.Value{"script": str("import { expect } from \"@playwright/test\"")}, nil),
			wantErr: "at least one test()",
		},
		{
			name:    "script over 64 KB",
			attrs:   browserCheck(map[string]tftypes.Value{"script": str(testScript + "//" + strings.Repeat("x", maxPlaywrightScriptBytes))}, nil),
			wantErr: "larger than 64 KB",
		},
		{
			name:    "variable name with a dash",
			attrs:   browserCheck(map[string]tftypes.Value{"env_vars": envVars(map[string]string{"BASE-URL": "x"})}, nil),
			wantErr: "\"BASE-URL\" cannot be used as an environment variable name",
		},
		{
			name:    "variable name the runner sets",
			attrs:   browserCheck(map[string]tftypes.Value{"secret_env_vars": envVars(map[string]string{"AWS_SECRET_ACCESS_KEY": "x"})}, nil),
			wantErr: "\"AWS_SECRET_ACCESS_KEY\" cannot be used as an environment variable name",
		},
		{
			name:    "value too long",
			attrs:   browserCheck(map[string]tftypes.Value{"env_vars": envVars(map[string]string{"TOKEN": strings.Repeat("x", maxPlaywrightEnvValueLength+1)})}, nil),
			wantErr: "The value of TOKEN is longer than 4096 characters.",
		},
		{
			name: "variable in both maps",
			attrs: browserCheck(map[string]tftypes.Value{
				"env_vars":        envVars(map[string]string{"TOKEN": "a"}),
				"secret_env_vars": envVars(map[string]string{"TOKEN": "b"}),
			}, nil),
			wantErr: "TOKEN is in both 'env_vars' and 'secret_env_vars'",
		},
		{
			name: "more than 50 variables",
			attrs: browserCheck(map[string]tftypes.Value{
				"env_vars":        envVars(tooMany),
				"secret_env_vars": envVars(map[string]string{"ONE_MORE": "x"}),
			}, nil),
			wantErr: "at most 50 environment variables",
		},
		{
			name:  "a runtime",
			attrs: browserCheck(map[string]tftypes.Value{"runtime": str("2027.02")}, nil),
		},
		{
			name:  "a runtime known after apply",
			attrs: browserCheck(map[string]tftypes.Value{"runtime": tftypes.NewValue(tftypes.String, tftypes.UnknownValue)}, nil),
		},
		{
			name:    "not a runtime",
			attrs:   browserCheck(map[string]tftypes.Value{"runtime": str("latest")}, nil),
			wantErr: "is not a runtime",
		},
		{
			name:    "no confirmation region",
			attrs:   browserCheck(nil, map[string]tftypes.Value{"confirmation_region": str("europe")}),
			wantErr: "Remove 'confirmation_region'",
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

func TestValidatePlaywrightKeepsSecretValuesOutOfErrors(t *testing.T) {
	secret := strings.Repeat("s3cr3t", 1000)
	errs := validate(t, browserCheck(map[string]tftypes.Value{"secret_env_vars": envVars(map[string]string{"TOKEN": secret})}, nil))
	if len(errs) == 0 {
		t.Fatal("want an error for a value over the limit")
	}
	for _, e := range errs {
		if strings.Contains(e, "s3cr3t") {
			t.Fatalf("error shows the secret value: %.80s", e)
		}
	}
}

func stringMap(t *testing.T, vars map[string]string) types.Map {
	t.Helper()
	elems := make(map[string]attr.Value, len(vars))
	for k, v := range vars {
		elems[k] = types.StringValue(v)
	}
	m, diags := types.MapValue(types.StringType, elems)
	if diags.HasError() {
		t.Fatalf("map: %v", diags)
	}
	return m
}

func playwrightObject(t *testing.T, script string, plain, secret types.Map) types.Object {
	t.Helper()
	return playwrightObjectOn(t, types.StringValue("2027.01"), script, plain, secret)
}

func playwrightObjectOn(t *testing.T, runtime types.String, script string, plain, secret types.Map) types.Object {
	t.Helper()
	obj, diags := types.ObjectValue(playwrightAttrTypes, map[string]attr.Value{
		"script":          types.StringValue(script),
		"region":          types.StringValue("eu-central-1"),
		"runtime":         runtime,
		"env_vars":        plain,
		"secret_env_vars": secret,
	})
	if diags.HasError() {
		t.Fatalf("object: %v", diags)
	}
	return obj
}

func TestPlaywrightInput(t *testing.T) {
	ctx := context.Background()

	t.Run("variables are sent by name, secrets marked", func(t *testing.T) {
		m := &MonitorModel{
			Type: types.StringValue("PLAYWRIGHT"),
			Playwright: playwrightObject(t, testScript,
				stringMap(t, map[string]string{"LOGIN_USER": "me@example.com", "BASE_URL": "https://example.com"}),
				stringMap(t, map[string]string{"LOGIN_PASSWORD": "hunter2"})),
		}
		input, diags := modelToInput(ctx, m, nil, true)
		if diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		pw := input.Playwright
		if pw == nil || pw.Script != testScript || pw.Region != "eu-central-1" {
			t.Fatalf("unexpected playwright input: %+v", pw)
		}
		want := []apiclient.PlaywrightEnvVarInput{
			{Name: "BASE_URL", Value: "https://example.com"},
			{Name: "LOGIN_PASSWORD", Value: "hunter2", Secret: true},
			{Name: "LOGIN_USER", Value: "me@example.com"},
		}
		if len(pw.EnvVars) != len(want) {
			t.Fatalf("envVars = %+v, want %+v", pw.EnvVars, want)
		}
		for i := range want {
			if pw.EnvVars[i] != want[i] {
				t.Fatalf("envVars[%d] = %+v, want %+v", i, pw.EnvVars[i], want[i])
			}
		}
	})

	t.Run("no variables are sent as an empty list", func(t *testing.T) {
		// The list replaces the stored one: left out or null, removed variables would stay
		m := &MonitorModel{
			Type:       types.StringValue("PLAYWRIGHT"),
			Playwright: playwrightObject(t, testScript, types.MapNull(types.StringType), types.MapNull(types.StringType)),
		}
		input, diags := modelToInput(ctx, m, nil, false)
		if diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(body), `"envVars":[]`) {
			t.Fatalf("body has no empty envVars: %s", body)
		}
	})

	t.Run("a runtime is sent, none is left out", func(t *testing.T) {
		noVars := types.MapNull(types.StringType)
		for name, tt := range map[string]struct {
			runtime types.String
			want    string
		}{
			"set":               {types.StringValue("2027.02"), `"runtime":"2027.02"`},
			"not set":           {types.StringNull(), ""},
			"known after apply": {types.StringUnknown(), ""},
		} {
			m := &MonitorModel{
				Type:       types.StringValue("PLAYWRIGHT"),
				Playwright: playwrightObjectOn(t, tt.runtime, testScript, noVars, noVars),
			}
			input, diags := modelToInput(ctx, m, nil, true)
			if diags.HasError() {
				t.Fatalf("%s: diagnostics: %v", name, diags)
			}
			body, err := json.Marshal(input.Playwright)
			if err != nil {
				t.Fatal(err)
			}
			// Left out, the API picks the default for a new check and keeps the runtime of an existing one
			if tt.want == "" && strings.Contains(string(body), "runtime") {
				t.Errorf("%s: body has a runtime: %s", name, body)
			}
			if tt.want != "" && !strings.Contains(string(body), tt.want) {
				t.Errorf("%s: body has no %s: %s", name, tt.want, body)
			}
		}
	})

	t.Run("other monitors send no playwright", func(t *testing.T) {
		input, _ := modelToInput(ctx, &MonitorModel{Type: types.StringValue("HTTPS"), Playwright: types.ObjectNull(playwrightAttrTypes)}, nil, true)
		body, _ := json.Marshal(input)
		if strings.Contains(string(body), "playwright") {
			t.Fatalf("body of an HTTPS monitor has playwright: %s", body)
		}
	})
}

func TestPlaywrightValue(t *testing.T) {
	ctx := context.Background()
	script := testScript
	baseURL := "https://example.com"
	fromAPI := &apiclient.Playwright{
		Region:      "eu-central-1",
		RetryRegion: "eu-west-2",
		Runtime:     "2027.01",
		Script:      &script,
		EnvVars: []apiclient.PlaywrightEnvVar{
			{Name: "LOGIN_PASSWORD", Secret: true},
			{Name: "BASE_URL", Value: &baseURL},
		},
	}

	read := func(t *testing.T, pw *apiclient.Playwright, existing types.Object) PlaywrightModel {
		t.Helper()
		var diags diag.Diagnostics
		obj := playwrightValue(ctx, pw, existing, &diags)
		if diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		var model PlaywrightModel
		if d := obj.As(ctx, &model, basetypes.ObjectAsOptions{}); d.HasError() {
			t.Fatalf("as: %v", d)
		}
		return model
	}

	t.Run("secret values come from the plan", func(t *testing.T) {
		planned := playwrightObject(t, testScript,
			stringMap(t, map[string]string{"BASE_URL": baseURL}),
			stringMap(t, map[string]string{"LOGIN_PASSWORD": "hunter2"}))

		var diags diag.Diagnostics
		if got := playwrightValue(ctx, fromAPI, planned, &diags); !got.Equal(planned) {
			t.Fatalf("playwright = %s, want the planned %s", got, planned)
		}
	})

	t.Run("the runtime is the one of the API", func(t *testing.T) {
		noVars := types.MapNull(types.StringType)
		// Not set: the API chose it. Stored: the check was moved off a retired runtime.
		for name, existing := range map[string]types.Object{
			"known after apply": playwrightObjectOn(t, types.StringUnknown(), testScript, noVars, noVars),
			"stored":            playwrightObjectOn(t, types.StringValue("2026.01"), testScript, noVars, noVars),
			"imported":          types.ObjectNull(playwrightAttrTypes),
		} {
			if got := read(t, fromAPI, existing).Runtime.ValueString(); got != "2027.01" {
				t.Errorf("%s: runtime = %q, want 2027.01", name, got)
			}
		}
	})

	t.Run("an imported check has its secrets with no value", func(t *testing.T) {
		got := read(t, fromAPI, types.ObjectNull(playwrightAttrTypes))
		if got.Script.ValueString() != testScript || got.Region.ValueString() != "eu-central-1" {
			t.Fatalf("unexpected settings: %+v", got)
		}
		if want := stringMap(t, map[string]string{"BASE_URL": baseURL}); !got.EnvVars.Equal(want) {
			t.Fatalf("env_vars = %s, want %s", got.EnvVars, want)
		}
		if want := stringMap(t, map[string]string{"LOGIN_PASSWORD": ""}); !got.SecretEnvVars.Equal(want) {
			t.Fatalf("secret_env_vars = %s, want %s", got.SecretEnvVars, want)
		}
	})

	t.Run("changes made outside Terraform show", func(t *testing.T) {
		stored := playwrightObject(t, "old script",
			stringMap(t, map[string]string{"BASE_URL": "https://old.example.com", "REMOVED": "x"}),
			stringMap(t, map[string]string{"LOGIN_PASSWORD": "hunter2", "REMOVED_SECRET": "y"}))
		got := read(t, fromAPI, stored)
		if got.Script.ValueString() != testScript {
			t.Fatalf("script = %q, want the one of the API", got.Script.ValueString())
		}
		if want := stringMap(t, map[string]string{"BASE_URL": baseURL}); !got.EnvVars.Equal(want) {
			t.Fatalf("env_vars = %s, want %s", got.EnvVars, want)
		}
		if want := stringMap(t, map[string]string{"LOGIN_PASSWORD": "hunter2"}); !got.SecretEnvVars.Equal(want) {
			t.Fatalf("secret_env_vars = %s, want %s", got.SecretEnvVars, want)
		}
	})

	t.Run("no variables: null, or the configured empty map", func(t *testing.T) {
		bare := &apiclient.Playwright{Region: "eu-central-1", Runtime: "2027.01", Script: &script}

		got := read(t, bare, playwrightObject(t, testScript, types.MapNull(types.StringType), types.MapNull(types.StringType)))
		if !got.EnvVars.IsNull() || !got.SecretEnvVars.IsNull() {
			t.Fatalf("env_vars = %s, secret_env_vars = %s, want both null", got.EnvVars, got.SecretEnvVars)
		}

		empty := stringMap(t, nil)
		got = read(t, bare, playwrightObject(t, testScript, empty, empty))
		if !got.EnvVars.Equal(empty) || !got.SecretEnvVars.Equal(empty) {
			t.Fatalf("env_vars = %s, secret_env_vars = %s, want both empty maps", got.EnvVars, got.SecretEnvVars)
		}
	})

	t.Run("an API key that cannot edit the monitor keeps what is stored", func(t *testing.T) {
		masked := &apiclient.Playwright{Region: "eu-central-1", Runtime: "2027.01", EnvVars: []apiclient.PlaywrightEnvVar{{Name: "BASE_URL"}, {Name: "LOGIN_PASSWORD", Secret: true}}}
		stored := playwrightObject(t, testScript,
			stringMap(t, map[string]string{"BASE_URL": baseURL}),
			stringMap(t, map[string]string{"LOGIN_PASSWORD": "hunter2"}))

		var diags diag.Diagnostics
		if got := playwrightValue(ctx, masked, stored, &diags); !got.Equal(stored) {
			t.Fatalf("playwright = %s, want the stored %s", got, stored)
		}
	})

	t.Run("other monitors have none", func(t *testing.T) {
		m := &MonitorModel{}
		if diags := apiToModel(ctx, &apiclient.Monitor{Type: "HTTPS"}, m); diags.HasError() {
			t.Fatalf("diagnostics: %v", diags)
		}
		if !m.Playwright.IsNull() {
			t.Fatalf("playwright = %s, want null", m.Playwright)
		}
	})
}

// A save in the app stores an empty target and its own timeouts on a browser
// check. None of them is a setting of the check, so none shows as a change.
func TestBrowserCheckSavedInTheAppShowsNoChange(t *testing.T) {
	ctx := context.Background()
	script := testScript
	empty, zero, five := "", 0, 5
	saved := &apiclient.Monitor{
		ID: 7, Type: "PLAYWRIGHT", Name: "Login flow",
		URL: &empty, Host: &empty, Port: &zero, RWTimeout: &five, ConnectionTimeout: &five,
		Playwright: &apiclient.Playwright{Region: "eu-central-1", Runtime: "2027.01", Script: &script},
	}

	stored := &MonitorModel{RWTimeout: types.Int64Value(10), ConnectionTimeout: types.Int64Value(10), Playwright: types.ObjectNull(playwrightAttrTypes)}
	if diags := apiToModel(ctx, saved, stored); diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if !stored.URL.IsNull() || !stored.Host.IsNull() || !stored.Port.IsNull() {
		t.Errorf("url = %s, host = %s, port = %s, want all null", stored.URL, stored.Host, stored.Port)
	}
	if stored.RWTimeout.ValueInt64() != 10 || stored.ConnectionTimeout.ValueInt64() != 10 {
		t.Errorf("rw_timeout = %s, connection_timeout = %s, want the stored 10", stored.RWTimeout, stored.ConnectionTimeout)
	}

	// With nothing stored (an import) the timeouts are the ones of the API
	imported := &MonitorModel{Playwright: types.ObjectNull(playwrightAttrTypes)}
	if diags := apiToModel(ctx, saved, imported); diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if imported.RWTimeout.ValueInt64() != 5 || imported.ConnectionTimeout.ValueInt64() != 5 {
		t.Errorf("rw_timeout = %s, connection_timeout = %s, want 5", imported.RWTimeout, imported.ConnectionTimeout)
	}

	// Other monitor types take what the API has
	saved.Type, saved.Playwright = "HTTPS", nil
	other := &MonitorModel{RWTimeout: types.Int64Value(10), ConnectionTimeout: types.Int64Value(10), Playwright: types.ObjectNull(playwrightAttrTypes)}
	if diags := apiToModel(ctx, saved, other); diags.HasError() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if other.RWTimeout.ValueInt64() != 5 || other.URL.IsNull() || other.Port.IsNull() {
		t.Errorf("an HTTPS monitor must take the API values: rw_timeout = %s, url = %s, port = %s", other.RWTimeout, other.URL, other.Port)
	}
}
