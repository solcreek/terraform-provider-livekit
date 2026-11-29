// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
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

func TestSessionExpiryInvalid(t *testing.T) {
	f := newFakeLiveKit(t)
	t.Setenv("LIVEKIT_SESSION_EXPIRY", "next month")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      envProviderConfig(t, f) + `data "livekit_session" "this" {}`,
			ExpectError: regexp.MustCompile(`Invalid session expiry`),
		}},
	})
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
		got, err := parseSessionExpiry(in)
		if err != nil || !got.Equal(want) {
			t.Errorf("parseSessionExpiry(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "0", "-5", "2026-12-31", "tomorrow"} {
		if _, err := parseSessionExpiry(in); err == nil {
			t.Errorf("parseSessionExpiry(%q) succeeded", in)
		}
	}
}
