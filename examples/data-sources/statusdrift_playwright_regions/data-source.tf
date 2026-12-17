data "statusdrift_playwright_regions" "all" {}

output "browser_check_region_codes" {
  value = [for region in data.statusdrift_playwright_regions.all.regions : region.code]
}

# The runtimes a check can be pinned to with playwright.runtime, newest first
output "browser_check_runtimes" {
  value = {
    for runtime in data.statusdrift_playwright_regions.all.runtimes :
    runtime.id => "Playwright ${runtime.playwright}, Node ${runtime.node} (${runtime.status})"
  }
}
