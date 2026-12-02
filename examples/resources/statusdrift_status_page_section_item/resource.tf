# A monitor shown in a section.
resource "statusdrift_status_page_section_item" "api" {
  status_page_id = statusdrift_status_page.custom.id
  section_id     = statusdrift_status_page_section.services.id
  monitor_id     = statusdrift_monitor.api_health.id
  display_name   = "Public API"
}

# A manual component: a service with no monitor, whose status is set by hand
# or by a status page incident.
resource "statusdrift_status_page_section_item" "payment_provider" {
  status_page_id = statusdrift_status_page.custom.id
  section_id     = statusdrift_status_page_section.services.id
  type           = "component"
  display_name   = "Payment provider"
  start_date     = "2026-01-15"
}
