# StatusDrift Terraform Provider

[![Terraform Registry](https://img.shields.io/badge/terraform-registry-7B42BC?logo=terraform)](https://registry.terraform.io/providers/apptlysoft/statusdrift/latest)
[![Latest release](https://img.shields.io/github/v/release/apptlysoft/terraform-provider-statusdrift)](https://github.com/apptlysoft/terraform-provider-statusdrift/releases/latest)
[![License: MPL 2.0](https://img.shields.io/badge/license-MPL%202.0-blue)](LICENSE)

The StatusDrift provider manages [StatusDrift](https://statusdrift.com) uptime monitoring infrastructure as code.

## Requirements

- [Terraform](https://developer.hashicorp.com/terraform/downloads) >= 1.0
- [Go](https://golang.org/doc/install) >= 1.24 (for building from source)

## Usage

```hcl
terraform {
  required_providers {
    statusdrift = {
      source = "apptlysoft/statusdrift"
    }
  }
}

provider "statusdrift" {
  api_key = var.statusdrift_api_key # Or set STATUSDRIFT_API_KEY env var
}
```

## Full example

A complete configuration to copy and paste: four monitors (a website and an API whose outages a second region confirms, the TLS certificate of the website, and the TLS certificate of a mail server), an SLA policy, and a public status page. Set `STATUSDRIFT_API_KEY`, replace the `example.com` addresses with your own, and run `terraform init` and `terraform apply`.

`region` and `confirmation_region` take region keys such as `north_america`, `europe` or `asia`. The `statusdrift_locations` data source lists every location with its region.

```hcl
terraform {
  required_providers {
    statusdrift = {
      source  = "apptlysoft/statusdrift"
      version = "~> 1.3"
    }
  }
}

# Reads the API key from the STATUSDRIFT_API_KEY environment variable.
provider "statusdrift" {}

variable "alert_email" {
  description = "Where alerts are sent"
  type        = string
  default     = "ops@example.com"
}

# ------------------------------------------------------------------------------
# Alerting and grouping
# ------------------------------------------------------------------------------

resource "statusdrift_notification_channel" "ops_email" {
  name = "Ops email"
  type = "email"
  config = {
    email = var.alert_email
  }
}

# Monitors with this tag are on the status page and in the SLA policy.
resource "statusdrift_tag" "public" {
  name  = "public"
  color = "#10B981"
}

# ------------------------------------------------------------------------------
# Monitors
# ------------------------------------------------------------------------------

# Website, checked from North America. Before anyone is alerted, Europe checks
# it once: if the site is reachable from there, the outage is regional and is
# recorded without an incident or an alert.
resource "statusdrift_monitor" "website" {
  name                = "Website"
  type                = "HTTPS"
  url                 = "https://example.com"
  interval            = 5
  location_type       = "region"
  region              = "north_america"
  confirmation_region = "europe"

  http_method          = "GET"
  expected_status_code = "200"
  checks_down_to_alert = 2

  tag_ids = [statusdrift_tag.public.id]

  alert {
    notification_channel_ids = [statusdrift_notification_channel.ops_email.id]
    conditions               = ["down", "up"]
  }
}

# API health endpoint, checked from Europe and confirmed from North America,
# with a response body assertion and a slow-response warning.
resource "statusdrift_monitor" "api" {
  name                = "API"
  type                = "HTTPS"
  url                 = "https://api.example.com/health"
  interval            = 5
  location_type       = "region"
  region              = "europe"
  confirmation_region = "north_america"

  http_method          = "GET"
  expected_status_code = "200"
  warning_threshold_ms = 2000

  tag_ids = [statusdrift_tag.public.id]

  assertion {
    type           = "json_path"
    expression     = "$.status"
    comparison     = "equals"
    expected_value = "ok"
  }

  alert {
    notification_channel_ids = [statusdrift_notification_channel.ops_email.id]
    conditions               = ["down", "up", "warning"]
  }
}

# TLS certificate of the website: alerts 30, 14 and 7 days before it expires,
# and when the certificate cannot be read or is not valid.
resource "statusdrift_monitor" "website_certificate" {
  name          = "Website certificate"
  type          = "HTTPS_CERT"
  url           = "https://example.com"
  interval      = 1440
  location_type = "region"
  region        = "europe"

  cert_expiry_thresholds = [30, 14, 7]

  alert {
    notification_channel_ids = [statusdrift_notification_channel.ops_email.id]
    conditions               = ["down", "cert_expiry"]
  }
}

# TLS certificate of the mail server (SMTPS on port 465). Without
# cert_expiry_thresholds it alerts 30, 14, 7 and 1 days before expiry.
resource "statusdrift_monitor" "mail_certificate" {
  name          = "Mail server certificate"
  type          = "TCP_CERT"
  host          = "mail.example.com"
  port          = 465
  interval      = 60
  location_type = "region"
  region        = "europe"

  alert {
    notification_channel_ids = [statusdrift_notification_channel.ops_email.id]
    conditions               = ["down", "cert_expiry"]
  }
}

# ------------------------------------------------------------------------------
# SLA policy: 99.9% uptime per calendar month for every monitor tagged
# "public", and responses under one second.
# ------------------------------------------------------------------------------

resource "statusdrift_sla_policy" "public_services" {
  name          = "Public services"
  uptime_target = 99.9
  window_type   = "calendar_month"
  scope         = "org"

  response_time_sla_enabled  = true
  response_time_threshold_ms = 1000

  tag_ids = [statusdrift_tag.public.id]
}

# ------------------------------------------------------------------------------
# Status page: the monitors tagged "public", with 90 days of history
# ------------------------------------------------------------------------------

resource "statusdrift_status_page" "public" {
  name        = "Example Status"
  type        = "tag"
  tag_id      = statusdrift_tag.public.id
  enabled     = true
  description = "Current status of the Example website and API"

  language    = "en"
  template    = "classic"
  color_theme = "light"
  timezone    = "Europe/Berlin"

  show_overall_status = true
  show_uptime         = true
  show_response_time  = true
  show_incidents      = true
  show_announcements  = true
  show_history        = true
  history_days        = 90

  social_links {
    platform = "github"
    url      = "https://github.com/example"
  }
}

output "status_page_slug" {
  value = statusdrift_status_page.public.slug
}
```

## Authentication

The provider requires an API key with the `sdk_` prefix. Set it via:

- Provider configuration: `api_key = "sdk_..."`
- Environment variable: `STATUSDRIFT_API_KEY`

Generate API keys in the StatusDrift dashboard or manage them with the `statusdrift_api_key` resource.

## Resources

| Resource | Description |
|---|---|
| `statusdrift_monitor` | HTTP, TCP, UDP, PING, DNS, PUSH, page speed, browser check (Playwright) and TLS certificate (HTTPS and TCP) monitors, with outages confirmed from a second region |
| `statusdrift_monitor_group` | Monitor grouping |
| `statusdrift_tag` | Resource tagging |
| `statusdrift_notification_channel` | Email, Slack, PagerDuty, and 17 more channel types |
| `statusdrift_alert` | Alert rules for monitors |
| `statusdrift_status_page` | Public and private status pages, with language, design template and subscription settings |
| `statusdrift_status_page_section` | Status page sections |
| `statusdrift_status_page_section_item` | Monitors and manual components in a status page section |
| `statusdrift_status_page_subscriber` | Status page subscribers (email, webhook, Slack, Teams, Discord) |
| `statusdrift_status_page_subscriber_sender` | Reply-To and custom From address of subscriber emails |
| `statusdrift_status_page_announcement` | Status page announcements |
| `statusdrift_maintenance_window` | Scheduled maintenance windows |
| `statusdrift_incident` | Manual incidents on monitors and on status page components |
| `statusdrift_api_key` | API key management with granular permissions |
| `statusdrift_sla_policy` | SLA policies with uptime targets |
| `statusdrift_on_call_schedule` | On-call rotation scheduling |
| `statusdrift_on_call_schedule_override` | On-call schedule overrides |
| `statusdrift_on_call_policy` | On-call escalation policies |

## Data Sources

Each resource has a singular data source (lookup by ID or name) and a plural data source (list all). Additional data sources include `statusdrift_locations` for available monitoring regions, `statusdrift_page_speed_regions` for page speed audit regions, `statusdrift_playwright_regions` for browser check regions, and `statusdrift_collaborator` / `statusdrift_collaborators` for looking up organization members.

## Development

```bash
# Build
make build

# Install locally
make install

# Run tests
make test

# Generate documentation
make generate

# Cross-compile for all platforms
make build-all
```

## Documentation

The full reference for every resource and data source is on the [Terraform Registry](https://registry.terraform.io/providers/apptlysoft/statusdrift/latest/docs). Release notes are in [CHANGELOG.md](CHANGELOG.md).

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems as described in [SECURITY.md](SECURITY.md).

## License

Mozilla Public License 2.0. See [LICENSE](LICENSE).
