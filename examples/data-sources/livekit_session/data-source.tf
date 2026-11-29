# In CI, pass the session as LIVEKIT_SESSION_TOKEN and its expiry as
# LIVEKIT_SESSION_EXPIRY: the `session_token` and `session_expiry` that
# `lk cloud auth` saves in ~/.livekit/cli-config.yaml.
data "livekit_session" "current" {}

output "session_user" {
  value = data.livekit_session.current.email
}

# Ask for a new session a week ahead, instead of failing with a 401 later.
check "session_not_expiring" {
  assert {
    condition     = coalesce(data.livekit_session.current.expires_in_days, 0) >= 7
    error_message = "The LiveKit session expires within a week, or its expiry is unknown: run `lk cloud auth` and replace LIVEKIT_SESSION_TOKEN and LIVEKIT_SESSION_EXPIRY."
  }
}
