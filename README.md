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

## Authentication

The provider requires an API key with the `sdk_` prefix. Set it via:

- Provider configuration: `api_key = "sdk_..."`
- Environment variable: `STATUSDRIFT_API_KEY`

Generate API keys in the StatusDrift dashboard or manage them with the `statusdrift_api_key` resource.

## Resources

| Resource | Description |
|---|---|
| `statusdrift_monitor` | HTTP, TCP, UDP, PING, DNS, PUSH, and page speed monitors |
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

Each resource has a singular data source (lookup by ID or name) and a plural data source (list all). Additional data sources include `statusdrift_locations` for available monitoring regions, `statusdrift_page_speed_regions` for page speed audit regions, and `statusdrift_collaborator` / `statusdrift_collaborators` for looking up organization members.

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
