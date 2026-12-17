package apiclient

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// recordedRequest is what the fake API saw.
type recordedRequest struct {
	Method string
	Path   string
	Body   map[string]any
}

// fakeAPI answers every request with the given JSON body and records the
// requests it received.
func fakeAPI(t *testing.T, status int, response string) (*Client, *[]recordedRequest) {
	t.Helper()
	var requests []recordedRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		rec := recordedRequest{Method: r.Method, Path: r.URL.RequestURI()}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &rec.Body); err != nil {
				t.Errorf("request body is not a JSON object: %s", raw)
			}
		}
		requests = append(requests, rec)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	return NewClient(server.URL, "sdk_test", "test"), &requests
}

func TestStatusPageInputOmitsUnsetSettings(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"id":1,"language":"de","template":"grid","subscriptionsEnabled":true,"subscriberChannels":null,"automaticIncidentDelayMinutes":5}`)

	page, err := client.UpdateStatusPage(1, StatusPageInput{Name: "Status", Type: "custom"})
	if err != nil {
		t.Fatal(err)
	}

	body := (*requests)[0].Body
	for _, field := range []string{"language", "template", "subscriptionsEnabled", "subscriberChannels", "notifyAutomaticIncidents", "automaticIncidentDelayMinutes"} {
		if _, sent := body[field]; sent {
			t.Errorf("%s was sent although it was not set; the server would not keep its current value", field)
		}
	}

	if page.Language != "de" || page.Template != "grid" || !page.SubscriptionsEnabled || page.SubscriberChannels != nil || page.AutomaticIncidentDelayMinutes != 5 {
		t.Errorf("unexpected status page: %+v", page)
	}
}

func TestStatusPageInputSendsEmptyChannelList(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"id":1}`)

	channels := []string{}
	language := "pt-BR"
	if _, err := client.UpdateStatusPage(1, StatusPageInput{SubscriberChannels: &channels, Language: &language}); err != nil {
		t.Fatal(err)
	}

	body := (*requests)[0].Body
	if list, ok := body["subscriberChannels"].([]any); !ok || len(list) != 0 {
		t.Errorf("expected an empty subscriberChannels list, got %#v", body["subscriberChannels"])
	}
	if body["language"] != "pt-BR" {
		t.Errorf("expected language pt-BR, got %#v", body["language"])
	}
}

func TestStatusPageIncident(t *testing.T) {
	client, requests := fakeAPI(t, 201, `{"id":7,"monitorId":null,"statusPageId":3,"name":"Card payments are failing","components":[{"itemId":12,"sectionId":4,"name":"Payments","status":"major_outage"}],"priority":"high","resolvedAt":null,"createdAt":"2026-11-26T10:00:00+00:00"}`)

	pageID := 3
	title := "Card payments are failing"
	notify := false
	incident, err := client.CreateIncident(IncidentInput{
		StatusPageID:      &pageID,
		Title:             &title,
		Components:        []IncidentComponent{{ItemID: 12, Status: "major_outage"}},
		NotifySubscribers: &notify,
	})
	if err != nil {
		t.Fatal(err)
	}

	body := (*requests)[0].Body
	if _, sent := body["monitorId"]; sent {
		t.Error("monitorId must not be sent for a status page incident")
	}
	if body["statusPageId"] != float64(3) || body["title"] != title || body["notifySubscribers"] != false {
		t.Errorf("unexpected request body: %#v", body)
	}

	if incident.MonitorID != nil {
		t.Errorf("expected a nil monitor ID, got %d", *incident.MonitorID)
	}
	if incident.StatusPageID == nil || *incident.StatusPageID != 3 {
		t.Errorf("unexpected status page ID: %v", incident.StatusPageID)
	}
	if len(incident.Components) != 1 || incident.Components[0].ItemID != 12 || incident.Components[0].Status != "major_outage" {
		t.Errorf("unexpected components: %+v", incident.Components)
	}
}

func TestMonitorIncidentRequestHasNoStatusPageFields(t *testing.T) {
	client, requests := fakeAPI(t, 201, `{"id":8,"monitorId":5,"name":"API - Manual incident","createdAt":"2026-11-26T10:00:00+00:00"}`)

	monitorID := 5
	incident, err := client.CreateIncident(IncidentInput{MonitorID: &monitorID})
	if err != nil {
		t.Fatal(err)
	}

	body := (*requests)[0].Body
	for _, field := range []string{"statusPageId", "title", "components", "notifySubscribers"} {
		if _, sent := body[field]; sent {
			t.Errorf("%s must not be sent for a monitor incident", field)
		}
	}
	if incident.MonitorID == nil || *incident.MonitorID != 5 {
		t.Errorf("unexpected monitor ID: %v", incident.MonitorID)
	}
}

func TestResolveIncidentNotifyOption(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"id":7}`)

	if _, err := client.ResolveIncident(7, nil); err != nil {
		t.Fatal(err)
	}
	notify := false
	if _, err := client.ResolveIncident(7, &notify); err != nil {
		t.Fatal(err)
	}

	if (*requests)[0].Body != nil {
		t.Errorf("expected no body without the option, got %#v", (*requests)[0].Body)
	}
	if (*requests)[1].Body["notifySubscribers"] != false {
		t.Errorf("expected notifySubscribers false, got %#v", (*requests)[1].Body)
	}
}

func TestSetIncidentComponents(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"id":7,"statusPageId":3}`)

	if _, err := client.SetIncidentComponents(7, []IncidentComponent{{ItemID: 12, Status: "degraded"}}); err != nil {
		t.Fatal(err)
	}

	req := (*requests)[0]
	if req.Method != http.MethodPut || req.Path != "/api/v1/incident/7/components" {
		t.Errorf("unexpected request: %s %s", req.Method, req.Path)
	}
	components, _ := req.Body["components"].([]any)
	if len(components) != 1 {
		t.Fatalf("unexpected components: %#v", req.Body["components"])
	}
	first := components[0].(map[string]any)
	if first["itemId"] != float64(12) || first["status"] != "degraded" {
		t.Errorf("unexpected component: %#v", first)
	}
}

func TestManualComponentItem(t *testing.T) {
	client, requests := fakeAPI(t, 201, `{"id":12,"sectionId":4,"type":"component","monitorId":null,"status":"operational","startDate":"2026-01-15","effectiveName":"Payments","displayName":"Payments","position":2,"enabled":true}`)

	name := "Payments"
	start := "2026-01-15"
	item, err := client.CreateStatusPageSectionItem(3, 4, StatusPageSectionItemInput{
		Type:        "component",
		DisplayName: &name,
		StartDate:   &start,
		Enabled:     true,
	})
	if err != nil {
		t.Fatal(err)
	}

	req := (*requests)[0]
	if req.Path != "/api/v1/status-page/3/section/4/item" {
		t.Errorf("unexpected path: %s", req.Path)
	}
	if _, sent := req.Body["monitorId"]; sent {
		t.Error("monitorId must not be sent for a manual component")
	}
	if _, sent := req.Body["position"]; sent {
		t.Error("position must not be sent when it is not set (the item is appended)")
	}
	if req.Body["type"] != "component" || req.Body["startDate"] != "2026-01-15" {
		t.Errorf("unexpected request body: %#v", req.Body)
	}

	if item.MonitorID != nil || item.Status == nil || *item.Status != "operational" || item.Position != 2 {
		t.Errorf("unexpected item: %+v", item)
	}

	if _, err := client.SetStatusPageComponentStatus(3, 4, 12, "degraded"); err != nil {
		t.Fatal(err)
	}
	req = (*requests)[1]
	if req.Method != http.MethodPut || req.Path != "/api/v1/status-page/3/section/4/item/12/status" || req.Body["status"] != "degraded" {
		t.Errorf("unexpected status request: %s %s %#v", req.Method, req.Path, req.Body)
	}
}

func TestMonitorItemSendsNullDisplayName(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"id":12,"type":"monitor","monitorId":5,"status":null}`)

	monitorID := 5
	if _, err := client.UpdateStatusPageSectionItem(3, 4, 12, StatusPageSectionItemInput{Type: "monitor", MonitorID: &monitorID, Enabled: true}); err != nil {
		t.Fatal(err)
	}

	// A removed display name has to be cleared on the server, so it is sent as null.
	value, sent := (*requests)[0].Body["displayName"]
	if !sent || value != nil {
		t.Errorf("expected displayName null, got %#v (sent: %v)", value, sent)
	}
}

func TestGetStatusPageSubscriber(t *testing.T) {
	client, _ := fakeAPI(t, 200, `{"data":[{"id":1,"channel":"email","status":"pending","target":"a@example.com"},{"id":2,"channel":"webhook","status":"active","target":"hooks.example.com","componentMonitorIds":[5]}],"totalItems":2,"totalPages":1}`)

	subscriber, err := client.GetStatusPageSubscriber(3, 2)
	if err != nil {
		t.Fatal(err)
	}
	if subscriber.Channel != "webhook" || subscriber.Target != "hooks.example.com" || len(subscriber.ComponentMonitorIDs) != 1 {
		t.Errorf("unexpected subscriber: %+v", subscriber)
	}

	if _, err := client.GetStatusPageSubscriber(3, 99); !IsNotFound(err) {
		t.Errorf("expected a not-found error for a missing subscriber, got %v", err)
	}
}

func TestSubscriberSenderClearsAddresses(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"replyTo":null,"fromEmail":null,"domain":null}`)

	sender, err := client.SetStatusPageSubscriberSender(3, StatusPageSubscriberSenderInput{})
	if err != nil {
		t.Fatal(err)
	}

	body := (*requests)[0].Body
	for _, field := range []string{"replyTo", "fromEmail"} {
		if value, sent := body[field]; !sent || value != nil {
			t.Errorf("expected %s null, got %#v (sent: %v)", field, value, sent)
		}
	}
	if sender.Domain != nil {
		t.Errorf("expected no domain, got %+v", sender.Domain)
	}
}

func TestPageSpeedMonitor(t *testing.T) {
	client, requests := fakeAPI(t, 201, `{"id":"42","type":"PAGESPEED","checksDownToAlert":3,"pageSpeed":{"device":"mobile","region":"eu-central-1","pairId":null,"minPerformanceScore":80,"maxLcpMs":null,"maxCls":0.1,"maxTbtMs":null,"breachesToAlert":3,"nextRunAt":null,"latestAudit":null}}`)

	score := 80
	cls := 0.1
	monitor, err := client.CreateMonitor(MonitorInput{
		Type: "PAGESPEED",
		PageSpeed: &PageSpeedInput{
			Device:              "mobile",
			Region:              "eu-central-1",
			MinPerformanceScore: &score,
			MaxCls:              &cls,
			BreachesToAlert:     3,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	pageSpeed, _ := (*requests)[0].Body["pageSpeed"].(map[string]any)
	if pageSpeed["device"] != "mobile" || pageSpeed["minPerformanceScore"] != float64(80) || pageSpeed["maxCls"] != 0.1 {
		t.Errorf("unexpected pageSpeed request: %#v", pageSpeed)
	}
	// Thresholds that are not set are cleared, so they are sent as null.
	if value, sent := pageSpeed["maxLcpMs"]; !sent || value != nil {
		t.Errorf("expected maxLcpMs null, got %#v (sent: %v)", value, sent)
	}
	if _, sent := pageSpeed["pairWithMonitorId"]; sent {
		t.Error("pairWithMonitorId must not be sent when it is not set")
	}

	if monitor.PageSpeed == nil || monitor.PageSpeed.Device != "mobile" || monitor.PageSpeed.MaxCls == nil || *monitor.PageSpeed.MaxCls != 0.1 || monitor.PageSpeed.MaxLcpMs != nil {
		t.Errorf("unexpected page speed settings: %+v", monitor.PageSpeed)
	}
}

func TestMonitorWithoutPageSpeedSendsNoPageSpeed(t *testing.T) {
	client, requests := fakeAPI(t, 201, `{"id":1,"type":"HTTPS","pageSpeed":null}`)

	monitor, err := client.CreateMonitor(MonitorInput{Type: "HTTPS"})
	if err != nil {
		t.Fatal(err)
	}
	if _, sent := (*requests)[0].Body["pageSpeed"]; sent {
		t.Error("pageSpeed must not be sent for other monitor types")
	}
	if monitor.PageSpeed != nil {
		t.Errorf("expected no page speed settings, got %+v", monitor.PageSpeed)
	}
}

func TestPlaywrightMonitor(t *testing.T) {
	client, requests := fakeAPI(t, 201, `{"id":"43","type":"PLAYWRIGHT","playwright":{"region":"eu-central-1","retryRegion":"eu-west-2","runtime":"2027.01","runtimeEndOfLife":"2027-04-30","script":"import '@playwright/test'","envVars":[{"name":"BASE_URL","value":"https://example.com","secret":false},{"name":"LOGIN_PASSWORD","value":null,"secret":true}],"nextRunAt":"2026-12-17T10:00:00+00:00","consecutiveTimeouts":0,"maxConsecutiveTimeouts":5,"pausedForTimeoutsAt":null,"latestRun":null}}`)

	monitor, err := client.CreateMonitor(MonitorInput{
		Type: "PLAYWRIGHT",
		Playwright: &PlaywrightInput{
			Script:  "import '@playwright/test'",
			Region:  "eu-central-1",
			Runtime: "2027.01",
			EnvVars: []PlaywrightEnvVarInput{
				{Name: "BASE_URL", Value: "https://example.com"},
				{Name: "LOGIN_PASSWORD", Value: "hunter2", Secret: true},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	playwright, _ := (*requests)[0].Body["playwright"].(map[string]any)
	envVars, _ := playwright["envVars"].([]any)
	if playwright["script"] != "import '@playwright/test'" || playwright["region"] != "eu-central-1" || playwright["runtime"] != "2027.01" || len(envVars) != 2 {
		t.Fatalf("unexpected playwright request: %#v", playwright)
	}
	secret, _ := envVars[1].(map[string]any)
	if secret["name"] != "LOGIN_PASSWORD" || secret["value"] != "hunter2" || secret["secret"] != true {
		t.Errorf("unexpected secret variable: %#v", secret)
	}

	pw := monitor.Playwright
	if pw == nil || pw.Region != "eu-central-1" || pw.RetryRegion != "eu-west-2" || pw.Script == nil || len(pw.EnvVars) != 2 {
		t.Fatalf("unexpected browser check settings: %+v", pw)
	}
	if pw.Runtime != "2027.01" || pw.RuntimeEndOfLife == nil || *pw.RuntimeEndOfLife != "2027-04-30" {
		t.Errorf("unexpected runtime: %q, end of life %v", pw.Runtime, pw.RuntimeEndOfLife)
	}
	// The value of a secret is never returned.
	if pw.EnvVars[0].Value == nil || *pw.EnvVars[0].Value != "https://example.com" || !pw.EnvVars[1].Secret || pw.EnvVars[1].Value != nil {
		t.Errorf("unexpected variables: %+v", pw.EnvVars)
	}
}

func TestListPlaywrightRegions(t *testing.T) {
	client, requests := fakeAPI(t, 200, `{"regions":[{"code":"eu-central-1","name":"Frankfurt, DE","retryRegion":"eu-west-2"},{"code":"us-east-1","name":"N. Virginia, US","retryRegion":"us-west-1"}],"runtime":"2027.02","runtimes":[{"id":"2027.02","playwright":"1.66.0","node":"26","status":"current","deprecatedAt":null,"endOfLife":null,"default":true},{"id":"2027.01","playwright":"1.66.0","node":"22","status":"deprecated","deprecatedAt":"2026-12-17","endOfLife":"2027-04-30","default":false}],"intervals":[5,10,15,30,60,180,360,720,1440],"maxScriptBytes":65536,"maxEnvVars":50,"traceViewer":true}`)

	result, err := client.ListPlaywrightRegions()
	if err != nil {
		t.Fatal(err)
	}
	if (*requests)[0].Path != "/api/v1/playwright/regions" {
		t.Errorf("unexpected path: %s", (*requests)[0].Path)
	}
	if len(result.Regions) != 2 || result.Regions[0].Code != "eu-central-1" || result.Regions[0].RetryRegion != "eu-west-2" {
		t.Errorf("unexpected regions: %+v", result.Regions)
	}
	if result.Runtime != "2027.02" || len(result.Intervals) != 9 || result.Intervals[0] != 5 {
		t.Errorf("unexpected runtime or intervals: %+v", result)
	}
	if len(result.Runtimes) != 2 {
		t.Fatalf("unexpected runtimes: %+v", result.Runtimes)
	}
	newest, oldest := result.Runtimes[0], result.Runtimes[1]
	if newest.ID != "2027.02" || newest.Node != "26" || newest.Status != "current" || !newest.Default || newest.EndOfLife != nil {
		t.Errorf("unexpected newest runtime: %+v", newest)
	}
	if oldest.ID != "2027.01" || oldest.Status != "deprecated" || oldest.Default || oldest.DeprecatedAt == nil || oldest.EndOfLife == nil || *oldest.EndOfLife != "2027-04-30" {
		t.Errorf("unexpected deprecated runtime: %+v", oldest)
	}
}

func TestListPageSpeedRegions(t *testing.T) {
	client, _ := fakeAPI(t, 200, `{"regions":[{"code":"eu-central-1","name":"Frankfurt, DE"},{"code":"us-east-1","name":"N. Virginia, US"}]}`)

	regions, err := client.ListPageSpeedRegions()
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 2 || regions[0].Code != "eu-central-1" || regions[0].Name != "Frankfurt, DE" {
		t.Errorf("unexpected regions: %+v", regions)
	}
}
