# In CI, pass the session as LIVEKIT_SESSION_TOKEN and its expiry as
# LIVEKIT_SESSION_EXPIRY: the `session_token` and `session_expiry` that
# `lk cloud auth` saves in ~/.livekit/cli-config.yaml.
data "livekit_session" "current" {
  # Fail the plan a week before the session ends, instead of with a 401
  # later. A `check` block would only warn, and the plan would succeed.
  lifecycle {
    postcondition {
      condition     = coalesce(self.expires_in_days, 0) >= 7
      error_message = "The LiveKit session expires within a week, or its expiry is unknown: run `lk cloud auth` and replace LIVEKIT_SESSION_TOKEN and LIVEKIT_SESSION_EXPIRY."
    }
  }
}

output "session_user" {
  value = data.livekit_session.current.email
}
