package apiclient

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// FlexInt handles JSON values that may be either a number or a string-encoded number.
type FlexInt int

func (fi *FlexInt) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return fmt.Errorf("cannot convert %q to int: %w", s, err)
		}
		*fi = FlexInt(n)
		return nil
	}
	var n int
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*fi = FlexInt(n)
	return nil
}

type Monitor struct {
	ID                   FlexInt                `json:"id"`
	Name                 string                 `json:"name"`
	Type                 string                 `json:"type"`
	Interval             int                    `json:"interval"`
	Enabled              bool                   `json:"enabled"`
	LocationType         string                 `json:"locationType"`
	LocationIDs          []int                  `json:"locationIds"`
	Region               *string                `json:"region"`
	ConfirmationRegion   *string                `json:"confirmationRegion"`
	URL                  *string                `json:"url"`
	Host                 *string                `json:"host"`
	Port                 *int                   `json:"port"`
	HTTPMethod           *string                `json:"httpMethod"`
	HTTPPostBody         *string                `json:"httpPostBody"`
	HTTPContentType      *string                `json:"httpContentType"`
	MaxRedirects         *int                   `json:"maxRedirects"`
	AllowInvalidCert     bool                   `json:"allowInvalidCertificate"`
	CertExpiryThresholds []int                  `json:"certExpiryThresholds"`
	LastCheckError       *string                `json:"lastCheckError"`
	CacheBuster          bool                   `json:"cacheBuster"`
	HTTPAuth             bool                   `json:"httpAuth"`
	HTTPUsername         *string                `json:"httpUsername"`
	HTTPPassword         *string                `json:"httpPassword"`
	RWTimeout            *int                   `json:"rwTimeout"`
	ConnectionTimeout    *int                   `json:"connectionTimeout"`
	ExpectedStatusCode   *string                `json:"expectedStatusCode"`
	Keyword              *string                `json:"keyword"`
	KeywordNegation      bool                   `json:"keywordNegation"`
	MonitorGroupID       *int                   `json:"monitorGroupId"`
	TagIDs               []int                  `json:"tagIds"`
	Alerts               []AlertConfig          `json:"alerts"`
	Assertions           []AssertionConfig      `json:"assertions"`
	LocationsDownToAlert int                    `json:"locationsDownToAlert"`
	ChecksDownToAlert    int                    `json:"checksDownToAlert"`
	WarningThresholdMs   int                    `json:"warningThresholdMs"`
	DNSHostname          *string                `json:"dnsHostname"`
	DNSServers           []string               `json:"dnsServers"`
	DNSRecords           []DNSRecordConfig      `json:"dnsRecords"`
	DNSMonitoringMode    *string                `json:"dnsMonitoringMode"`
	PageSpeed            *PageSpeed             `json:"pageSpeed"`
	Playwright           *Playwright            `json:"playwright"`
	Status               *string                `json:"status"`
	CreatedAt            *string                `json:"createdAt"`
	Extra                map[string]interface{} `json:"-"`
}

type AlertConfig struct {
	ID                       *int     `json:"id,omitempty"`
	NotificationChannelIDs   []int    `json:"notificationChannelIds"`
	Conditions               []string `json:"conditions"`
	DelayMinutes             *int     `json:"delayMinutes,omitempty"`
	Enabled                  bool     `json:"enabled"`
	RecurringIntervalMinutes *int     `json:"recurringIntervalMinutes,omitempty"`
	MaxRecurrences           *int     `json:"maxRecurrences,omitempty"`
	NotifyOnCall             bool     `json:"notifyOnCall"`
	OnCallPolicyID           *int     `json:"onCallPolicyId,omitempty"`
}

type DNSRecordConfig struct {
	RecordType     string   `json:"recordType"`
	Hostname       string   `json:"hostname"`
	ExpectedValues []string `json:"expectedValues"`
	MatchMode      string   `json:"matchMode"`
	Enabled        bool     `json:"enabled"`
}

type AssertionConfig struct {
	Type          string  `json:"type"`
	Expression    string  `json:"expression"`
	Comparison    string  `json:"comparison"`
	ExpectedValue *string `json:"expected_value,omitempty"`
}

type MonitorInput struct {
	Name                 string            `json:"name"`
	Type                 string            `json:"type"`
	Interval             int               `json:"interval"`
	Enabled              bool              `json:"enabled"`
	LocationType         string            `json:"locationType"`
	LocationIDs          []int             `json:"locationIds,omitempty"`
	Region               *string           `json:"region,omitempty"`
	ConfirmationRegion   *string           `json:"confirmationRegion"` // always sent: left out, an update keeps the current one
	URL                  *string           `json:"url,omitempty"`
	Host                 *string           `json:"host,omitempty"`
	Port                 *int              `json:"port,omitempty"`
	HTTPMethod           *string           `json:"httpMethod,omitempty"`
	HTTPPostBody         *string           `json:"httpPostBody,omitempty"`
	HTTPContentType      *string           `json:"httpContentType,omitempty"`
	MaxRedirects         *int              `json:"maxRedirects,omitempty"`
	AllowInvalidCert     bool              `json:"allowInvalidCertificate"`
	CertExpiryThresholds []int             `json:"certExpiryThresholds,omitempty"` // HTTPS_CERT and TCP_CERT only
	CacheBuster          bool              `json:"cacheBuster"`
	HTTPAuth             bool              `json:"httpAuth"`
	HTTPUsername         *string           `json:"httpUsername,omitempty"`
	HTTPPassword         *string           `json:"httpPassword,omitempty"`
	RWTimeout            *int              `json:"rwTimeout,omitempty"`
	ConnectionTimeout    *int              `json:"connectionTimeout,omitempty"`
	ExpectedStatusCode   *string           `json:"expectedStatusCode,omitempty"`
	Keyword              *string           `json:"keyword,omitempty"`
	KeywordNegation      bool              `json:"keywordNegation"`
	MonitorGroupID       *int              `json:"monitorGroupId,omitempty"`
	TagIDs               []int             `json:"tagIds,omitempty"`
	Alerts               []AlertConfig     `json:"alerts,omitempty"`
	Assertions           []AssertionConfig `json:"assertions,omitempty"`
	LocationsDownToAlert int               `json:"locationsDownToAlert"`
	ChecksDownToAlert    int               `json:"checksDownToAlert"`
	WarningThresholdMs   int               `json:"warningThresholdMs"`
	DNSHostname          *string           `json:"dnsHostname,omitempty"`
	DNSServers           []string          `json:"dnsServers,omitempty"`
	DNSRecords           []DNSRecordConfig `json:"dnsRecords,omitempty"`
	DNSMonitoringMode    *string           `json:"dnsMonitoringMode,omitempty"`
	PageSpeed            *PageSpeedInput   `json:"pageSpeed,omitempty"`
	Playwright           *PlaywrightInput  `json:"playwright,omitempty"`
}

// PageSpeed holds the page speed settings of a PAGESPEED monitor.
type PageSpeed struct {
	Device              string   `json:"device"`
	Region              string   `json:"region"`
	PairID              *string  `json:"pairId"`
	MinPerformanceScore *int     `json:"minPerformanceScore"`
	MaxLcpMs            *int     `json:"maxLcpMs"`
	MaxCls              *float64 `json:"maxCls"`
	MaxTbtMs            *int     `json:"maxTbtMs"`
	BreachesToAlert     int      `json:"breachesToAlert"`
}

// PageSpeedInput is the pageSpeed object of a PAGESPEED monitor request.
// Thresholds left nil are cleared.
type PageSpeedInput struct {
	Device              string   `json:"device"`
	Region              string   `json:"region"`
	MinPerformanceScore *int     `json:"minPerformanceScore"`
	MaxLcpMs            *int     `json:"maxLcpMs"`
	MaxCls              *float64 `json:"maxCls"`
	MaxTbtMs            *int     `json:"maxTbtMs"`
	BreachesToAlert     int      `json:"breachesToAlert"`
	// PairWithMonitorID is only accepted when creating a monitor.
	PairWithMonitorID *int `json:"pairWithMonitorId,omitempty"`
}

// PageSpeedRegion is a region page speed audits can run in.
type PageSpeedRegion struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// ListPageSpeedRegions fetches the regions a PAGESPEED monitor can be audited from.
func (c *Client) ListPageSpeedRegions() ([]PageSpeedRegion, error) {
	body, err := c.get("/api/v1/pagespeed/regions")
	if err != nil {
		return nil, err
	}
	var result struct {
		Regions []PageSpeedRegion `json:"regions"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling page speed regions: %w", err)
	}
	return result.Regions, nil
}

// Playwright holds the browser check settings of a PLAYWRIGHT monitor.
type Playwright struct {
	Region      string `json:"region"`
	RetryRegion string `json:"retryRegion"`
	// Runtime is the runtime the next run uses.
	Runtime string `json:"runtime"`
	// RuntimeEndOfLife is the last day (YYYY-MM-DD) a deprecated runtime runs.
	RuntimeEndOfLife *string `json:"runtimeEndOfLife"`
	// Script is only returned to those who may edit the monitor.
	Script  *string            `json:"script"`
	EnvVars []PlaywrightEnvVar `json:"envVars"`
}

// PlaywrightEnvVar is an environment variable of a browser check script.
type PlaywrightEnvVar struct {
	Name string `json:"name"`
	// Value is never returned for a secret, and for a plain variable only to
	// those who may edit the monitor.
	Value  *string `json:"value"`
	Secret bool    `json:"secret"`
}

// PlaywrightInput is the playwright object of a PLAYWRIGHT monitor request.
type PlaywrightInput struct {
	Script string `json:"script"`
	Region string `json:"region"`
	// Runtime is left out to give a new check the default runtime and to
	// leave an existing check on the one it has.
	Runtime string `json:"runtime,omitempty"`
	// EnvVars replaces the stored list, so it is always sent.
	EnvVars []PlaywrightEnvVarInput `json:"envVars"`
}

// PlaywrightEnvVarInput is an environment variable in a PLAYWRIGHT monitor request.
type PlaywrightEnvVarInput struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

// PlaywrightRegion is a region browser checks can run in.
type PlaywrightRegion struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// RetryRegion is where a failed run is tried again before it counts.
	RetryRegion string `json:"retryRegion"`
}

// PlaywrightRuntime is a pinned set of Playwright and Node versions a browser
// check can run on.
type PlaywrightRuntime struct {
	ID         string `json:"id"`
	Playwright string `json:"playwright"`
	Node       string `json:"node"`
	// Status is "current" or "deprecated".
	Status string `json:"status"`
	// DeprecatedAt and EndOfLife are days (YYYY-MM-DD). A deprecated runtime
	// runs, and can be chosen, through its end of life.
	DeprecatedAt *string `json:"deprecatedAt"`
	EndOfLife    *string `json:"endOfLife"`
	Default      bool    `json:"default"`
}

// PlaywrightRegions is what the API tells about running browser checks.
type PlaywrightRegions struct {
	Regions []PlaywrightRegion `json:"regions"`
	// Runtime is the default runtime: the one a new check gets.
	Runtime string `json:"runtime"`
	// Runtimes are the runtimes a check can run on, newest first.
	Runtimes []PlaywrightRuntime `json:"runtimes"`
	// Intervals are the run intervals in minutes; the plan sets the minimum.
	Intervals []int `json:"intervals"`
}

// ListPlaywrightRegions fetches the regions a PLAYWRIGHT monitor can run in.
func (c *Client) ListPlaywrightRegions() (*PlaywrightRegions, error) {
	body, err := c.get("/api/v1/playwright/regions")
	if err != nil {
		return nil, err
	}
	var result PlaywrightRegions
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling browser check regions: %w", err)
	}
	return &result, nil
}

func (c *Client) CreateMonitor(input MonitorInput) (*Monitor, error) {
	body, err := c.post("/api/v1/monitor", input)
	if err != nil {
		return nil, err
	}
	var result Monitor
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling monitor: %w", err)
	}
	return &result, nil
}

func (c *Client) GetMonitor(id int) (*Monitor, error) {
	body, err := c.get(fmt.Sprintf("/api/v1/monitor/%d", id))
	if err != nil {
		return nil, err
	}
	var result Monitor
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling monitor: %w", err)
	}
	return &result, nil
}

func (c *Client) UpdateMonitor(id int, input MonitorInput) (*Monitor, error) {
	body, err := c.put(fmt.Sprintf("/api/v1/monitor/%d", id), input)
	if err != nil {
		return nil, err
	}
	var result Monitor
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("unmarshaling monitor: %w", err)
	}
	return &result, nil
}

func (c *Client) DeleteMonitor(id int) error {
	return c.delete(fmt.Sprintf("/api/v1/monitor/%d", id))
}

func (c *Client) ListMonitors() ([]Monitor, error) {
	return AutoPaginate[Monitor](c, "/api/v1/monitor")
}

func (c *Client) ListMonitorsWithSearch(search string) ([]Monitor, error) {
	return AutoPaginate[Monitor](c, "/api/v1/monitor?value="+url.QueryEscape(search))
}
