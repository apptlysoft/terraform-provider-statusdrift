# Changelog

## 1.4.0

FEATURES:

* **Resource `statusdrift_monitor`:** Add the `PLAYWRIGHT` monitor type, a browser check, with the `playwright` attribute: the Playwright `script` that runs in headless Chromium, the `region` it runs in, the `runtime` it runs on (the pinned Playwright and Node versions; the default one when left out), and the script's environment variables in `env_vars` and `secret_env_vars`
* **Data Source `statusdrift_monitor`:** Add `playwright` (the script, region, retry region, runtime and its end of life, plain environment variables and the names of the secret ones) and `page_speed` (device, region, thresholds, `breaches_to_alert` and `pair_id`)
* **New Data Source:** `statusdrift_playwright_regions` lists the regions browser checks can run in, each with the region a failed run is tried again from, the runtimes a check can run on, and the intervals a check can have

BUG FIXES:

* **Resource `statusdrift_on_call_policy`:** Fix "Provider produced inconsistent result after apply" on `is_default` when a policy is created in an organization with no default on-call policy. The API makes the first `org_default` policy the default; `is_default` now tells what the API has when it is left out, instead of defaulting to `false`. Setting `is_default = false` on the default policy is an error that says to set it on another policy, as the default cannot be unset
* **Resource `statusdrift_monitor`:** A browser check saved in the app no longer shows `url`, `host`, `port`, `rw_timeout` and `connection_timeout` as changed: they are not settings of a browser check

NOTES:

* **Resource `statusdrift_monitor`:** The API never returns the value of a secret environment variable. A value in `secret_env_vars` that was changed outside Terraform is not seen, and a secret added outside Terraform shows as a change until it is set in the configuration or removed by an apply
* **Resource `statusdrift_monitor`:** StatusDrift pauses a browser check whose script times out five runs in a row without ever having passed. The paused monitor shows as `enabled` changing back to `true`, and the next apply starts it again
* **Resource `statusdrift_monitor`:** A browser check stays on its runtime until `playwright.runtime` changes it. A deprecated runtime runs until its end of life (`runtime_end_of_life` of the `statusdrift_monitor` data source); after that StatusDrift moves the check to the default runtime, and a configuration that still names the retired runtime has to be changed, as the API no longer accepts it

## 1.3.0

FEATURES:

* **Resource `statusdrift_monitor`:** Add the `TCP_CERT` monitor type: it watches the TLS certificate of a mail server or another TCP service, set by `host` and `port` (1-65535)
* **Resource `statusdrift_monitor`:** Add `cert_expiry_thresholds` to `HTTPS_CERT` and `TCP_CERT` monitors: the days before the certificate expires at which to alert (default 30, 14, 7 and 1)
* **Resource `statusdrift_monitor`:** Add `confirmation_region` to region monitors: a second region confirms an outage before it is alerted on, and an outage it cannot confirm is recorded as regional without an incident or an alert
* **Data Source `statusdrift_monitor`:** Add `confirmation_region`, `cert_expiry_thresholds` and `last_check_error`

BUG FIXES:

* **Resource `statusdrift_monitor`:** `url`, `host`, `port` and `dns_hostname` set from a variable or from another resource's attribute are no longer reported as missing by `terraform validate` or `terraform plan`

NOTES:

* **Resource `statusdrift_monitor`:** A monitor whose confirmation region was set outside Terraform (in the app or with provider 1.2.0, which leaves it unchanged) shows a change that removes it, until `confirmation_region` is added to its configuration
* **Resource `statusdrift_monitor`:** An `HTTPS_CERT` monitor whose expiry alert days were changed outside Terraform shows a change back to the defaults, until `cert_expiry_thresholds` is added to its configuration. Monitors on the defaults show no change

## 1.2.0

FEATURES:

* **Resource `statusdrift_monitor`:** Add the `PAGESPEED` monitor type with the `page_speed` attribute: device, region, optional thresholds (`min_performance_score`, `max_lcp_ms`, `max_cls`, `max_tbt_ms`), `breaches_to_alert`, and `pair_with_monitor_id` to pair a desktop and a mobile monitor of the same page
* **New Data Source:** `statusdrift_page_speed_regions` lists the regions page speed audits can run in
* **Resource `statusdrift_status_page`:** Add `language` (10 languages) and `template` (classic, minimal, grid, split)
* **Resource `statusdrift_status_page`:** Add subscription settings: `subscriptions_enabled`, `subscriber_channels`, `notify_automatic_incidents` and `automatic_incident_delay_minutes`
* **New Resource:** `statusdrift_status_page_section_item` puts a monitor in a status page section, or adds a manual component (a service with no monitor) with an optional `start_date` and `status`
* **Resource `statusdrift_incident`:** Add incidents reported on a status page about its manual components (`status_page_id`, `title`, `component` blocks), and `notify_subscribers`
* **New Resource:** `statusdrift_status_page_subscriber` adds an email, webhook, Slack, Microsoft Teams or Discord subscriber to a status page
* **New Resource:** `statusdrift_status_page_subscriber_sender` sets the Reply-To and custom From address of subscriber emails, and exposes the DNS records of the From domain
* **Data Source `statusdrift_status_page`:** Add `language`, `template` and `subscriptions_enabled`
* **Data Source `statusdrift_incident`:** Add `status_page_id` and `name`

BUG FIXES:

* **Resource `statusdrift_sla_policy`:** `monitor_ids`, `tag_ids` and `group_ids` no longer show a change on every plan when the API returns the IDs in another order than the configuration
* **Resource `statusdrift_monitor`:** `location_ids` and `tag_ids` keep the configured order in the same way
* **Resource `statusdrift_maintenance_window`:** A window created with `enabled = false` is now disabled by the same apply, instead of showing a change on the next plan
* **Resource `statusdrift_on_call_policy`:** Deleting the default policy no longer fails. If other organization-wide policies exist, the oldest one becomes the default, and a warning names it.

NOTES:

* **Resource `statusdrift_incident`:** `monitor_id` is now optional: exactly one of `monitor_id` or `status_page_id` is required. Existing configurations are not affected.
* **Data Sources `statusdrift_incident`, `statusdrift_incidents`:** `monitor_id` is null for an incident reported on a status page

## 1.1.0

FEATURES:

* **Resource `statusdrift_sla_policy`:** Add `scope` attribute for organization-wide or group-specific SLA policies
* **Resource `statusdrift_monitor`:** Add `assertion` block for response body validation using JSON Path, XPath, or regex expressions with configurable comparison operators
* **Resource `statusdrift_on_call_schedule`:** Add `scope_type` and `monitor_group_id` attributes for group-scoped on-call schedules

## 1.0.0

FEATURES:

* **New Resource:** `statusdrift_monitor` — HTTP, HTTPS, TCP, UDP, PING, DNS, and PUSH monitors with location selection and embedded alerts
* **New Resource:** `statusdrift_monitor_group` — monitor grouping
* **New Resource:** `statusdrift_tag` — resource tagging with color support
* **New Resource:** `statusdrift_notification_channel` — 20 channel types (email, Slack, PagerDuty, OpsGenie, Datadog, and more)
* **New Resource:** `statusdrift_alert` — standalone alert rule management
* **New Resource:** `statusdrift_status_page` — public and private status pages with themes, social links, and custom CSS
* **New Resource:** `statusdrift_status_page_section` — status page sections
* **New Resource:** `statusdrift_status_page_announcement` — status page announcements
* **New Resource:** `statusdrift_maintenance_window` — one-time, daily, weekly, and monthly maintenance windows
* **New Resource:** `statusdrift_incident` — manual incident creation and resolution
* **New Resource:** `statusdrift_api_key` — API key management with granular permissions, expiration, and sensitive key handling
* **New Resource:** `statusdrift_sla_policy` — SLA policies with uptime targets, window types, response time SLA, and monitor/tag/group selection
* **New Resource:** `statusdrift_on_call_schedule` — on-call rotation scheduling with daily/weekly frequency and timezone support
* **New Resource:** `statusdrift_on_call_schedule_override` — on-call schedule overrides for temporary coverage
* **New Resource:** `statusdrift_on_call_policy` — on-call escalation policies with multi-step escalation, schedule and member targets
* **New Data Source:** Singular and plural data sources for all resource types (lookup by ID/name, or list all)
* **New Data Source:** `statusdrift_locations` — available monitoring regions
* **New Data Source:** `statusdrift_collaborator` / `statusdrift_collaborators` — lookup and list organization collaborators
