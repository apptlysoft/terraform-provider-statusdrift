resource "statusdrift_monitor" "api_health" {
  name          = "API Health Check"
  type          = "HTTPS"
  url           = "https://api.example.com/health"
  interval      = 5
  enabled       = true
  location_type = "region"
  region        = "north_america"

  # Before alerting, confirm the outage from Europe: if the API is still
  # reachable from there, the outage is regional and nobody is alerted.
  confirmation_region = "europe"

  http_method          = "GET"
  expected_status_code = "200"
  max_redirects        = 3
  rw_timeout           = 10
  connection_timeout   = 10

  monitor_group_id = statusdrift_monitor_group.production.id
  tag_ids          = [statusdrift_tag.critical.id]

  locations_down_to_alert = 1
  checks_down_to_alert    = 2
  warning_threshold_ms    = 5000

  alert {
    notification_channel_ids   = [statusdrift_notification_channel.slack_alerts.id]
    conditions                 = ["down", "warning"]
    delay_minutes              = 2
    enabled                    = true
    recurring_interval_minutes = 15
    max_recurrences            = 5
    notify_on_call             = true
    on_call_policy_id          = statusdrift_on_call_policy.default.id
  }

  assertion {
    type           = "json_path"
    expression     = "$.status"
    comparison     = "equals"
    expected_value = "healthy"
  }

  assertion {
    type       = "regex"
    expression = "\"status\"\\s*:\\s*\"healthy\""
    comparison = "matches"
  }
}

resource "statusdrift_monitor" "dns_check" {
  name                = "DNS Monitor"
  type                = "DNS"
  interval            = 60
  enabled             = true
  location_type       = "region"
  region              = "north_america"
  dns_hostname        = "example.com"
  dns_monitoring_mode = "discovery"
}

# Page speed monitor: Lighthouse audits of a page, with optional thresholds.
resource "statusdrift_monitor" "home_speed_mobile" {
  name          = "Home page speed (Mobile)"
  type          = "PAGESPEED"
  url           = "https://example.com"
  interval      = 360
  location_type = "locations"

  page_speed = {
    device                = "mobile"
    region                = "eu-central-1"
    min_performance_score = 80
    max_lcp_ms            = 2500
    max_cls               = 0.1
    breaches_to_alert     = 2
  }
}

# The desktop monitor of the same page, paired with the mobile one.
resource "statusdrift_monitor" "home_speed_desktop" {
  name          = "Home page speed (Desktop)"
  type          = "PAGESPEED"
  url           = "https://example.com"
  interval      = 360
  location_type = "locations"

  page_speed = {
    device               = "desktop"
    region               = "eu-central-1"
    pair_with_monitor_id = statusdrift_monitor.home_speed_mobile.id
  }
}

# Browser check: a Playwright script run in headless Chromium.
# Keep the script in a file next to the configuration: in a heredoc, Terraform
# reads the ${...} of a JavaScript template literal as its own.
resource "statusdrift_monitor" "login_flow" {
  name          = "Login flow"
  type          = "PLAYWRIGHT"
  interval      = 15
  location_type = "locations"

  playwright = {
    script = file("${path.module}/login.spec.ts")
    region = "eu-central-1"

    # The Playwright and Node versions the script runs on. Left out, a new
    # check gets the default runtime and an existing one keeps the one it has.
    runtime = "2027.02"

    env_vars = {
      BASE_URL   = "https://app.example.com"
      LOGIN_USER = "monitoring@example.com"
    }

    # Read in the script as process.env.LOGIN_PASSWORD
    secret_env_vars = {
      LOGIN_PASSWORD = var.login_password
    }
  }
}

# Certificate of a site, with its own expiry alert days.
resource "statusdrift_monitor" "site_certificate" {
  name          = "example.com certificate"
  type          = "HTTPS_CERT"
  url           = "https://example.com"
  interval      = 1440
  location_type = "region"
  region        = "europe"

  cert_expiry_thresholds = [60, 30, 7]

  alert {
    notification_channel_ids = [statusdrift_notification_channel.slack_alerts.id]
    conditions               = ["down", "cert_expiry"]
  }
}

# Certificate of a mail server (SMTPS), alerted 30, 14, 7 and 1 days before it
# expires, and when it cannot be read or is not valid.
resource "statusdrift_monitor" "mail_certificate" {
  name          = "Mail server certificate"
  type          = "TCP_CERT"
  host          = "mail.example.com"
  port          = 465
  interval      = 60
  location_type = "region"
  region        = "europe"

  alert {
    notification_channel_ids = [statusdrift_notification_channel.slack_alerts.id]
    conditions               = ["down", "cert_expiry"]
  }
}
