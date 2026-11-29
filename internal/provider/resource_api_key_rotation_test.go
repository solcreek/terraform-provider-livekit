// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// TestAPIKeyRotation follows docs/guides/rotating-api-keys.md step by step.
func TestAPIKeyRotation(t *testing.T) {
	f := newFakeLiveKit(t)
	var oldKey, newKey, webhookID string
	keyExists := func(id string) bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.ContainsFunc(f.project().Keys, func(k *fakeKey) bool { return k.ID == id })
	}
	signingKey := func() string {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, wh := range f.project().Webhooks {
			if wh.ID == webhookID {
				return wh.SigningKey
			}
		}
		return ""
	}
	webhook := func(key string) string {
		return fmt.Sprintf(`
resource "livekit_webhook" "events" {
  url         = "https://api.example.com/livekit/webhook"
  signing_key = livekit_api_key.%s.id
}
`, key)
	}
	oldKeyBlock := func(extra string) string {
		return `
resource "livekit_api_key" "backend" {
  description = "Production"` + extra + `
}
`
	}
	const newKeyBlock = `
resource "livekit_api_key" "backend_next" {
  description = "Production (from 2026-12)"
}
`
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		CheckDestroy: func(*terraform.State) error {
			if keyExists(newKey) {
				return fmt.Errorf("key %s still exists", newKey)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				// The starting point.
				Config: f.providerConfig() + oldKeyBlock("") + webhook("backend"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrWith("livekit_api_key.backend", "id", func(v string) error { oldKey = v; return nil }),
					resource.TestCheckResourceAttrWith("livekit_webhook.events", "id", func(v string) error { webhookID = v; return nil }),
				),
			},
			{
				// 1. Add the new key; nothing else changes.
				Config: f.providerConfig() + oldKeyBlock("") + newKeyBlock + webhook("backend"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("livekit_api_key.backend_next", plancheck.ResourceActionCreate),
					plancheck.ExpectResourceAction("livekit_api_key.backend", plancheck.ResourceActionNoop),
					plancheck.ExpectResourceAction("livekit_webhook.events", plancheck.ResourceActionNoop),
				}},
				Check: resource.TestCheckResourceAttrWith("livekit_api_key.backend_next", "id", func(v string) error { newKey = v; return nil }),
			},
			{
				// 3. Move the webhook to the new key, in place.
				Config: f.providerConfig() + oldKeyBlock("") + newKeyBlock + webhook("backend_next"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("livekit_webhook.events", plancheck.ResourceActionUpdate),
				}},
				Check: func(*terraform.State) error {
					if got := signingKey(); got != newKey {
						return fmt.Errorf("webhook signing key is %q, want %q", got, newKey)
					}
					return nil
				},
			},
			{
				// 5. Removing the old key's block while it is protected is refused.
				Config:      f.providerConfig() + newKeyBlock + webhook("backend_next"),
				ExpectError: regexp.MustCompile(`Deletion protection is enabled`),
			},
			{
				// 5, first apply: turning the protection off keeps the key.
				Config: f.providerConfig() + oldKeyBlock("\n  deletion_protection = false") + newKeyBlock + webhook("backend_next"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("livekit_api_key.backend", plancheck.ResourceActionUpdate),
				}},
				Check: func(*terraform.State) error {
					if !keyExists(oldKey) {
						return fmt.Errorf("key %s was deleted when only its protection changed", oldKey)
					}
					return nil
				},
			},
			{
				// 5, second apply: removing the block deletes the old key.
				Config: f.providerConfig() + newKeyBlock + webhook("backend_next"),
				Check: func(*terraform.State) error {
					if keyExists(oldKey) {
						return fmt.Errorf("key %s still exists", oldKey)
					}
					return nil
				},
			},
			{
				// 6. A moved block keeps the original address without touching the key.
				Config: f.providerConfig() + `
resource "livekit_api_key" "backend" {
  description = "Production (from 2026-12)"
}

moved {
  from = livekit_api_key.backend_next
  to   = livekit_api_key.backend
}

output "livekit_api_key" {
  value = livekit_api_key.backend.id
}

output "livekit_api_secret" {
  value     = livekit_api_key.backend.secret
  sensitive = true
}
` + webhook("backend"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("livekit_api_key.backend", plancheck.ResourceActionNoop),
					plancheck.ExpectResourceAction("livekit_webhook.events", plancheck.ResourceActionNoop),
				}},
				Check: resource.TestCheckResourceAttrWith("livekit_api_key.backend", "id", func(v string) error {
					if v != newKey {
						return fmt.Errorf("key is %s, want %s", v, newKey)
					}
					return nil
				}),
			},
			{
				// Let the test destroy the remaining key.
				Config: f.providerConfig() + `
resource "livekit_api_key" "backend" {
  description         = "Production (from 2026-12)"
  deletion_protection = false
}
` + webhook("backend"),
			},
		},
	})
}
