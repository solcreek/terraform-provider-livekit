// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
)

var _ datasource.DataSourceWithConfigure = (*projectSettingsDataSource)(nil)

// projectSettingsDataSource reads every setting livekit_project_settings
// knows, including the ones a configuration does not manage. Its schema is
// derived from the resource's, so a setting added there appears here too.
type projectSettingsDataSource struct{ data *providerData }

func newProjectSettingsDataSource() datasource.DataSource { return &projectSettingsDataSource{} }

func (d *projectSettingsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_settings"
}

func (d *projectSettingsDataSource) Schema(ctx context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	var rs resource.SchemaResponse
	(&projectSettingsResource{}).Schema(ctx, resource.SchemaRequest{}, &rs)
	attrs := make(map[string]schema.Attribute, len(rs.Schema.Attributes))
	for name, a := range rs.Schema.Attributes {
		desc := strings.ReplaceAll(a.GetMarkdownDescription(), " Left as it is when not set.", "")
		switch a := a.(type) {
		case rschema.BoolAttribute:
			attrs[name] = schema.BoolAttribute{MarkdownDescription: desc, Computed: true}
		case rschema.StringAttribute:
			attrs[name] = schema.StringAttribute{MarkdownDescription: desc, Computed: true}
		case rschema.SetAttribute:
			attrs[name] = schema.SetAttribute{MarkdownDescription: desc, ElementType: a.ElementType, Computed: true}
		default:
			resp.Diagnostics.AddError("Provider bug", fmt.Sprintf("project settings attribute %q has unsupported type %T", name, a))
		}
	}
	attrs["project_id"] = dataSourceProjectAttribute()
	resp.Schema = schema.Schema{
		MarkdownDescription: "Every setting of a project that `livekit_project_settings` knows, whether a " +
			"configuration manages it or not. Useful to see the current settings before deciding which to " +
			"manage, and to `check` a setting that no configuration pins.",
		Attributes: attrs,
	}
}

func (d *projectSettingsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.data = configureData(req.ProviderData, &resp.Diagnostics)
}

func (d *projectSettingsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var m projectSettingsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	id := dataSourceProjectID(m.ProjectID, d.data, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := d.data.client.GetProject(ctx, id)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read project settings", err.Error())
		return
	}
	m.fill(ctx, p, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
