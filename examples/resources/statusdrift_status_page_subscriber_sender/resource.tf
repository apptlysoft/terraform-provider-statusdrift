resource "statusdrift_status_page_subscriber_sender" "custom" {
  status_page_id = statusdrift_status_page.custom.id
  reply_to       = "support@example.com"
  from_email     = "status@example.com"
}

# The DNS records to publish for the From domain.
output "status_sender_dns_records" {
  value = statusdrift_status_page_subscriber_sender.custom.dns_records
}
