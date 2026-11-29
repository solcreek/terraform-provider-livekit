// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// envProviderConfig configures the provider from LIVEKIT_SESSION_TOKEN.
func envProviderConfig(t *testing.T, f *fakeLiveKit) string {
	t.Setenv("LIVEKIT_SESSION_TOKEN", fakeToken)
	return requiredProviders + `
provider "livekit" {
  api_url             = "` + f.srv.URL + `"
  requests_per_minute = 0
}
`
}

// A token from the environment, with its expiry from LIVEKIT_SESSION_EXPIRY
// in Unix seconds, as `lk cloud auth` saves it.
func TestSessionFromEnvironment(t *testing.T) {
	f := newFakeLiveKit(t)
	expiry := time.Now().Add(20*24*time.Hour + time.Hour).Truncate(time.Second)
	t.Setenv("LIVEKIT_SESSION_EXPIRY", strconv.FormatInt(expiry.Unix(), 10))
	const name = "data.livekit_session.this"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: envProviderConfig(t, f) + `data "livekit_session" "this" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "user_id", fakeUserID),
				resource.TestCheckResourceAttr(name, "email", fakeUserEmail),
				resource.TestCheckResourceAttr(name, "source", "LIVEKIT_SESSION_TOKEN"),
				resource.TestCheckResourceAttr(name, "expires_at", expiry.UTC().Format(time.RFC3339)),
				resource.TestCheckResourceAttr(name, "expires_in_days", "20"),
			),
		}},
	})
}

// The documented postcondition fails the plan when the session ends within a
// week, and passes otherwise.
func TestSessionPostcondition(t *testing.T) {
	const config = `
data "livekit_session" "current" {
  lifecycle {
    postcondition {
      condition     = coalesce(self.expires_in_days, 0) >= 7
      error_message = "The LiveKit session expires within a week."
    }
  }
}
`
	for _, tc := range []struct {
		name string
		left time.Duration
		fail bool
	}{
		{"far", 20 * 24 * time.Hour, false},
		{"soon", 3 * 24 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiveKit(t)
			t.Setenv("LIVEKIT_SESSION_EXPIRY", strconv.FormatInt(time.Now().Add(tc.left).Unix(), 10))
			step := resource.TestStep{Config: envProviderConfig(t, f) + config}
			if tc.fail {
				step.ExpectError = regexp.MustCompile(`expires within a week`)
			}
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testProtoV6ProviderFactories,
				Steps:                    []resource.TestStep{step},
			})
		})
	}
}

// Without an expiry, the session works and its expiry is null.
func TestSessionExpiryUnknown(t *testing.T) {
	f := newFakeLiveKit(t)
	const name = "data.livekit_session.this"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: f.providerConfig() + `data "livekit_session" "this" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "source", "session_token"),
				resource.TestCheckNoResourceAttr(name, "expires_at"),
				resource.TestCheckNoResourceAttr(name, "expires_in_days"),
			),
		}},
	})
}

// An expired session given as a token is refused before any request, with
// what to renew.
func TestSessionTokenExpired(t *testing.T) {
	f := newFakeLiveKit(t)
	expired := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: requiredProviders + `
provider "livekit" {
  session_token  = "` + fakeToken + `"
  session_expiry = "` + expired + `"
  api_url        = "` + f.srv.URL + `"
}
data "livekit_session" "this" {}
`,
			ExpectError: regexp.MustCompile(`(?s)LiveKit session expired.*session_token.*LIVEKIT_SESSION_EXPIRY`),
		}},
	})
	if n := f.count("GET /v0/users/me"); n != 0 {
		t.Errorf("an expired session sent %d requests", n)
	}
}

// An invalid expiry is reported without repeating it: with the CI secrets
// swapped, it would be the session token.
func TestSessionExpiryInvalid(t *testing.T) {
	newFakeLiveKit(t)
	const swapped = "sessiontokenlookalike0123456789"
	t.Setenv("LIVEKIT_SESSION_TOKEN", fakeToken)
	t.Setenv("LIVEKIT_SESSION_EXPIRY", swapped)

	ctx := context.Background()
	p := &livekitProvider{version: "test", now: time.Now}
	var sr provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &sr)
	typ := sr.Schema.Type().TerraformType(ctx).(tftypes.Object)
	nulls := map[string]tftypes.Value{}
	for name, attrType := range typ.AttributeTypes {
		nulls[name] = tftypes.NewValue(attrType, nil)
	}
	var resp provider.ConfigureResponse
	p.Configure(ctx, provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: sr.Schema, Raw: tftypes.NewValue(typ, nulls)},
	}, &resp)

	if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Invalid session expiry" {
		t.Fatalf("want an invalid session expiry error, got %v", resp.Diagnostics)
	}
	for _, d := range resp.Diagnostics {
		if strings.Contains(d.Summary()+d.Detail(), swapped) {
			t.Errorf("the diagnostic repeats the rejected value: %s", d.Detail())
		}
	}
}

// A session from the CLI configuration reports the expiry saved there, and
// LIVEKIT_SESSION_EXPIRY does not override it.
func TestSessionFromCLIConfig(t *testing.T) {
	f := newFakeLiveKit(t)
	expiry := time.Now().Add(30 * 24 * time.Hour).Truncate(time.Second)
	writeCLIConfig(t, fakeToken, expiry, f.srv.URL)
	t.Setenv("LIVEKIT_SESSION_TOKEN", "")
	t.Setenv("LIVEKIT_SESSION_EXPIRY", "2000000000")
	const name = "data.livekit_session.this"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: requiredProviders + `data "livekit_session" "this" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(name, "source", "cli_config"),
				resource.TestCheckResourceAttr(name, "expires_at", expiry.UTC().Format(time.RFC3339)),
				resource.TestCheckResourceAttr(name, "email", fakeUserEmail),
			),
		}},
	})
}

func TestCheckSessionExpiry(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	p := &livekitProvider{now: func() time.Time { return now }}
	for _, tc := range []struct {
		name          string
		expiry        time.Time
		ok            bool
		warns, errors int
	}{
		{"unknown", time.Time{}, true, 0, 0},
		{"far", now.Add(30 * 24 * time.Hour), true, 0, 0},
		{"soon", now.Add(3 * 24 * time.Hour), true, 1, 0},
		{"expired", now.Add(-time.Minute), false, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			ok := p.checkSessionExpiry(tc.expiry, &diags, "LiveKit session", "The session", "Renew it.")
			if ok != tc.ok || diags.WarningsCount() != tc.warns || diags.ErrorsCount() != tc.errors {
				t.Errorf("ok=%v warnings=%d errors=%d, want %v %d %d", ok, diags.WarningsCount(), diags.ErrorsCount(), tc.ok, tc.warns, tc.errors)
			}
		})
	}
}

func TestParseSessionExpiry(t *testing.T) {
	want := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	for _, in := range []string{"2026-12-31T00:00:00Z", "2026-12-31T08:00:00+08:00", strconv.FormatInt(want.Unix(), 10)} {
		got, ok := parseSessionExpiry(in)
		if !ok || !got.Equal(want) {
			t.Errorf("parseSessionExpiry(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "0", "-5", "2026-12-31", "tomorrow"} {
		if _, ok := parseSessionExpiry(in); ok {
			t.Errorf("parseSessionExpiry(%q) succeeded", in)
		}
	}
}
