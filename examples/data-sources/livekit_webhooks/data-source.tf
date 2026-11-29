data "livekit_webhooks" "all" {}

data "livekit_api_keys" "all" {}

# The IDs to import, by URL, when adopting a project.
output "webhooks" {
  value = { for w in data.livekit_webhooks.all.webhooks : w.id => w.url }
}

locals {
  webhook_urls = [for w in data.livekit_webhooks.all.webhooks : w.url]
  key_ids      = [for k in data.livekit_api_keys.all.keys : k.id]
}

# Creating a webhook is not idempotent: a lost state can register a URL twice.
check "no_duplicate_webhook_urls" {
  assert {
    condition     = length(local.webhook_urls) == length(distinct(local.webhook_urls))
    error_message = "Two webhooks deliver to the same URL, so every event arrives twice."
  }
}

# A webhook keeps the ID of a deleted signing key, and its deliveries can no
# longer be verified.
check "webhooks_signed_by_existing_keys" {
  assert {
    condition = alltrue([
      for w in data.livekit_webhooks.all.webhooks : contains(local.key_ids, w.signing_key)
    ])
    error_message = "A webhook is signed by an API key that no longer exists."
  }
}
