// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSourceWithConfigure = (*sessionDataSource)(nil)

// sessionDataSource describes the session the provider acts with, never
// the token itself.
type sessionDataSource struct{ data *providerData }

func newSessionDataSource() datasource.DataSource { return &sessionDataSource{} }

type sessionModel struct {
	UserID        types.String `tfsdk:"user_id"`
	Email         types.String `tfsdk:"email"`
	Source        types.String `tfsdk:"source"`
	ExpiresAt     types.String `tfsdk:"expires_at"`
	ExpiresInDays types.Int64  `tfsdk:"expires_in_days"`
}

func (d *sessionDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_session"
}

func (d *sessionDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The LiveKit Cloud session the provider acts with: its user, where the token came " +
			"from and, when known, when it expires. Useful in a scheduled drift check, where a `check` block can " +
			"ask for a new session before the old one ends instead of failing with a `401`. Never exposes the token.",
		Attributes: map[string]schema.Attribute{
			"user_id": schema.StringAttribute{MarkdownDescription: "The ID of the user the session belongs to.", Computed: true},
			"email":   schema.StringAttribute{MarkdownDescription: "The email of the user the session belongs to.", Computed: true},
			"source": schema.StringAttribute{
				MarkdownDescription: "Where the token came from: `session_token` (the provider argument), " +
					"`LIVEKIT_SESSION_TOKEN`, or `cli_config` (the LiveKit CLI configuration).",
				Computed: true,
			},
			"expires_at": schema.StringAttribute{
				MarkdownDescription: "When the session expires, as an RFC 3339 timestamp. Null when it is unknown: " +
					"for a token from `session_token` or `LIVEKIT_SESSION_TOKEN`, set the provider's `session_expiry`.",
				Computed: true,
			},
			"expires_in_days": schema.Int64Attribute{
				MarkdownDescription: "Whole days left until `expires_at`, `0` in the last day. Null when the expiry is unknown.",
				Computed:            true,
			},
		},
	}
}

func (d *sessionDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.data = configureData(req.ProviderData, &resp.Diagnostics)
}

func (d *sessionDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	me, err := d.data.client.CurrentUser(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the session's user", err.Error())
		return
	}
	m := sessionModel{
		UserID:        types.StringValue(me.ID),
		Email:         types.StringValue(me.Email),
		Source:        types.StringValue(d.data.sessionSource),
		ExpiresAt:     types.StringNull(),
		ExpiresInDays: types.Int64Null(),
	}
	if exp := d.data.sessionExpiry; !exp.IsZero() {
		m.ExpiresAt = types.StringValue(exp.UTC().Format(time.RFC3339))
		m.ExpiresInDays = types.Int64Value(max(0, int64(time.Until(exp)/(24*time.Hour))))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &m)...)
}
