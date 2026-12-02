data "statusdrift_page_speed_regions" "all" {}

output "page_speed_region_codes" {
  value = [for region in data.statusdrift_page_speed_regions.all.regions : region.code]
}
