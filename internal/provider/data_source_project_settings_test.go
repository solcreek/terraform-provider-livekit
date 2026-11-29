// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestProjectSettingsDataSource(t *testing.T) {
	f := newFakeLiveKit(t)
	f.mutate(func(f *fakeLiveKit) {
		f.project().Codecs = []string{"video/VP8", "audio/opus"}
		f.addProject("p_other", "Other")
	})
	const name = "data.livekit_project_settings.current"
	const config = `
data "livekit_project_settings" "current" {}

data "livekit_project_settings" "other" {
  project_id = "p_other"
}
`
	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: testProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: f.providerConfig() + config,
				Check: tfresource.ComposeAggregateTestCheckFunc(
					tfresource.TestCheckResourceAttr(name, "id", fakeProjectID),
					tfresource.TestCheckResourceAttr(name, "project_id", fakeProjectID),
					tfresource.TestCheckResourceAttr(name, "name", "Acme"),
					tfresource.TestCheckResourceAttr(name, "enable_auto_create", "true"),
					tfresource.TestCheckResourceAttr(name, "enable_analytics", "true"),
					tfresource.TestCheckResourceAttr(name, "disable_token_endpoint", "true"),
					tfresource.TestCheckResourceAttr(name, "enable_remote_unmute", "false"),
					tfresource.TestCheckResourceAttr(name, "enabled_codecs.#", "2"),
					tfresource.TestCheckTypeSetElemAttr(name, "enabled_codecs.*", "audio/opus"),
					tfresource.TestCheckResourceAttr(name, "pinned_regions.#", "0"),
					tfresource.TestCheckResourceAttr(name, "url", "wss://acme-abc123.livekit.cloud"),
					tfresource.TestCheckResourceAttr("data.livekit_project_settings.other", "project_id", "p_other"),
					tfresource.TestCheckResourceAttr("data.livekit_project_settings.other", "name", "Other"),
				),
			},
			{
				// A change made in the dashboard shows on the next read.
				PreConfig: func() { f.mutate(func(f *fakeLiveKit) { f.project().AutoCreate = false }) },
				Config:    f.providerConfig() + config,
				Check:     tfresource.TestCheckResourceAttr(name, "enable_auto_create", "false"),
			},
		},
	})
}

// TestProjectSettingsDataSourceSchema checks that the data source has every
// attribute of the resource, all read-only except project_id.
func TestProjectSettingsDataSourceSchema(t *testing.T) {
	ctx := context.Background()
	var rs resource.SchemaResponse
	(&projectSettingsResource{}).Schema(ctx, resource.SchemaRequest{}, &rs)
	var ds datasource.SchemaResponse
	(&projectSettingsDataSource{}).Schema(ctx, datasource.SchemaRequest{}, &ds)
	if ds.Diagnostics.HasError() {
		t.Fatal(ds.Diagnostics)
	}
	if len(ds.Schema.Attributes) != len(rs.Schema.Attributes) {
		t.Fatalf("data source has %d attributes, resource %d", len(ds.Schema.Attributes), len(rs.Schema.Attributes))
	}
	for name := range rs.Schema.Attributes {
		a, ok := ds.Schema.Attributes[name]
		if !ok {
			t.Errorf("data source lacks %q", name)
			continue
		}
		if name != "project_id" && (a.IsOptional() || a.IsRequired() || !a.IsComputed()) {
			t.Errorf("%q is not read-only", name)
		}
	}
}
