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

const switchSettingKey = "global_switch"

var (
	_ resource.Resource                = (*switchSettingResource)(nil)
	_ resource.ResourceWithConfigure   = (*switchSettingResource)(nil)
	_ resource.ResourceWithImportState = (*switchSettingResource)(nil)
)

type switchSettingResource struct{ providerData *providerData }

type switchSettingModel struct {
	ID                  types.String `tfsdk:"id"`
	SiteID              types.String `tfsdk:"site_id"`
	DHCPSnoopingEnabled types.Bool   `tfsdk:"dhcp_snooping_enabled"`
}

func NewSwitchSettingResource() resource.Resource { return &switchSettingResource{} }

func (r *switchSettingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_setting_switch"
}

func (r *switchSettingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := siteSettingIDAttributes()
	attributes["dhcp_snooping_enabled"] = schema.BoolAttribute{Required: true, MarkdownDescription: "DHCP snooping on the site's UniFi switches: they drop DHCP offers that don't come from a trusted port, so a rogue DHCP server can't hand out addresses."}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a site's global switching settings, the legacy local Network API setting `global_switch`. Only DHCP snooping is modelled; the other switching settings (STP, jumbo frames, flow control, 802.1X) keep the values set in the UI. The setting exists once per site: the resource takes over the existing document, or creates it on a site that has never saved it. Each write sends the document back whole, to preserve the fields it doesn't model, so a field that was absent can become empty but never absent again. Import with `<site_id>`. Destroying the resource only removes it from Terraform state.",
		Attributes:          attributes,
	}
}

func (r *switchSettingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.providerData = configureResource(req, resp)
}

func (r *switchSettingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *switchSettingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *switchSettingResource) apply(ctx context.Context, planned tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics) {
	var plan switchSettingModel
	diags.Append(planned.Get(ctx, &plan)...)
	if diags.HasError() {
		return
	}
	fields := map[string]any{"dhcp_snoop": plan.DHCPSnoopingEnabled.ValueBool()}
	setting := updateSiteSetting(ctx, r.providerData, plan.SiteID.ValueString(), switchSettingKey, fields, diags)
	if setting == nil {
		return
	}
	model := flattenSwitchSetting(plan.SiteID, setting, diags)
	setStateIfNoError(ctx, state, diags, &model)
}

func (r *switchSettingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state switchSettingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	setting := readSiteSetting(ctx, r.providerData, state.SiteID.ValueString(), switchSettingKey, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if setting == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	model := flattenSwitchSetting(state.SiteID, setting, &resp.Diagnostics)
	setStateIfNoError(ctx, &resp.State, &resp.Diagnostics, &model)
}

// Delete leaves the switching settings as they are: the setting can't be removed.
func (r *switchSettingResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *switchSettingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importSiteSetting(ctx, req, resp)
}

func flattenSwitchSetting(siteID types.String, setting client.SiteSetting, diags *diag.Diagnostics) switchSettingModel {
	return switchSettingModel{ID: siteID, SiteID: siteID, DHCPSnoopingEnabled: decodeSettingBool(setting, "dhcp_snoop", diags)}
}
