resource "statusdrift_incident" "api_outage" {
  monitor_id = statusdrift_monitor.api_health.id
  message    = "API is returning 500 errors intermittently"
  priority   = "high"
}

# Incident reported on a custom status page, about its manual components.
resource "statusdrift_incident" "payments_outage" {
  status_page_id = statusdrift_status_page.custom.id
  title          = "Card payments are failing"
  message        = "Our payment provider reports an outage. We are following their updates."
  priority       = "high"

  component {
    item_id = statusdrift_status_page_section_item.payment_provider.id
    status  = "major_outage"
  }
}
