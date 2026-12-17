package monitor

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
)

// Limits of a browser check, as the API applies them.
const (
	maxPlaywrightScriptBytes    = 64 * 1024
	maxPlaywrightEnvVars        = 50
	maxPlaywrightEnvNameLength  = 64
	maxPlaywrightEnvValueLength = 4096
)

// playwrightIntervals are the run intervals of a browser check, in minutes.
// The plan sets the shortest one an organization can use.
var playwrightIntervals = map[int64]bool{5: true, 10: true, 15: true, 30: true, 60: true, 180: true, 360: true, 720: true, 1440: true}

var (
	playwrightImportPattern = regexp.MustCompile(`['"]@playwright/test['"]`)
	playwrightTestPattern   = regexp.MustCompile(`\btest(\.\w+)*\s*\(`)
	playwrightRuntimeID     = regexp.MustCompile(`^\d{4}\.\d{2}$`)
	playwrightEnvName       = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// Names the runner or its runtime sets itself.
	playwrightReservedEnvName = regexp.MustCompile(`^(AWS_|LAMBDA_|_|PLAYWRIGHT_|PW|NODE_|LD_)|^(PATH|HOME|TMPDIR|LANG|TZ|CI|FORCE_COLOR|NO_COLOR)$`)
)

// ownRegionMonitorTypes run in the region of their own settings attribute
// instead of at locations.
var ownRegionMonitorTypes = map[string]string{"PAGESPEED": "page_speed", "PLAYWRIGHT": "playwright"}

// playwrightScriptProblem tells why a script cannot be a browser check, or "".
// Only what is cheap to tell without running it: a script that does not load
// fails its first run with the error.
func playwrightScriptProblem(script string) string {
	switch {
	case strings.TrimSpace(script) == "":
		return "The script is empty."
	case len(script) > maxPlaywrightScriptBytes:
		return fmt.Sprintf("The script is larger than %d KB.", maxPlaywrightScriptBytes/1024)
	case !playwrightImportPattern.MatchString(script):
		return "The script must import from '@playwright/test'."
	case !playwrightTestPattern.MatchString(script):
		return "The script must contain at least one test()."
	}
	return ""
}

// validatePlaywright checks the playwright attribute against the monitor type,
// and the settings of a PLAYWRIGHT monitor against the limits of the API.
func validatePlaywright(ctx context.Context, data *MonitorModel, monitorType string, diags *diag.Diagnostics) {
	if monitorType != "PLAYWRIGHT" {
		if !data.Playwright.IsNull() && !data.Playwright.IsUnknown() {
			diags.AddAttributeError(
				path.Root("playwright"),
				"Browser Check Settings Not Supported",
				fmt.Sprintf("The 'playwright' attribute is only supported for monitor type \"PLAYWRIGHT\", not %q.", monitorType),
			)
		}
		return
	}

	// A failed run is tried again from another region before it counts, so the
	// API alerts on the first failed check.
	for name, value := range map[string]types.Int64{"locations_down_to_alert": data.LocationsDownToAlert, "checks_down_to_alert": data.ChecksDownToAlert} {
		if !value.IsNull() && !value.IsUnknown() && value.ValueInt64() != 1 {
			diags.AddAttributeError(
				path.Root(name),
				"Not Supported for PLAYWRIGHT Monitors",
				fmt.Sprintf("A PLAYWRIGHT monitor alerts on its first failed check: a failed run is tried again from another region before it counts. Remove '%s'.", name),
			)
		}
	}

	if data.Playwright.IsNull() {
		diags.AddAttributeError(
			path.Root("playwright"),
			"Missing Required Attribute",
			"The 'playwright' attribute is required for monitor type \"PLAYWRIGHT\".",
		)
		return
	}
	if data.Playwright.IsUnknown() {
		return
	}

	var pw PlaywrightModel
	diags.Append(data.Playwright.As(ctx, &pw, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return
	}

	if !pw.Script.IsNull() && !pw.Script.IsUnknown() {
		if problem := playwrightScriptProblem(pw.Script.ValueString()); problem != "" {
			diags.AddAttributeError(path.Root("playwright").AtName("script"), "Invalid Browser Check Script", problem)
		}
	}

	// Which runtimes there are changes over time, so only the form is checked
	// here; the API tells which ones can be chosen.
	if !pw.Runtime.IsNull() && !pw.Runtime.IsUnknown() && !playwrightRuntimeID.MatchString(pw.Runtime.ValueString()) {
		diags.AddAttributeError(
			path.Root("playwright").AtName("runtime"),
			"Invalid Browser Check Runtime",
			fmt.Sprintf("%q is not a runtime. A runtime looks like \"2027.02\"; the statusdrift_playwright_regions data source lists the ones a check can run on.", pw.Runtime.ValueString()),
		)
	}

	plain := playwrightEnvValues(ctx, pw.EnvVars, diags)
	secret := playwrightEnvValues(ctx, pw.SecretEnvVars, diags)
	if len(plain)+len(secret) > maxPlaywrightEnvVars {
		diags.AddAttributeError(
			path.Root("playwright"),
			"Too Many Environment Variables",
			fmt.Sprintf("A browser check has at most %d environment variables, 'env_vars' and 'secret_env_vars' together.", maxPlaywrightEnvVars),
		)
	}
	for attrName, vars := range map[string]map[string]types.String{"env_vars": plain, "secret_env_vars": secret} {
		attrPath := path.Root("playwright").AtName(attrName)
		for _, name := range sortedKeys(vars) {
			if len(name) > maxPlaywrightEnvNameLength || !playwrightEnvName.MatchString(name) || playwrightReservedEnvName.MatchString(name) {
				diags.AddAttributeError(
					attrPath,
					"Invalid Environment Variable Name",
					fmt.Sprintf("%q cannot be used as an environment variable name. A name has letters, digits and underscores, does not start with a digit, is at most %d characters long and is not one the runner sets itself (PATH, HOME, CI, and names that start with AWS_, LAMBDA_, PLAYWRIGHT_, PW, NODE_, LD_ or an underscore).", name, maxPlaywrightEnvNameLength),
				)
			}
			// The value of a secret stays out of the message.
			if value := vars[name]; !value.IsNull() && !value.IsUnknown() && len(value.ValueString()) > maxPlaywrightEnvValueLength {
				diags.AddAttributeError(
					attrPath,
					"Environment Variable Value Too Long",
					fmt.Sprintf("The value of %s is longer than %d characters.", name, maxPlaywrightEnvValueLength),
				)
			}
			if _, both := plain[name]; both && attrName == "secret_env_vars" {
				diags.AddAttributeError(
					attrPath,
					"Environment Variable Set Twice",
					fmt.Sprintf("%s is in both 'env_vars' and 'secret_env_vars'. Keep it in one of them.", name),
				)
			}
		}
	}
}

// playwrightEnvValues reads a map of environment variables; null and unknown
// maps have none.
func playwrightEnvValues(ctx context.Context, vars types.Map, diags *diag.Diagnostics) map[string]types.String {
	values := map[string]types.String{}
	if vars.IsNull() || vars.IsUnknown() {
		return values
	}
	diags.Append(vars.ElementsAs(ctx, &values, false)...)
	return values
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// playwrightInput builds the playwright object of a monitor request, or nil
// for a monitor with no browser check settings.
func playwrightInput(ctx context.Context, settings types.Object, diags *diag.Diagnostics) *apiclient.PlaywrightInput {
	if settings.IsNull() || settings.IsUnknown() {
		return nil
	}

	var pw PlaywrightModel
	diags.Append(settings.As(ctx, &pw, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}

	plain := playwrightEnvValues(ctx, pw.EnvVars, diags)
	secret := playwrightEnvValues(ctx, pw.SecretEnvVars, diags)

	// The list replaces the stored one, so a check with no variables sends an
	// empty list. Sorted by name to send the same request for the same settings.
	envVars := make([]apiclient.PlaywrightEnvVarInput, 0, len(plain)+len(secret))
	for _, name := range sortedKeys(plain) {
		envVars = append(envVars, apiclient.PlaywrightEnvVarInput{Name: name, Value: plain[name].ValueString()})
	}
	for _, name := range sortedKeys(secret) {
		envVars = append(envVars, apiclient.PlaywrightEnvVarInput{Name: name, Value: secret[name].ValueString(), Secret: true})
	}
	sort.SliceStable(envVars, func(i, j int) bool { return envVars[i].Name < envVars[j].Name })

	// Null or unknown is "": left out of the request, the API picks the
	// default runtime for a new check and keeps the runtime of an existing one.
	return &apiclient.PlaywrightInput{
		Script:  pw.Script.ValueString(),
		Region:  pw.Region.ValueString(),
		Runtime: pw.Runtime.ValueString(),
		EnvVars: envVars,
	}
}

// playwrightValue is the playwright attribute for what the API returns.
// existing is the planned or stored attribute: the API never returns the value
// of a secret, so the values of secret_env_vars are taken from it.
func playwrightValue(ctx context.Context, pw *apiclient.Playwright, existing types.Object, diags *diag.Diagnostics) types.Object {
	if pw == nil {
		return types.ObjectNull(playwrightAttrTypes)
	}

	var prev PlaywrightModel
	if !existing.IsNull() && !existing.IsUnknown() {
		diags.Append(existing.As(ctx, &prev, basetypes.ObjectAsOptions{})...)
	}
	prevPlain := playwrightEnvValues(ctx, prev.EnvVars, diags)
	prevSecret := playwrightEnvValues(ctx, prev.SecretEnvVars, diags)

	// The script and plain values are only returned to an API key that may edit
	// the monitor; without them, what is known stays.
	script := prev.Script
	if pw.Script != nil {
		script = types.StringValue(*pw.Script)
	} else if script.IsUnknown() {
		script = types.StringNull()
	}

	plain := map[string]attr.Value{}
	secret := map[string]attr.Value{}
	for _, v := range pw.EnvVars {
		switch {
		case v.Secret:
			// A secret added outside Terraform has no known value: the empty
			// string shows as a change until the configuration sets or drops it.
			secret[v.Name] = knownOrEmpty(prevSecret[v.Name])
		case v.Value != nil:
			plain[v.Name] = types.StringValue(*v.Value)
		default:
			plain[v.Name] = knownOrEmpty(prevPlain[v.Name])
		}
	}

	obj, d := types.ObjectValue(playwrightAttrTypes, map[string]attr.Value{
		"script":          script,
		"region":          types.StringValue(pw.Region),
		"runtime":         types.StringValue(pw.Runtime),
		"env_vars":        playwrightEnvMap(plain, prev.EnvVars, diags),
		"secret_env_vars": playwrightEnvMap(secret, prev.SecretEnvVars, diags),
	})
	diags.Append(d...)
	return obj
}

func knownOrEmpty(v types.String) types.String {
	if v.IsNull() || v.IsUnknown() {
		return types.StringValue("")
	}
	return v
}

// playwrightEnvMap is null for a check with no such variables, unless the
// configuration has an empty map: null and {} are different values to Terraform.
func playwrightEnvMap(vars map[string]attr.Value, existing types.Map, diags *diag.Diagnostics) types.Map {
	if len(vars) == 0 && (existing.IsNull() || existing.IsUnknown()) {
		return types.MapNull(types.StringType)
	}
	value, d := types.MapValue(types.StringType, vars)
	diags.Append(d...)
	return value
}
