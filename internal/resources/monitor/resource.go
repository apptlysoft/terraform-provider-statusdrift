package monitor

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/float64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/apptlysoft/terraform-provider-statusdrift/internal/apiclient"
	"github.com/apptlysoft/terraform-provider-statusdrift/internal/helpers"
)

var (
	_ resource.Resource                   = &monitorResource{}
	_ resource.ResourceWithImportState    = &monitorResource{}
	_ resource.ResourceWithValidateConfig = &monitorResource{}
)

type monitorResource struct {
	client *apiclient.Client
}

func NewResource() resource.Resource {
	return &monitorResource{}
}

func (r *monitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitor"
}

func (r *monitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a StatusDrift monitor.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description: "The unique identifier of the monitor.",
				Computed:    true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Description: "The name of the monitor.",
				Required:    true,
			},
			"type": schema.StringAttribute{
				Description: "The type of monitor. Valid values: HTTPS, HTTP_KEYWORD, HTTPS_CERT, TCP, TCP_CERT, UDP, PING, PUSH, DNS, PAGESPEED, PLAYWRIGHT. HTTPS_CERT watches the TLS certificate of a site and TCP_CERT the TLS certificate of a mail server or another TCP service. A PAGESPEED monitor runs Lighthouse audits of a page and needs the page_speed attribute. A PLAYWRIGHT monitor is a browser check: it runs a Playwright script in headless Chromium and needs the playwright attribute.",
				Required:    true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					stringvalidator.OneOf(
						"HTTPS",
						"HTTP_KEYWORD",
						"HTTPS_CERT",
						"TCP",
						"TCP_CERT",
						"UDP",
						"PING",
						"PUSH",
						"DNS",
						"PAGESPEED",
						"PLAYWRIGHT",
					),
				},
			},
			"interval": schema.Int64Attribute{
				Description: "The monitoring interval in minutes. Valid values depend on monitor type: DNS [60,120,180,240,360,480,720,1440], PAGESPEED [60,180,360,720,1440], PLAYWRIGHT [5,10,15,30,60,180,360,720,1440], all other types [0,1,5,10,15,30,60,1440]. The plan sets the shortest interval an organization can use.",
				Required:    true,
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the monitor is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"location_type": schema.StringAttribute{
				Description: "Location selection type. Valid values: locations, region. PAGESPEED and PLAYWRIGHT monitors need \"locations\" and no location_ids or location_names: they run in their page_speed or playwright region.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("locations", "region"),
				},
			},
			"location_ids": schema.ListAttribute{
				Description: "List of location IDs to check from. Use this or location_names when location_type is 'locations'.",
				Optional:    true,
				ElementType: types.Int64Type,
			},
			"location_names": schema.ListAttribute{
				Description: "List of location keys to check from (e.g. \"us-nyc-1\", \"eu-west-1\"). Resolved to IDs via the API. Use this or location_ids when location_type is 'locations'.",
				Optional:    true,
				ElementType: types.StringType,
			},
			"region": schema.StringAttribute{
				Description: "The region to check from, e.g. \"europe\" (see the region of the statusdrift_locations data source). Required when location_type is 'region'.",
				Optional:    true,
			},
			"confirmation_region": schema.StringAttribute{
				Description: "A second region that confirms an outage before it is alerted on. When the monitor's region reports it down, one location in the confirmation region checks it once: if it is down there too, the incident opens; if it is reached from there, the outage is regional and is recorded without an incident or an alert. If the confirmation check cannot report back, the incident opens as usual. Needs location_type 'region', must differ from region, and the region needs a location that can run the monitor type. Not for PUSH, PAGESPEED or PLAYWRIGHT monitors. Leave it out to alert without confirmation.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 32),
				},
			},

			// HTTP fields
			"url": schema.StringAttribute{
				Description: "The URL to monitor. Required for HTTPS, HTTP_KEYWORD, and HTTPS_CERT monitor types.",
				Optional:    true,
			},
			"http_method": schema.StringAttribute{
				Description: "The HTTP method to use. Valid values: HEAD, GET, POST, PUT, PATCH, DELETE.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("HEAD", "GET", "POST", "PUT", "PATCH", "DELETE"),
				},
			},
			"expected_status_code": schema.StringAttribute{
				Description: "The expected HTTP status code (e.g., '200' or '200-299').",
				Optional:    true,
			},
			"http_post_body": schema.StringAttribute{
				Description: "The body to send with POST/PUT/PATCH requests.",
				Optional:    true,
			},
			"http_content_type": schema.StringAttribute{
				Description: "The Content-Type header for POST/PUT/PATCH requests.",
				Optional:    true,
			},
			"max_redirects": schema.Int64Attribute{
				Description: "Maximum number of redirects to follow (0-20).",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(0, 20),
				},
			},
			"allow_invalid_certificate": schema.BoolAttribute{
				Description: "Whether to allow invalid SSL certificates. On HTTPS_CERT and TCP_CERT monitors, an invalid certificate then does not fail the check.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"cert_expiry_thresholds": schema.SetAttribute{
				Description: "HTTPS_CERT and TCP_CERT monitors only: the days before the certificate expires at which to alert (1-365 each, at most 10). The incident opens at the largest and is announced again at each of the others. Defaults to [30, 14, 7, 1]. Other monitor types alert once, 20 days before expiry, and leave this null.",
				Optional:    true,
				Computed:    true,
				ElementType: types.Int64Type,
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, maxCertExpiryThresholds),
					setvalidator.ValueInt64sAre(int64validator.Between(1, 365)),
				},
				PlanModifiers: []planmodifier.Set{
					certExpiryThresholdsDefault{},
				},
			},
			"cache_buster": schema.BoolAttribute{
				Description: "Whether to append a cache-busting query parameter.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"http_auth": schema.BoolAttribute{
				Description: "Whether HTTP authentication is enabled.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"http_username": schema.StringAttribute{
				Description: "The HTTP authentication username.",
				Optional:    true,
				Sensitive:   true,
			},
			"http_password": schema.StringAttribute{
				Description: "The HTTP authentication password.",
				Optional:    true,
				Sensitive:   true,
			},
			"rw_timeout": schema.Int64Attribute{
				Description: "Read/write timeout in seconds (1-45).",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(10),
				Validators: []validator.Int64{
					int64validator.Between(1, 45),
				},
			},
			"connection_timeout": schema.Int64Attribute{
				Description: "Connection timeout in seconds (1-45).",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(10),
				Validators: []validator.Int64{
					int64validator.Between(1, 45),
				},
			},

			// HTTP_KEYWORD fields
			"keyword": schema.StringAttribute{
				Description: "The keyword to search for in the response body. Used with HTTP_KEYWORD type.",
				Optional:    true,
			},
			"keyword_negation": schema.BoolAttribute{
				Description: "Whether to negate the keyword check (alert when keyword IS found).",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},

			// TCP/UDP/PING fields
			"host": schema.StringAttribute{
				Description: "The hostname or IP to monitor. Required for TCP, TCP_CERT, UDP, and PING monitor types.",
				Optional:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The port to monitor. Required for TCP and UDP (10-65535) and for TCP_CERT (1-65535, e.g. 465 for SMTPS or 993 for IMAPS) monitor types.",
				Optional:    true,
				Validators: []validator.Int64{
					int64validator.Between(1, 65535),
				},
			},

			// DNS fields
			"dns_hostname": schema.StringAttribute{
				Description: "The hostname to perform DNS lookup on. Required for DNS monitor type.",
				Optional:    true,
			},
			"dns_monitoring_mode": schema.StringAttribute{
				Description: "DNS monitoring mode. Valid values: discovery, manual.",
				Optional:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("discovery", "manual"),
				},
			},
			"dns_servers": schema.ListAttribute{
				Description: "List of DNS servers to query (max 10).",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.List{
					listvalidator.SizeAtMost(10),
				},
			},

			// Group / tags
			"monitor_group_id": schema.Int64Attribute{
				Description: "The monitor group ID this monitor belongs to.",
				Optional:    true,
			},
			"tag_ids": schema.ListAttribute{
				Description: "List of tag IDs assigned to this monitor.",
				Optional:    true,
				ElementType: types.Int64Type,
			},

			// Alert thresholds
			"locations_down_to_alert": schema.Int64Attribute{
				Description: "Number of locations that must be down before alerting (1-10). Not used for PLAYWRIGHT monitors.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(1),
				Validators: []validator.Int64{
					int64validator.Between(1, 10),
				},
			},
			"checks_down_to_alert": schema.Int64Attribute{
				Description: "Number of consecutive checks that must fail before alerting (1-10). Not used for PAGESPEED monitors: set page_speed.breaches_to_alert instead. Not used for PLAYWRIGHT monitors either: a failed run is tried again from another region, and the check alerts when that fails too.",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(1),
				Validators: []validator.Int64{
					int64validator.Between(1, 10),
				},
			},
			"warning_threshold_ms": schema.Int64Attribute{
				Description: "Response time threshold in milliseconds for warning status (100-60000).",
				Optional:    true,
				Computed:    true,
				Default:     int64default.StaticInt64(20000),
				Validators: []validator.Int64{
					int64validator.Between(100, 60000),
				},
			},

			// PAGESPEED settings
			"page_speed": schema.SingleNestedAttribute{
				Description: "Page speed settings. Required for PAGESPEED monitors, not allowed for other types. Thresholds are optional; an audit that breaks any of them counts as a breach.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"device": schema.StringAttribute{
						Description: "The device the page is audited as. Valid values: mobile, desktop. Cannot be changed after creation. To audit a page on both, create two monitors and link them with pair_with_monitor_id.",
						Required:    true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.RequiresReplace(),
						},
						Validators: []validator.String{
							stringvalidator.OneOf("mobile", "desktop"),
						},
					},
					"region": schema.StringAttribute{
						Description: "The region the audit runs in, e.g. \"eu-central-1\". See the statusdrift_page_speed_regions data source.",
						Required:    true,
					},
					"min_performance_score": schema.Int64Attribute{
						Description: "Breach when the Lighthouse performance score is below this (1-100).",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.Between(1, 100),
						},
					},
					"max_lcp_ms": schema.Int64Attribute{
						Description: "Breach when Largest Contentful Paint, in milliseconds, is above this (100-60000).",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.Between(100, 60000),
						},
					},
					"max_cls": schema.Float64Attribute{
						Description: "Breach when Cumulative Layout Shift is above this (0-5).",
						Optional:    true,
						Validators: []validator.Float64{
							float64validator.Between(0, 5),
						},
					},
					"max_tbt_ms": schema.Int64Attribute{
						Description: "Breach when Total Blocking Time, in milliseconds, is above this (0-60000).",
						Optional:    true,
						Validators: []validator.Int64{
							int64validator.Between(0, 60000),
						},
					},
					"breaches_to_alert": schema.Int64Attribute{
						Description: "Consecutive breaching audits before an incident opens (1-10).",
						Optional:    true,
						Computed:    true,
						Default:     int64default.StaticInt64(2),
						Validators: []validator.Int64{
							int64validator.Between(1, 10),
						},
					},
					"pair_with_monitor_id": schema.Int64Attribute{
						Description: "The ID of an existing, unpaired page speed monitor of the other device and the same page. The two become a desktop and mobile pair. Only used when the monitor is created; changing it to another monitor replaces this one.",
						Optional:    true,
						PlanModifiers: []planmodifier.Int64{
							int64planmodifier.RequiresReplaceIf(
								func(_ context.Context, req planmodifier.Int64Request, resp *int64planmodifier.RequiresReplaceIfFuncResponse) {
									// An imported monitor has no recorded partner: adopting one is not a change.
									resp.RequiresReplace = !req.StateValue.IsNull() && !req.PlanValue.IsNull() && !req.PlanValue.IsUnknown()
								},
								"Changing the monitor to pair with replaces the monitor.",
								"Changing the monitor to pair with replaces the monitor.",
							),
						},
					},
				},
			},

			// PLAYWRIGHT settings
			"playwright": schema.SingleNestedAttribute{
				Description: "Browser check settings. Required for PLAYWRIGHT monitors, not allowed for other types. The check runs one Playwright script in headless Chromium, in one region. A failed run is tried once more from the closest other region before the check counts as failed.",
				Optional:    true,
				Attributes: map[string]schema.Attribute{
					"script": schema.StringAttribute{
						Description: "One @playwright/test spec, TypeScript or JavaScript, at most 64 KB, e.g. file(\"${path.module}/checkout.spec.ts\"). It may import @playwright/test, otpauth, axios, jsonwebtoken and @faker-js/faker. The whole run has 120 seconds.",
						Required:    true,
					},
					"region": schema.StringAttribute{
						Description: "The region the check runs in, e.g. \"eu-central-1\". See the statusdrift_playwright_regions data source.",
						Required:    true,
					},
					"runtime": schema.StringAttribute{
						Description: "The runtime the script runs on: a pinned set of Playwright and Node versions, e.g. \"2027.02\". See the statusdrift_playwright_regions data source. Leave it out to give a new check the default runtime and to keep an existing check on the runtime it has. A deprecated runtime can be chosen until its end of life; after that the check moves to the default runtime, and a configuration that still names the retired one has to be changed.",
						Optional:    true,
						Computed:    true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"env_vars": schema.MapAttribute{
						Description: "Environment variables of the script, read as process.env.NAME. Names have letters, digits and underscores. At most 50 variables, env_vars and secret_env_vars together, each value at most 4096 characters.",
						Optional:    true,
						ElementType: types.StringType,
					},
					"secret_env_vars": schema.MapAttribute{
						Description: "Environment variables of the script that are secret, such as a password: the API never returns their values and masks them in errors, output and the stored report. Terraform keeps the values in its state, and cannot see a value that was changed outside Terraform.",
						Optional:    true,
						Sensitive:   true,
						ElementType: types.StringType,
					},
				},
			},
		},
		Blocks: map[string]schema.Block{
			"alert": schema.ListNestedBlock{
				Description: "Alert configuration blocks.",
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"notification_channel_ids": schema.ListAttribute{
							Description: "List of notification channel IDs to notify.",
							Required:    true,
							ElementType: types.Int64Type,
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
							},
						},
						"conditions": schema.ListAttribute{
							Description: "List of alert conditions.",
							Required:    true,
							ElementType: types.StringType,
							Validators: []validator.List{
								listvalidator.SizeAtLeast(1),
							},
						},
						"delay_minutes": schema.Int64Attribute{
							Description: "Delay in minutes before sending the alert.",
							Optional:    true,
						},
						"enabled": schema.BoolAttribute{
							Description: "Whether this alert is enabled.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(true),
						},
						"recurring_interval_minutes": schema.Int64Attribute{
							Description: "Interval in minutes for recurring alerts.",
							Optional:    true,
						},
						"max_recurrences": schema.Int64Attribute{
							Description: "Maximum number of recurring alert notifications.",
							Optional:    true,
						},
						"notify_on_call": schema.BoolAttribute{
							Description: "Whether this alert should trigger the on-call escalation policy.",
							Optional:    true,
							Computed:    true,
							Default:     booldefault.StaticBool(false),
						},
						"on_call_policy_id": schema.Int64Attribute{
							Description: "On-call policy ID to use for this alert. When null and notify_on_call is true, the organization default policy is used.",
							Optional:    true,
						},
					},
				},
			},
			"assertion": schema.ListNestedBlock{
				Description: "Response body assertion blocks. Only supported for HTTPS and HTTP_KEYWORD monitor types. Maximum 10 per monitor.",
				Validators: []validator.List{
					listvalidator.SizeAtMost(10),
				},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"type": schema.StringAttribute{
							Description: "The assertion type. Valid values: json_path, xpath, regex.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf("json_path", "xpath", "regex"),
							},
						},
						"expression": schema.StringAttribute{
							Description: "The expression to evaluate (JSONPath, XPath, or regex pattern). Maximum 500 characters.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtMost(500),
							},
						},
						"comparison": schema.StringAttribute{
							Description: "The comparison operator. Valid values depend on assertion type.",
							Required:    true,
							Validators: []validator.String{
								stringvalidator.OneOf(
									"equals", "not_equals", "contains", "not_contains",
									"greater_than", "less_than",
									"exists", "not_exists", "is_empty", "is_not_empty",
									"matches", "not_matches",
								),
							},
						},
						"expected_value": schema.StringAttribute{
							Description: "The expected value for comparison. Required for equals, not_equals, contains, not_contains, greater_than, less_than. Maximum 1000 characters.",
							Optional:    true,
							Validators: []validator.String{
								stringvalidator.LengthAtMost(1000),
							},
						},
					},
				},
			},
		},
	}
}

// ValidateConfig validates the monitor configuration based on its type.
func (r *monitorResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data MonitorModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// If type is unknown (e.g. a variable), we cannot validate type-specific fields.
	// Other values that are unknown (variables during validate, attributes of other
	// resources during plan) are not missing: only null ones are.
	if data.Type.IsUnknown() {
		return
	}

	monitorType := data.Type.ValueString()

	switch monitorType {
	case "HTTPS", "HTTP_KEYWORD", "HTTPS_CERT":
		if data.URL.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("url"),
				"Missing Required Attribute",
				fmt.Sprintf("The 'url' attribute is required for monitor type %q.", monitorType),
			)
		}
	case "TCP", "UDP", "TCP_CERT":
		if data.Host.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("host"),
				"Missing Required Attribute",
				fmt.Sprintf("The 'host' attribute is required for monitor type %q.", monitorType),
			)
		}
		if data.Port.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("port"),
				"Missing Required Attribute",
				fmt.Sprintf("The 'port' attribute is required for monitor type %q.", monitorType),
			)
		} else if monitorType != "TCP_CERT" && !data.Port.IsUnknown() && data.Port.ValueInt64() < 10 {
			resp.Diagnostics.AddAttributeError(
				path.Root("port"),
				"Invalid Port",
				fmt.Sprintf("The 'port' of a %s monitor must be between 10 and 65535.", monitorType),
			)
		}
	case "PING":
		if data.Host.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("host"),
				"Missing Required Attribute",
				"The 'host' attribute is required for monitor type \"PING\".",
			)
		}
	case "DNS":
		if data.DNSHostname.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("dns_hostname"),
				"Missing Required Attribute",
				"The 'dns_hostname' attribute is required for monitor type \"DNS\".",
			)
		}
	case "PAGESPEED":
		if data.URL.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("url"),
				"Missing Required Attribute",
				"The 'url' attribute is required for monitor type \"PAGESPEED\".",
			)
		}
		if data.PageSpeed.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("page_speed"),
				"Missing Required Attribute",
				"The 'page_speed' attribute is required for monitor type \"PAGESPEED\".",
			)
		}
	}

	// PAGESPEED and PLAYWRIGHT monitors run in the region of their own settings
	settingsAttr, ownRegion := ownRegionMonitorTypes[monitorType]
	if ownRegion {
		if !data.LocationType.IsNull() && !data.LocationType.IsUnknown() && data.LocationType.ValueString() != "locations" {
			resp.Diagnostics.AddAttributeError(
				path.Root("location_type"),
				"Invalid Location Type",
				fmt.Sprintf("A %s monitor needs location_type \"locations\". It runs in its %s region.", monitorType, settingsAttr),
			)
		}
		if !data.LocationIDs.IsNull() || !data.LocationNames.IsNull() {
			resp.Diagnostics.AddError(
				"Locations Not Supported",
				fmt.Sprintf("A %s monitor runs in its %s region. Remove 'location_ids' and 'location_names'.", monitorType, settingsAttr),
			)
		}
	}

	if monitorType != "PAGESPEED" && !data.PageSpeed.IsNull() && !data.PageSpeed.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("page_speed"),
			"Page Speed Settings Not Supported",
			fmt.Sprintf("The 'page_speed' attribute is only supported for monitor type \"PAGESPEED\", not %q.", monitorType),
		)
	}

	validatePlaywright(ctx, &data, monitorType, &resp.Diagnostics)

	if !isCertificateMonitorType(monitorType) && !data.CertExpiryThresholds.IsNull() {
		resp.Diagnostics.AddAttributeError(
			path.Root("cert_expiry_thresholds"),
			"Certificate Expiry Thresholds Not Supported",
			fmt.Sprintf("The 'cert_expiry_thresholds' attribute is only supported for monitor types \"HTTPS_CERT\" and \"TCP_CERT\", not %q. Other monitors alert once, 20 days before the certificate expires.", monitorType),
		)
	}

	validateConfirmationRegion(&data, monitorType, resp)

	// Validate interval values based on type.
	if !data.Interval.IsNull() && !data.Interval.IsUnknown() {
		interval := data.Interval.ValueInt64()
		if monitorType == "PAGESPEED" {
			validPageSpeedIntervals := map[int64]bool{60: true, 180: true, 360: true, 720: true, 1440: true}
			if !validPageSpeedIntervals[interval] {
				resp.Diagnostics.AddAttributeError(
					path.Root("interval"),
					"Invalid Interval for PAGESPEED Monitor",
					"PAGESPEED monitors support intervals: 60, 180, 360, 720, 1440.",
				)
			}
		} else if monitorType == "PLAYWRIGHT" {
			if !playwrightIntervals[interval] {
				resp.Diagnostics.AddAttributeError(
					path.Root("interval"),
					"Invalid Interval for PLAYWRIGHT Monitor",
					"PLAYWRIGHT monitors support intervals: 5, 10, 15, 30, 60, 180, 360, 720, 1440.",
				)
			}
		} else if monitorType == "DNS" {
			validDNSIntervals := map[int64]bool{60: true, 120: true, 180: true, 240: true, 360: true, 480: true, 720: true, 1440: true}
			if !validDNSIntervals[interval] {
				resp.Diagnostics.AddAttributeError(
					path.Root("interval"),
					"Invalid Interval for DNS Monitor",
					"DNS monitors support intervals: 60, 120, 180, 240, 360, 480, 720, 1440.",
				)
			}
		} else {
			validIntervals := map[int64]bool{0: true, 1: true, 5: true, 10: true, 15: true, 30: true, 60: true, 1440: true}
			if !validIntervals[interval] {
				resp.Diagnostics.AddAttributeError(
					path.Root("interval"),
					"Invalid Interval",
					"Monitors other than DNS, PAGESPEED and PLAYWRIGHT support intervals: 0, 1, 5, 10, 15, 30, 60, 1440.",
				)
			}
		}
	}

	// Validate location_ids and location_names are mutually exclusive
	idsSet := !data.LocationIDs.IsNull()
	namesSet := !data.LocationNames.IsNull()
	if idsSet && namesSet {
		resp.Diagnostics.AddError(
			"Conflicting Location Configuration",
			"Only one of 'location_ids' or 'location_names' may be specified, not both.",
		)
	}

	// When location_type is "locations", one of location_ids or location_names is required
	// Skip if either value is unknown (e.g. from a variable) — will be validated at plan/apply time
	idsUnknown := data.LocationIDs.IsUnknown()
	namesUnknown := data.LocationNames.IsUnknown()
	if !ownRegion && !data.LocationType.IsUnknown() && data.LocationType.ValueString() == "locations" && !idsSet && !namesSet && !idsUnknown && !namesUnknown {
		resp.Diagnostics.AddError(
			"Missing Location Configuration",
			"One of 'location_ids' or 'location_names' is required when location_type is 'locations'.",
		)
	}

	// Validate assertions are only used with HTTP-based monitor types
	if !data.Assertions.IsNull() && !data.Assertions.IsUnknown() {
		assertionTypes := map[string]bool{"HTTPS": true, "HTTP_KEYWORD": true}
		if !assertionTypes[monitorType] {
			resp.Diagnostics.AddAttributeError(
				path.Root("assertion"),
				"Assertions Not Supported",
				fmt.Sprintf("Response body assertions are only supported for HTTPS and HTTP_KEYWORD monitor types, not %q.", monitorType),
			)
		}

		var assertionModels []AssertionModel
		resp.Diagnostics.Append(data.Assertions.ElementsAs(ctx, &assertionModels, false)...)
		if !resp.Diagnostics.HasError() {
			jsonPathComparisons := map[string]bool{
				"equals": true, "not_equals": true, "contains": true, "not_contains": true,
				"greater_than": true, "less_than": true,
				"exists": true, "not_exists": true, "is_empty": true, "is_not_empty": true,
			}
			xpathComparisons := map[string]bool{
				"equals": true, "not_equals": true, "contains": true, "not_contains": true,
				"exists": true, "not_exists": true,
			}
			regexComparisons := map[string]bool{
				"matches": true, "not_matches": true,
			}
			validComparisons := map[string]map[string]bool{
				"json_path": jsonPathComparisons,
				"xpath":     xpathComparisons,
				"regex":     regexComparisons,
			}
			comparisonsWithoutValue := map[string]bool{
				"exists": true, "not_exists": true,
				"is_empty": true, "is_not_empty": true,
				"matches": true, "not_matches": true,
			}

			for i, am := range assertionModels {
				if am.Type.IsUnknown() || am.Comparison.IsUnknown() {
					continue
				}
				assertType := am.Type.ValueString()
				comparison := am.Comparison.ValueString()

				if comps, ok := validComparisons[assertType]; ok {
					if !comps[comparison] {
						resp.Diagnostics.AddAttributeError(
							path.Root("assertion"),
							"Invalid Comparison for Assertion Type",
							fmt.Sprintf("Assertion %d: comparison %q is not valid for assertion type %q.", i, comparison, assertType),
						)
					}
				}

				if !comparisonsWithoutValue[comparison] {
					if am.ExpectedValue.IsNull() || am.ExpectedValue.IsUnknown() {
						resp.Diagnostics.AddAttributeError(
							path.Root("assertion"),
							"Missing Expected Value",
							fmt.Sprintf("Assertion %d: expected_value is required when comparison is %q.", i, comparison),
						)
					}
				}
			}
		}
	}
}

// validateConfirmationRegion checks a confirmation_region against the rest of the
// configuration. Whether the region has a location that can run the monitor is
// left to the API.
func validateConfirmationRegion(data *MonitorModel, monitorType string, resp *resource.ValidateConfigResponse) {
	if data.ConfirmationRegion.IsNull() || data.ConfirmationRegion.IsUnknown() {
		return
	}

	if locationlessMonitorTypes[monitorType] {
		resp.Diagnostics.AddAttributeError(
			path.Root("confirmation_region"),
			"Confirmation Region Not Supported",
			fmt.Sprintf("A %s monitor is not checked from locations, so it has no outage to confirm. Remove 'confirmation_region'.", monitorType),
		)
		return
	}

	if !data.LocationType.IsUnknown() && data.LocationType.ValueString() != "region" {
		resp.Diagnostics.AddAttributeError(
			path.Root("confirmation_region"),
			"Confirmation Region Needs a Region",
			"'confirmation_region' needs location_type \"region\".",
		)
		return
	}

	if !data.Region.IsNull() && !data.Region.IsUnknown() && data.Region.ValueString() == data.ConfirmationRegion.ValueString() {
		resp.Diagnostics.AddAttributeError(
			path.Root("confirmation_region"),
			"Invalid Confirmation Region",
			"'confirmation_region' must differ from 'region'.",
		)
	}
}

func (r *monitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// Create creates a new monitor.
func (r *monitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan MonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	input, diags := modelToInput(ctx, &plan, r.client, true)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating monitor", map[string]interface{}{
		"name": input.Name,
		"type": input.Type,
	})

	monitor, err := r.client.CreateMonitor(input)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Creating Monitor",
			fmt.Sprintf("Could not create monitor: %s", err),
		)
		return
	}

	diags = apiToModel(ctx, monitor, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Read reads the current state of a monitor.
func (r *monitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state MonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := int(state.ID.ValueInt64())

	tflog.Debug(ctx, "Reading monitor", map[string]interface{}{
		"id": id,
	})

	monitor, err := r.client.GetMonitor(id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			tflog.Warn(ctx, "Monitor not found, removing from state", map[string]interface{}{
				"id": id,
			})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error Reading Monitor",
			fmt.Sprintf("Could not read monitor %d: %s", id, err),
		)
		return
	}

	diags := apiToModel(ctx, monitor, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update updates an existing monitor.
func (r *monitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan MonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := int(plan.ID.ValueInt64())

	input, diags := modelToInput(ctx, &plan, r.client, false)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Updating monitor", map[string]interface{}{
		"id": id,
	})

	monitor, err := r.client.UpdateMonitor(id, input)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error Updating Monitor",
			fmt.Sprintf("Could not update monitor %d: %s", id, err),
		)
		return
	}

	diags = apiToModel(ctx, monitor, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete deletes a monitor.
func (r *monitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state MonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := int(state.ID.ValueInt64())

	tflog.Debug(ctx, "Deleting monitor", map[string]interface{}{
		"id": id,
	})

	err := r.client.DeleteMonitor(id)
	if err != nil {
		if apiclient.IsNotFound(err) {
			// Already deleted.
			return
		}
		resp.Diagnostics.AddError(
			"Error Deleting Monitor",
			fmt.Sprintf("Could not delete monitor %d: %s", id, err),
		)
	}
}

// ImportState imports a monitor by its numeric ID.
func (r *monitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("The monitor ID must be a numeric value, got: %q", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

// ---------------------------------------------------------------------------
// Model-to-API conversion
// ---------------------------------------------------------------------------

func modelToInput(ctx context.Context, m *MonitorModel, client *apiclient.Client, creating bool) (apiclient.MonitorInput, diag.Diagnostics) {
	var diags diag.Diagnostics

	input := apiclient.MonitorInput{
		Name:                 m.Name.ValueString(),
		Type:                 m.Type.ValueString(),
		Interval:             int(m.Interval.ValueInt64()),
		Enabled:              m.Enabled.ValueBool(),
		LocationType:         m.LocationType.ValueString(),
		AllowInvalidCert:     m.AllowInvalidCert.ValueBool(),
		CacheBuster:          m.CacheBuster.ValueBool(),
		HTTPAuth:             m.HTTPAuth.ValueBool(),
		KeywordNegation:      m.KeywordNegation.ValueBool(),
		LocationsDownToAlert: int(m.LocationsDownToAlert.ValueInt64()),
		ChecksDownToAlert:    int(m.ChecksDownToAlert.ValueInt64()),
		WarningThresholdMs:   int(m.WarningThresholdMs.ValueInt64()),
	}

	// LocationIDs — from explicit IDs
	if !m.LocationIDs.IsNull() && !m.LocationIDs.IsUnknown() {
		var ids []int64
		diags.Append(m.LocationIDs.ElementsAs(ctx, &ids, false)...)
		intIDs := make([]int, len(ids))
		for i, v := range ids {
			intIDs[i] = int(v)
		}
		input.LocationIDs = intIDs
	}

	// LocationNames — resolve names to IDs via API
	if !m.LocationNames.IsNull() && !m.LocationNames.IsUnknown() {
		var names []string
		diags.Append(m.LocationNames.ElementsAs(ctx, &names, false)...)
		if diags.HasError() {
			return input, diags
		}

		locations, err := client.ListLocations()
		if err != nil {
			diags.AddError(
				"Error Resolving Location Names",
				fmt.Sprintf("Could not list locations: %s", err),
			)
			return input, diags
		}

		keyToID := make(map[string]int, len(locations))
		for _, loc := range locations {
			keyToID[loc.LocationKey] = loc.ID
		}

		resolvedIDs := make([]int, 0, len(names))
		for _, name := range names {
			id, ok := keyToID[name]
			if !ok {
				diags.AddAttributeError(
					path.Root("location_names"),
					"Unknown Location Name",
					fmt.Sprintf("Location key %q not found. Available locations: %s", name, availableLocationKeys(locations)),
				)
				continue
			}
			resolvedIDs = append(resolvedIDs, id)
		}
		if diags.HasError() {
			return input, diags
		}

		input.LocationIDs = resolvedIDs
	}

	// Region
	input.Region = helpers.StringPtr(m.Region)

	// ConfirmationRegion: null turns confirmation off
	input.ConfirmationRegion = helpers.StringPtr(m.ConfirmationRegion)

	// CertExpiryThresholds: largest first, as the API stores them
	if isCertificateMonitorType(input.Type) && !m.CertExpiryThresholds.IsNull() && !m.CertExpiryThresholds.IsUnknown() {
		var days []int64
		diags.Append(m.CertExpiryThresholds.ElementsAs(ctx, &days, false)...)
		thresholds := make([]int, len(days))
		for i, v := range days {
			thresholds[i] = int(v)
		}
		sort.Sort(sort.Reverse(sort.IntSlice(thresholds)))
		input.CertExpiryThresholds = thresholds
	}

	// URL
	input.URL = helpers.StringPtr(m.URL)

	// Host
	input.Host = helpers.StringPtr(m.Host)

	// Port
	input.Port = helpers.IntPtr(m.Port)

	// HTTPMethod
	input.HTTPMethod = helpers.StringPtr(m.HTTPMethod)

	// HTTPPostBody
	input.HTTPPostBody = helpers.StringPtr(m.HTTPPostBody)

	// HTTPContentType
	input.HTTPContentType = helpers.StringPtr(m.HTTPContentType)

	// MaxRedirects
	input.MaxRedirects = helpers.IntPtr(m.MaxRedirects)

	// HTTPUsername
	input.HTTPUsername = helpers.StringPtr(m.HTTPUsername)

	// HTTPPassword
	input.HTTPPassword = helpers.StringPtr(m.HTTPPassword)

	// RWTimeout
	input.RWTimeout = helpers.IntPtr(m.RWTimeout)

	// ConnectionTimeout
	input.ConnectionTimeout = helpers.IntPtr(m.ConnectionTimeout)

	// ExpectedStatusCode
	input.ExpectedStatusCode = helpers.StringPtr(m.ExpectedStatusCode)

	// Keyword
	input.Keyword = helpers.StringPtr(m.Keyword)

	// MonitorGroupID
	input.MonitorGroupID = helpers.IntPtr(m.MonitorGroupID)

	// TagIDs
	if !m.TagIDs.IsNull() && !m.TagIDs.IsUnknown() {
		var ids []int64
		diags.Append(m.TagIDs.ElementsAs(ctx, &ids, false)...)
		intIDs := make([]int, len(ids))
		for i, v := range ids {
			intIDs[i] = int(v)
		}
		input.TagIDs = intIDs
	}

	// DNSHostname
	input.DNSHostname = helpers.StringPtr(m.DNSHostname)

	// DNSMonitoringMode
	input.DNSMonitoringMode = helpers.StringPtr(m.DNSMonitoringMode)

	// DNSServers
	if !m.DNSServers.IsNull() && !m.DNSServers.IsUnknown() {
		var servers []string
		diags.Append(m.DNSServers.ElementsAs(ctx, &servers, false)...)
		input.DNSServers = servers
	}

	// Alerts
	if !m.Alerts.IsNull() && !m.Alerts.IsUnknown() {
		var alertModels []AlertModel
		diags.Append(m.Alerts.ElementsAs(ctx, &alertModels, false)...)

		alerts := make([]apiclient.AlertConfig, 0, len(alertModels))
		for _, am := range alertModels {
			ac := apiclient.AlertConfig{
				Enabled: am.Enabled.ValueBool(),
			}

			// NotificationChannelIDs
			if !am.NotificationChannelIDs.IsNull() && !am.NotificationChannelIDs.IsUnknown() {
				var ids []int64
				diags.Append(am.NotificationChannelIDs.ElementsAs(ctx, &ids, false)...)
				intIDs := make([]int, len(ids))
				for i, v := range ids {
					intIDs[i] = int(v)
				}
				ac.NotificationChannelIDs = intIDs
			}

			// Conditions
			if !am.Conditions.IsNull() && !am.Conditions.IsUnknown() {
				var conditions []string
				diags.Append(am.Conditions.ElementsAs(ctx, &conditions, false)...)
				ac.Conditions = conditions
			}

			// DelayMinutes
			ac.DelayMinutes = helpers.IntPtr(am.DelayMinutes)

			// RecurringIntervalMinutes
			ac.RecurringIntervalMinutes = helpers.IntPtr(am.RecurringIntervalMinutes)

			// MaxRecurrences
			ac.MaxRecurrences = helpers.IntPtr(am.MaxRecurrences)

			// On-Call
			ac.NotifyOnCall = am.NotifyOnCall.ValueBool()
			ac.OnCallPolicyID = helpers.IntPtr(am.OnCallPolicyID)

			alerts = append(alerts, ac)
		}
		input.Alerts = alerts
	}

	// Assertions
	if !m.Assertions.IsNull() && !m.Assertions.IsUnknown() {
		var assertionModels []AssertionModel
		diags.Append(m.Assertions.ElementsAs(ctx, &assertionModels, false)...)

		assertions := make([]apiclient.AssertionConfig, 0, len(assertionModels))
		for _, am := range assertionModels {
			ac := apiclient.AssertionConfig{
				Type:          am.Type.ValueString(),
				Expression:    am.Expression.ValueString(),
				Comparison:    am.Comparison.ValueString(),
				ExpectedValue: helpers.StringPtr(am.ExpectedValue),
			}
			assertions = append(assertions, ac)
		}
		input.Assertions = assertions
	}

	// PageSpeed
	if !m.PageSpeed.IsNull() && !m.PageSpeed.IsUnknown() {
		var ps PageSpeedModel
		diags.Append(m.PageSpeed.As(ctx, &ps, basetypes.ObjectAsOptions{})...)
		if diags.HasError() {
			return input, diags
		}

		pageSpeed := &apiclient.PageSpeedInput{
			Device:              ps.Device.ValueString(),
			Region:              ps.Region.ValueString(),
			MinPerformanceScore: helpers.IntPtr(ps.MinPerformanceScore),
			MaxLcpMs:            helpers.IntPtr(ps.MaxLcpMs),
			MaxTbtMs:            helpers.IntPtr(ps.MaxTbtMs),
			BreachesToAlert:     int(ps.BreachesToAlert.ValueInt64()),
		}
		if !ps.MaxCls.IsNull() && !ps.MaxCls.IsUnknown() {
			v := ps.MaxCls.ValueFloat64()
			pageSpeed.MaxCls = &v
		}
		// The API only accepts a partner when the monitor is created.
		if creating {
			pageSpeed.PairWithMonitorID = helpers.IntPtr(ps.PairWithMonitorID)
		}
		input.PageSpeed = pageSpeed
	}

	// Playwright
	input.Playwright = playwrightInput(ctx, m.Playwright, &diags)

	return input, diags
}

func availableLocationKeys(locations []apiclient.Location) string {
	keys := make([]string, len(locations))
	for i, loc := range locations {
		keys[i] = fmt.Sprintf("%q", loc.LocationKey)
	}
	return fmt.Sprintf("[%s]", strings.Join(keys, ", "))
}

// ---------------------------------------------------------------------------
// API-to-Model conversion
// ---------------------------------------------------------------------------

func apiToModel(ctx context.Context, monitor *apiclient.Monitor, m *MonitorModel) diag.Diagnostics {
	var diags diag.Diagnostics

	m.ID = types.Int64Value(int64(monitor.ID))
	m.Name = types.StringValue(monitor.Name)
	m.Type = types.StringValue(monitor.Type)
	m.Interval = types.Int64Value(int64(monitor.Interval))
	m.Enabled = types.BoolValue(monitor.Enabled)
	m.LocationType = types.StringValue(monitor.LocationType)

	// LocationIDs — update from API when available, otherwise preserve plan/state value.
	// When location_names is used, skip entirely (IDs are resolved at apply time).
	usesNames := !m.LocationNames.IsNull() && !m.LocationNames.IsUnknown()
	if !usesNames {
		if len(monitor.LocationIDs) > 0 {
			// The API returns the IDs in its own order: keep the configured one
			locationIDs := helpers.MatchIDOrder(monitor.LocationIDs, m.LocationIDs)
			ids := make([]attr.Value, len(locationIDs))
			for i, v := range locationIDs {
				ids[i] = types.Int64Value(int64(v))
			}
			listVal, d := types.ListValue(types.Int64Type, ids)
			diags.Append(d...)
			m.LocationIDs = listVal
		} else if m.LocationIDs.IsNull() || m.LocationIDs.IsUnknown() {
			m.LocationIDs = types.ListNull(types.Int64Type)
		}
		// else: API returned empty but plan/state has IDs — keep existing value
	}

	// Region
	if monitor.Region != nil {
		m.Region = types.StringValue(*monitor.Region)
	} else {
		m.Region = types.StringNull()
	}

	// ConfirmationRegion
	m.ConfirmationRegion = helpers.StringValue(monitor.ConfirmationRegion)

	// CertExpiryThresholds: set for certificate monitors only
	if len(monitor.CertExpiryThresholds) > 0 {
		setVal, d := types.SetValueFrom(ctx, types.Int64Type, monitor.CertExpiryThresholds)
		diags.Append(d...)
		m.CertExpiryThresholds = setVal
	} else {
		m.CertExpiryThresholds = types.SetNull(types.Int64Type)
	}

	// A browser check has no target or timeouts of its own: the script names
	// what it opens and the whole run has a fixed time. A save in the app
	// stores an empty url and host, port 0 and its own timeouts, which are no
	// change to the check.
	browserCheck := monitor.Type == "PLAYWRIGHT"

	// URL
	if monitor.URL != nil && !(browserCheck && *monitor.URL == "") {
		m.URL = types.StringValue(*monitor.URL)
	} else {
		m.URL = types.StringNull()
	}

	// Host
	if monitor.Host != nil && !(browserCheck && *monitor.Host == "") {
		m.Host = types.StringValue(*monitor.Host)
	} else {
		m.Host = types.StringNull()
	}

	// Port
	if monitor.Port != nil && !(browserCheck && *monitor.Port == 0) {
		m.Port = types.Int64Value(int64(*monitor.Port))
	} else {
		m.Port = types.Int64Null()
	}

	// HTTP-specific fields: only update from API when the user configured them
	// (the API may return default values for these even on non-HTTP monitors).

	// HTTPMethod
	if !m.HTTPMethod.IsNull() && monitor.HTTPMethod != nil {
		m.HTTPMethod = types.StringValue(*monitor.HTTPMethod)
	} else if m.HTTPMethod.IsNull() {
		// keep null
	} else {
		m.HTTPMethod = types.StringNull()
	}

	// HTTPPostBody
	if !m.HTTPPostBody.IsNull() && monitor.HTTPPostBody != nil {
		m.HTTPPostBody = types.StringValue(*monitor.HTTPPostBody)
	} else if m.HTTPPostBody.IsNull() {
		// keep null
	} else {
		m.HTTPPostBody = types.StringNull()
	}

	// HTTPContentType
	if !m.HTTPContentType.IsNull() && monitor.HTTPContentType != nil {
		m.HTTPContentType = types.StringValue(*monitor.HTTPContentType)
	} else if m.HTTPContentType.IsNull() {
		// keep null
	} else {
		m.HTTPContentType = types.StringNull()
	}

	// MaxRedirects
	if !m.MaxRedirects.IsNull() && monitor.MaxRedirects != nil {
		m.MaxRedirects = types.Int64Value(int64(*monitor.MaxRedirects))
	} else if m.MaxRedirects.IsNull() {
		// keep null
	} else {
		m.MaxRedirects = types.Int64Null()
	}

	// Bool fields: only update from API when the user configured them
	if !m.AllowInvalidCert.IsNull() {
		m.AllowInvalidCert = types.BoolValue(monitor.AllowInvalidCert)
	}
	if !m.CacheBuster.IsNull() {
		m.CacheBuster = types.BoolValue(monitor.CacheBuster)
	}
	if !m.HTTPAuth.IsNull() {
		m.HTTPAuth = types.BoolValue(monitor.HTTPAuth)
	}
	if !m.KeywordNegation.IsNull() {
		m.KeywordNegation = types.BoolValue(monitor.KeywordNegation)
	}

	// HTTPUsername
	if !m.HTTPUsername.IsNull() && monitor.HTTPUsername != nil {
		m.HTTPUsername = types.StringValue(*monitor.HTTPUsername)
	} else if m.HTTPUsername.IsNull() {
		// keep null
	} else {
		m.HTTPUsername = types.StringNull()
	}

	// HTTPPassword - the API typically does not return the password.
	// Preserve the planned/state value to avoid spurious diffs.
	if monitor.HTTPPassword != nil && *monitor.HTTPPassword != "" {
		m.HTTPPassword = types.StringValue(*monitor.HTTPPassword)
	} else if m.HTTPPassword.IsNull() || m.HTTPPassword.IsUnknown() {
		m.HTTPPassword = types.StringNull()
	}
	// else: keep existing value in state

	// RWTimeout: what is planned or stored stays for a browser check
	if browserCheck && !m.RWTimeout.IsNull() && !m.RWTimeout.IsUnknown() {
		// keep
	} else if monitor.RWTimeout != nil {
		m.RWTimeout = types.Int64Value(int64(*monitor.RWTimeout))
	} else {
		m.RWTimeout = types.Int64Null()
	}

	// ConnectionTimeout: the same
	if browserCheck && !m.ConnectionTimeout.IsNull() && !m.ConnectionTimeout.IsUnknown() {
		// keep
	} else if monitor.ConnectionTimeout != nil {
		m.ConnectionTimeout = types.Int64Value(int64(*monitor.ConnectionTimeout))
	} else {
		m.ConnectionTimeout = types.Int64Null()
	}

	// ExpectedStatusCode
	if !m.ExpectedStatusCode.IsNull() && monitor.ExpectedStatusCode != nil {
		m.ExpectedStatusCode = types.StringValue(*monitor.ExpectedStatusCode)
	} else if m.ExpectedStatusCode.IsNull() {
		// keep null
	} else {
		m.ExpectedStatusCode = types.StringNull()
	}

	// Keyword
	if !m.Keyword.IsNull() && monitor.Keyword != nil {
		m.Keyword = types.StringValue(*monitor.Keyword)
	} else if m.Keyword.IsNull() {
		// keep null
	} else {
		m.Keyword = types.StringNull()
	}

	// MonitorGroupID — preserve plan/state value if API returns nil
	if monitor.MonitorGroupID != nil {
		m.MonitorGroupID = types.Int64Value(int64(*monitor.MonitorGroupID))
	} else if m.MonitorGroupID.IsNull() || m.MonitorGroupID.IsUnknown() {
		m.MonitorGroupID = types.Int64Null()
	}

	// TagIDs — preserve plan/state value if API returns empty
	if len(monitor.TagIDs) > 0 {
		// The API returns the IDs in its own order: keep the configured one
		tagIDs := helpers.MatchIDOrder(monitor.TagIDs, m.TagIDs)
		ids := make([]attr.Value, len(tagIDs))
		for i, v := range tagIDs {
			ids[i] = types.Int64Value(int64(v))
		}
		listVal, d := types.ListValue(types.Int64Type, ids)
		diags.Append(d...)
		m.TagIDs = listVal
	} else if m.TagIDs.IsNull() || m.TagIDs.IsUnknown() {
		m.TagIDs = types.ListNull(types.Int64Type)
	}

	// Alert thresholds
	m.LocationsDownToAlert = types.Int64Value(int64(monitor.LocationsDownToAlert))
	// A PAGESPEED monitor counts breaching audits instead: the API mirrors
	// page_speed.breaches_to_alert into checksDownToAlert, so the configured
	// value is kept to avoid a diff the user cannot resolve.
	if monitor.Type != "PAGESPEED" || m.ChecksDownToAlert.IsNull() || m.ChecksDownToAlert.IsUnknown() {
		m.ChecksDownToAlert = types.Int64Value(int64(monitor.ChecksDownToAlert))
	}
	m.WarningThresholdMs = types.Int64Value(int64(monitor.WarningThresholdMs))

	// DNSHostname
	if monitor.DNSHostname != nil {
		m.DNSHostname = types.StringValue(*monitor.DNSHostname)
	} else {
		m.DNSHostname = types.StringNull()
	}

	// DNSMonitoringMode — the API may normalize synonyms (e.g. "discovered" → "discovery").
	// Preserve the existing state value when the meanings are equivalent.
	if monitor.DNSMonitoringMode != nil {
		apiVal := *monitor.DNSMonitoringMode
		if !m.DNSMonitoringMode.IsNull() && dnsMonitoringModeEquiv(m.DNSMonitoringMode.ValueString(), apiVal) {
			// keep existing state value
		} else {
			m.DNSMonitoringMode = types.StringValue(apiVal)
		}
	} else {
		m.DNSMonitoringMode = types.StringNull()
	}

	// DNSServers
	if len(monitor.DNSServers) > 0 {
		servers := make([]attr.Value, len(monitor.DNSServers))
		for i, v := range monitor.DNSServers {
			servers[i] = types.StringValue(v)
		}
		listVal, d := types.ListValue(types.StringType, servers)
		diags.Append(d...)
		m.DNSServers = listVal
	} else {
		m.DNSServers = types.ListNull(types.StringType)
	}

	// Alerts
	if len(monitor.Alerts) > 0 {
		alertAttrTypes := map[string]attr.Type{
			"notification_channel_ids":   types.ListType{ElemType: types.Int64Type},
			"conditions":                 types.ListType{ElemType: types.StringType},
			"delay_minutes":              types.Int64Type,
			"enabled":                    types.BoolType,
			"recurring_interval_minutes": types.Int64Type,
			"max_recurrences":            types.Int64Type,
			"notify_on_call":             types.BoolType,
			"on_call_policy_id":          types.Int64Type,
		}

		alertValues := make([]attr.Value, 0, len(monitor.Alerts))
		for alertIdx, ac := range monitor.Alerts {
			alertAttrs := map[string]attr.Value{}

			// NotificationChannelIDs — preserve the existing order from
			// plan/state so the API returning IDs in a different order
			// doesn't cause spurious diffs.
			if len(ac.NotificationChannelIDs) > 0 {
				apiIDs := ac.NotificationChannelIDs
				if !m.Alerts.IsNull() && !m.Alerts.IsUnknown() {
					var existingAlerts []AlertModel
					if d := m.Alerts.ElementsAs(ctx, &existingAlerts, false); !d.HasError() && alertIdx < len(existingAlerts) {
						apiIDs = matchIDOrder(apiIDs, existingAlerts[alertIdx])
					}
				}
				ids := make([]attr.Value, len(apiIDs))
				for i, v := range apiIDs {
					ids[i] = types.Int64Value(int64(v))
				}
				listVal, d := types.ListValue(types.Int64Type, ids)
				diags.Append(d...)
				alertAttrs["notification_channel_ids"] = listVal
			} else {
				alertAttrs["notification_channel_ids"] = types.ListNull(types.Int64Type)
			}

			// Conditions
			if len(ac.Conditions) > 0 {
				conds := make([]attr.Value, len(ac.Conditions))
				for i, v := range ac.Conditions {
					conds[i] = types.StringValue(v)
				}
				listVal, d := types.ListValue(types.StringType, conds)
				diags.Append(d...)
				alertAttrs["conditions"] = listVal
			} else {
				alertAttrs["conditions"] = types.ListNull(types.StringType)
			}

			// DelayMinutes
			if ac.DelayMinutes != nil {
				alertAttrs["delay_minutes"] = types.Int64Value(int64(*ac.DelayMinutes))
			} else {
				alertAttrs["delay_minutes"] = types.Int64Null()
			}

			// Enabled
			alertAttrs["enabled"] = types.BoolValue(ac.Enabled)

			// RecurringIntervalMinutes
			if ac.RecurringIntervalMinutes != nil {
				alertAttrs["recurring_interval_minutes"] = types.Int64Value(int64(*ac.RecurringIntervalMinutes))
			} else {
				alertAttrs["recurring_interval_minutes"] = types.Int64Null()
			}

			// MaxRecurrences
			if ac.MaxRecurrences != nil {
				alertAttrs["max_recurrences"] = types.Int64Value(int64(*ac.MaxRecurrences))
			} else {
				alertAttrs["max_recurrences"] = types.Int64Null()
			}

			// On-Call
			alertAttrs["notify_on_call"] = types.BoolValue(ac.NotifyOnCall)
			if ac.OnCallPolicyID != nil {
				alertAttrs["on_call_policy_id"] = types.Int64Value(int64(*ac.OnCallPolicyID))
			} else {
				alertAttrs["on_call_policy_id"] = types.Int64Null()
			}

			objVal, d := types.ObjectValue(alertAttrTypes, alertAttrs)
			diags.Append(d...)
			alertValues = append(alertValues, objVal)
		}

		alertObjType := types.ObjectType{
			AttrTypes: alertAttrTypes,
		}
		listVal, d := types.ListValue(alertObjType, alertValues)
		diags.Append(d...)
		m.Alerts = listVal
	} else {
		alertAttrTypes := map[string]attr.Type{
			"notification_channel_ids":   types.ListType{ElemType: types.Int64Type},
			"conditions":                 types.ListType{ElemType: types.StringType},
			"delay_minutes":              types.Int64Type,
			"enabled":                    types.BoolType,
			"recurring_interval_minutes": types.Int64Type,
			"max_recurrences":            types.Int64Type,
			"notify_on_call":             types.BoolType,
			"on_call_policy_id":          types.Int64Type,
		}
		alertObjType := types.ObjectType{
			AttrTypes: alertAttrTypes,
		}
		m.Alerts = types.ListNull(alertObjType)
	}

	// Assertions
	assertionAttrTypes := map[string]attr.Type{
		"type":           types.StringType,
		"expression":     types.StringType,
		"comparison":     types.StringType,
		"expected_value": types.StringType,
	}
	assertionObjType := types.ObjectType{AttrTypes: assertionAttrTypes}

	if len(monitor.Assertions) > 0 {
		assertionValues := make([]attr.Value, 0, len(monitor.Assertions))
		for _, ac := range monitor.Assertions {
			assertionAttrs := map[string]attr.Value{
				"type":       types.StringValue(ac.Type),
				"expression": types.StringValue(ac.Expression),
				"comparison": types.StringValue(ac.Comparison),
			}
			if ac.ExpectedValue != nil {
				assertionAttrs["expected_value"] = types.StringValue(*ac.ExpectedValue)
			} else {
				assertionAttrs["expected_value"] = types.StringNull()
			}
			objVal, d := types.ObjectValue(assertionAttrTypes, assertionAttrs)
			diags.Append(d...)
			assertionValues = append(assertionValues, objVal)
		}
		listVal, d := types.ListValue(assertionObjType, assertionValues)
		diags.Append(d...)
		m.Assertions = listVal
	} else {
		m.Assertions = types.ListNull(assertionObjType)
	}

	// PageSpeed
	if monitor.PageSpeed != nil {
		// The partner a monitor was created with is not reported back.
		pairWith := types.Int64Null()
		if !m.PageSpeed.IsNull() && !m.PageSpeed.IsUnknown() {
			var existing PageSpeedModel
			if d := m.PageSpeed.As(ctx, &existing, basetypes.ObjectAsOptions{}); !d.HasError() && !existing.PairWithMonitorID.IsUnknown() {
				pairWith = existing.PairWithMonitorID
			}
		}

		ps := monitor.PageSpeed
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
			"pair_with_monitor_id":  pairWith,
		})
		diags.Append(d...)
		m.PageSpeed = obj
	} else {
		m.PageSpeed = types.ObjectNull(pageSpeedAttrTypes)
	}

	// Playwright
	m.Playwright = playwrightValue(ctx, monitor.Playwright, m.Playwright, &diags)

	return diags
}

// matchIDOrder reorders apiIDs to match the order of IDs in the existing alert
// model. If the sets differ (IDs added/removed), it returns apiIDs as-is.
func matchIDOrder(apiIDs []int, existing AlertModel) []int {
	if existing.NotificationChannelIDs.IsNull() || existing.NotificationChannelIDs.IsUnknown() {
		return apiIDs
	}

	var existingIDs []int64
	if d := existing.NotificationChannelIDs.ElementsAs(context.Background(), &existingIDs, false); d.HasError() {
		return apiIDs
	}

	if len(existingIDs) != len(apiIDs) {
		return apiIDs
	}

	// Build a set of API IDs for quick lookup.
	apiSet := make(map[int]bool, len(apiIDs))
	for _, id := range apiIDs {
		apiSet[id] = true
	}

	// Verify the sets are identical.
	for _, id := range existingIDs {
		if !apiSet[int(id)] {
			return apiIDs
		}
	}

	// Same set — use existing order.
	result := make([]int, len(existingIDs))
	for i, id := range existingIDs {
		result[i] = int(id)
	}
	return result
}

// dnsMonitoringModeEquiv returns true when two dns_monitoring_mode values are
// synonyms that the API treats identically (e.g. "discovered" and "discovery").
func dnsMonitoringModeEquiv(a, b string) bool {
	return normalizeDNSMode(a) == normalizeDNSMode(b)
}

func normalizeDNSMode(v string) string {
	if v == "discovered" || v == "discovery" {
		return "discovery"
	}
	return v
}
