---
page_title: "Rotating an API key"
subcategory: "Guides"
description: |-
  Replace the API key your servers use, and the key that signs a webhook, without an outage.
---

# Rotating an API key

An API key cannot be changed: a new `description` or `service_account` replaces
it, and a deleted key cannot be restored. Every server and webhook that uses the
old key stops the moment it is deleted, and a webhook keeps the ID of a deleted
key, so its deliveries can no longer be verified.

Rotate by adding the new key next to the old one, moving everything to it, and
deleting the old key last. Do not rotate by editing the old key's `description`:
that asks for a replacement, which `deletion_protection` refuses, and without
the protection the old key would be gone before anything moved off it.

The steps below start from this configuration:

```terraform
resource "livekit_api_key" "backend" {
  description = "Production"
}

resource "livekit_webhook" "events" {
  url         = "https://api.example.com/livekit/webhook"
  signing_key = livekit_api_key.backend.id
}
```

## 1. Add the new key

```terraform
resource "livekit_api_key" "backend" {
  description = "Production"
}

resource "livekit_api_key" "backend_next" {
  description = "Production (from 2026-12)"
}
```

Apply. Nothing uses the new key yet, so this changes nothing for the servers.

## 2. Make the webhook receiver accept both keys

Deliveries are signed with the secret of the webhook's `signing_key`. Until the
webhook moves, they come signed by the old key; after, by the new one. Deploy
the receiver with both key pairs before you move the webhook, so no delivery
fails verification during the switch.

## 3. Move the webhook to the new key

```terraform
resource "livekit_webhook" "events" {
  url         = "https://api.example.com/livekit/webhook"
  signing_key = livekit_api_key.backend_next.id
}
```

Apply. The webhook is updated in place; its ID does not change.

## 4. Move the servers to the new key

Pass the new key and secret to wherever the servers read them, for example:

```terraform
output "livekit_api_key" {
  value = livekit_api_key.backend_next.id
}

output "livekit_api_secret" {
  value     = livekit_api_key.backend_next.secret
  sensitive = true
}
```

Deploy, and confirm nothing still uses the old key: every server, every token
issuer, and the webhook receiver's verification (which can now drop the old
pair). The [`livekit_webhooks`](../data-sources/webhooks.md) data source lists
the `signing_key` of every webhook in the project, including ones this
configuration does not manage.

## 5. Delete the old key

The provider reads `deletion_protection` from the state when it deletes, so
this takes two applies. First turn the protection off:

```terraform
resource "livekit_api_key" "backend" {
  description         = "Production"
  deletion_protection = false
}
```

Apply, then remove the `livekit_api_key.backend` block and apply again. The
second apply deletes the old key.

## 6. Optional: keep the original address

To go on calling the key `livekit_api_key.backend`, rename the resource,
record the move, and point every reference back at the original name. A
`moved` block moves the key in the state; it does not rewrite references in
the configuration.

```terraform
resource "livekit_api_key" "backend" {
  description = "Production (from 2026-12)"
}

moved {
  from = livekit_api_key.backend_next
  to   = livekit_api_key.backend
}

resource "livekit_webhook" "events" {
  url         = "https://api.example.com/livekit/webhook"
  signing_key = livekit_api_key.backend.id
}

output "livekit_api_key" {
  value = livekit_api_key.backend.id
}

output "livekit_api_secret" {
  value     = livekit_api_key.backend.secret
  sensitive = true
}
```

The plan shows a move and no change to the key or the webhook.

## Catching a webhook left on a deleted key

A `check` block warns on every plan when a webhook is signed by a key that no
longer exists:

```terraform
data "livekit_webhooks" "all" {}

data "livekit_api_keys" "all" {}

check "webhooks_signed_by_existing_keys" {
  assert {
    condition = alltrue([
      for w in data.livekit_webhooks.all.webhooks :
      contains([for k in data.livekit_api_keys.all.keys : k.id], w.signing_key)
    ])
    error_message = "A webhook is signed by an API key that no longer exists."
  }
}
```
