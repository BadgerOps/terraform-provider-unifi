package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

const gatewaySettingKey = "usg"

var (
	_ resource.Resource                = (*gatewaySettingResource)(nil)
	_ resource.ResourceWithConfigure   = (*gatewaySettingResource)(nil)
	_ resource.ResourceWithImportState = (*gatewaySettingResource)(nil)
)

type gatewaySettingResource struct{ providerData *providerData }

type gatewaySettingModel struct {
	ID                types.String `tfsdk:"id"`
	SiteID            types.String `tfsdk:"site_id"`
	UPnPEnabled       types.Bool   `tfsdk:"upnp_enabled"`
	UPnPNATPMPEnabled types.Bool   `tfsdk:"upnp_nat_pmp_enabled"`
	UPnPSecureMode    types.Bool   `tfsdk:"upnp_secure_mode"`
	SendRedirects     types.Bool   `tfsdk:"send_redirects"`
	ReceiveRedirects  types.Bool   `tfsdk:"receive_redirects"`
	SYNCookies        types.Bool   `tfsdk:"syn_cookies"`
	BroadcastPing     types.Bool   `tfsdk:"broadcast_ping"`
}

// gatewaySettingFields maps each attribute to its field in the `usg` document.
var gatewaySettingFields = []struct {
	attribute, field, description string
	value                         func(*gatewaySettingModel) *types.Bool
}{
	{"upnp_enabled", "upnp_enabled", "UPnP on the gateway: lets clients open inbound port forwards themselves.", func(m *gatewaySettingModel) *types.Bool { return &m.UPnPEnabled }},
	{"upnp_nat_pmp_enabled", "upnp_nat_pmp_enabled", "NAT-PMP alongside UPnP.", func(m *gatewaySettingModel) *types.Bool { return &m.UPnPNATPMPEnabled }},
	{"upnp_secure_mode", "upnp_secure_mode", "UPnP secure mode: a client may only forward ports to its own address.", func(m *gatewaySettingModel) *types.Bool { return &m.UPnPSecureMode }},
	{"send_redirects", "send_redirects", "Send ICMP redirects to clients.", func(m *gatewaySettingModel) *types.Bool { return &m.SendRedirects }},
	{"receive_redirects", "receive_redirects", "Accept ICMP redirects.", func(m *gatewaySettingModel) *types.Bool { return &m.ReceiveRedirects }},
	{"syn_cookies", "syn_cookies", "SYN cookies against SYN floods.", func(m *gatewaySettingModel) *types.Bool { return &m.SYNCookies }},
	{"broadcast_ping", "broadcast_ping", "Answer pings to broadcast addresses.", func(m *gatewaySettingModel) *types.Bool { return &m.BroadcastPing }},
}

func NewGatewaySettingResource() resource.Resource { return &gatewaySettingResource{} }

func (r *gatewaySettingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_setting_gateway"
}

func (r *gatewaySettingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := siteSettingIDAttributes()
	for _, f := range gatewaySettingFields {
		attributes[f.attribute] = optionalComputedBool(f.description)
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage the security toggles of a site's gateway settings, the legacy local Network API setting `usg`: UPnP and NAT-PMP, ICMP redirects, SYN cookies and broadcast ping. The other gateway settings (connection timeouts, helper modules, MSS clamping, DNS verification) keep the values set in the UI. The setting exists once per site: the resource takes over the existing document, or creates it on a site that has never saved it, and changes only the configured fields. Each write sends the document back whole, to preserve the fields it doesn't model, so a field that was absent can become empty but never absent again. Import with `<site_id>`. Destroying the resource only removes it from Terraform state.",
		Attributes:          attributes,
	}
}

func (r *gatewaySettingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.providerData = configureResource(req, resp)
}

func (r *gatewaySettingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *gatewaySettingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *gatewaySettingResource) apply(ctx context.Context, planned tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics) {
	var plan gatewaySettingModel
	diags.Append(planned.Get(ctx, &plan)...)
	if diags.HasError() {
		return
	}
	fields := map[string]any{}
	for _, f := range gatewaySettingFields {
		setKnownBool(fields, f.field, *f.value(&plan))
	}
	setting := updateSiteSetting(ctx, r.providerData, plan.SiteID.ValueString(), gatewaySettingKey, fields, diags)
	if setting == nil {
		return
	}
	model := flattenGatewaySetting(plan.SiteID, setting, diags)
	setStateIfNoError(ctx, state, diags, &model)
}

func (r *gatewaySettingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state gatewaySettingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	setting := readSiteSetting(ctx, r.providerData, state.SiteID.ValueString(), gatewaySettingKey, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if setting == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	model := flattenGatewaySetting(state.SiteID, setting, &resp.Diagnostics)
	setStateIfNoError(ctx, &resp.State, &resp.Diagnostics, &model)
}

// Delete leaves the gateway settings as they are: the setting can't be removed.
func (r *gatewaySettingResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *gatewaySettingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importSiteSetting(ctx, req, resp)
}

func flattenGatewaySetting(siteID types.String, setting client.SiteSetting, diags *diag.Diagnostics) gatewaySettingModel {
	model := gatewaySettingModel{ID: siteID, SiteID: siteID}
	for _, f := range gatewaySettingFields {
		*f.value(&model) = decodeSettingBool(setting, f.field, diags)
	}
	return model
}
