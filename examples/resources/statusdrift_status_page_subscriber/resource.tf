# Post the updates of the page to a Slack channel.
resource "statusdrift_status_page_subscriber" "ops_slack" {
  status_page_id = statusdrift_status_page.custom.id
  channel        = "slack"
  target         = var.slack_webhook_url
  label          = "#ops"
  contact_email  = "ops@example.com"
}

# An email subscriber who only follows one manual component. The address gets
# a confirmation email and stays pending until it is confirmed.
resource "statusdrift_status_page_subscriber" "finance" {
  status_page_id     = statusdrift_status_page.custom.id
  channel            = "email"
  target             = "finance@example.com"
  component_item_ids = [statusdrift_status_page_section_item.payment_provider.id]
}
