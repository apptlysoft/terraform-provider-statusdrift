package monitor

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type MonitorModel struct {
	ID                   types.Int64  `tfsdk:"id"`
	Name                 types.String `tfsdk:"name"`
	Type                 types.String `tfsdk:"type"`
	Interval             types.Int64  `tfsdk:"interval"`
	Enabled              types.Bool   `tfsdk:"enabled"`
	LocationType         types.String `tfsdk:"location_type"`
	LocationIDs          types.List   `tfsdk:"location_ids"`
	LocationNames        types.List   `tfsdk:"location_names"`
	Region               types.String `tfsdk:"region"`
	ConfirmationRegion   types.String `tfsdk:"confirmation_region"`
	URL                  types.String `tfsdk:"url"`
	Host                 types.String `tfsdk:"host"`
	Port                 types.Int64  `tfsdk:"port"`
	HTTPMethod           types.String `tfsdk:"http_method"`
	HTTPPostBody         types.String `tfsdk:"http_post_body"`
	HTTPContentType      types.String `tfsdk:"http_content_type"`
	MaxRedirects         types.Int64  `tfsdk:"max_redirects"`
	AllowInvalidCert     types.Bool   `tfsdk:"allow_invalid_certificate"`
	CertExpiryThresholds types.Set    `tfsdk:"cert_expiry_thresholds"`
	CacheBuster          types.Bool   `tfsdk:"cache_buster"`
	HTTPAuth             types.Bool   `tfsdk:"http_auth"`
	HTTPUsername         types.String `tfsdk:"http_username"`
	HTTPPassword         types.String `tfsdk:"http_password"`
	RWTimeout            types.Int64  `tfsdk:"rw_timeout"`
	ConnectionTimeout    types.Int64  `tfsdk:"connection_timeout"`
	ExpectedStatusCode   types.String `tfsdk:"expected_status_code"`
	Keyword              types.String `tfsdk:"keyword"`
	KeywordNegation      types.Bool   `tfsdk:"keyword_negation"`
	MonitorGroupID       types.Int64  `tfsdk:"monitor_group_id"`
	TagIDs               types.List   `tfsdk:"tag_ids"`
	LocationsDownToAlert types.Int64  `tfsdk:"locations_down_to_alert"`
	ChecksDownToAlert    types.Int64  `tfsdk:"checks_down_to_alert"`
	WarningThresholdMs   types.Int64  `tfsdk:"warning_threshold_ms"`
	DNSHostname          types.String `tfsdk:"dns_hostname"`
	DNSServers           types.List   `tfsdk:"dns_servers"`
	DNSMonitoringMode    types.String `tfsdk:"dns_monitoring_mode"`
	Alerts               types.List   `tfsdk:"alert"`
	Assertions           types.List   `tfsdk:"assertion"`
	PageSpeed            types.Object `tfsdk:"page_speed"`
	Playwright           types.Object `tfsdk:"playwright"`
}

// PlaywrightModel holds the settings of a PLAYWRIGHT monitor (a browser check).
type PlaywrightModel struct {
	Script        types.String `tfsdk:"script"`
	Region        types.String `tfsdk:"region"`
	Runtime       types.String `tfsdk:"runtime"`
	EnvVars       types.Map    `tfsdk:"env_vars"`
	SecretEnvVars types.Map    `tfsdk:"secret_env_vars"`
}

var playwrightAttrTypes = map[string]attr.Type{
	"script":          types.StringType,
	"region":          types.StringType,
	"runtime":         types.StringType,
	"env_vars":        types.MapType{ElemType: types.StringType},
	"secret_env_vars": types.MapType{ElemType: types.StringType},
}

// PageSpeedModel holds the settings of a PAGESPEED monitor.
type PageSpeedModel struct {
	Device              types.String  `tfsdk:"device"`
	Region              types.String  `tfsdk:"region"`
	MinPerformanceScore types.Int64   `tfsdk:"min_performance_score"`
	MaxLcpMs            types.Int64   `tfsdk:"max_lcp_ms"`
	MaxCls              types.Float64 `tfsdk:"max_cls"`
	MaxTbtMs            types.Int64   `tfsdk:"max_tbt_ms"`
	BreachesToAlert     types.Int64   `tfsdk:"breaches_to_alert"`
	PairWithMonitorID   types.Int64   `tfsdk:"pair_with_monitor_id"`
}

var pageSpeedAttrTypes = map[string]attr.Type{
	"device":                types.StringType,
	"region":                types.StringType,
	"min_performance_score": types.Int64Type,
	"max_lcp_ms":            types.Int64Type,
	"max_cls":               types.Float64Type,
	"max_tbt_ms":            types.Int64Type,
	"breaches_to_alert":     types.Int64Type,
	"pair_with_monitor_id":  types.Int64Type,
}

type AssertionModel struct {
	Type          types.String `tfsdk:"type"`
	Expression    types.String `tfsdk:"expression"`
	Comparison    types.String `tfsdk:"comparison"`
	ExpectedValue types.String `tfsdk:"expected_value"`
}

type AlertModel struct {
	NotificationChannelIDs   types.List  `tfsdk:"notification_channel_ids"`
	Conditions               types.List  `tfsdk:"conditions"`
	DelayMinutes             types.Int64 `tfsdk:"delay_minutes"`
	Enabled                  types.Bool  `tfsdk:"enabled"`
	RecurringIntervalMinutes types.Int64 `tfsdk:"recurring_interval_minutes"`
	MaxRecurrences           types.Int64 `tfsdk:"max_recurrences"`
	NotifyOnCall             types.Bool  `tfsdk:"notify_on_call"`
	OnCallPolicyID           types.Int64 `tfsdk:"on_call_policy_id"`
}
