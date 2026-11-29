data "livekit_project_settings" "current" {}

# Every setting, to review before deciding which to manage.
output "project_settings" {
  value = data.livekit_project_settings.current
}

# A setting the application depends on but no configuration manages: a
# change in the dashboard shows up as a warning on the next plan.
check "auto_create_on" {
  assert {
    condition     = data.livekit_project_settings.current.enable_auto_create
    error_message = "Room auto-create was turned off; every join to a room that does not exist yet will fail."
  }
}
