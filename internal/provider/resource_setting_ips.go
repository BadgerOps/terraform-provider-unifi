package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

const ipsSettingKey = "ips"

// ipsModes are the values of `ips_mode`: off, detect and alert only, detect
// and block, and blocking in inline mode.
var ipsModes = []string{"disabled", "ids", "ips", "ipsInline"}

var (
	_ resource.Resource                   = (*ipsSettingResource)(nil)
	_ resource.ResourceWithConfigure      = (*ipsSettingResource)(nil)
	_ resource.ResourceWithImportState    = (*ipsSettingResource)(nil)
	_ resource.ResourceWithValidateConfig = (*ipsSettingResource)(nil)
)

type ipsSettingResource struct{ providerData *providerData }

type ipsSettingModel struct {
	ID         types.String `tfsdk:"id"`
	SiteID     types.String `tfsdk:"site_id"`
	Mode       types.String `tfsdk:"mode"`
	NetworkIDs types.Set    `tfsdk:"network_ids"`
	Categories types.Set    `tfsdk:"categories"`
}

func NewIPSSettingResource() resource.Resource { return &ipsSettingResource{} }

func (r *ipsSettingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_setting_ips"
}

func (r *ipsSettingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := siteSettingIDAttributes()
	attributes["mode"] = schema.StringAttribute{Required: true, MarkdownDescription: "`disabled`, `ids` (detect and alert only), `ips` (detect and block) or `ipsInline` (block in inline mode)."}
	attributes["network_ids"] = schema.SetAttribute{ElementType: types.StringType, Optional: true, Computed: true, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()}, MarkdownDescription: "Integration network UUIDs (`unifi_network.id`) whose traffic the IPS inspects. Keeps the controller's value when not set."}
	attributes["categories"] = schema.SetAttribute{ElementType: types.StringType, Optional: true, Computed: true, PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()}, MarkdownDescription: "Threat categories to detect, as the controller names them (for example `botcc`, `emerging-malware`). Keeps the controller's value when not set."}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a site's intrusion detection and prevention, the legacy local Network API setting `ips`: the mode, the networks it covers and the threat categories. DNS and content filtering, ad blocking, the honeypot and the controller's token keep the values set in the UI and never reach Terraform state. Suppressed signatures are managed by `unifi_setting_ips_suppression`. The setting exists once per site: the resource takes over the existing document, or creates it on a site that has never saved it, and changes only the configured fields. Each write sends the document back whole, to preserve the fields it doesn't model. Import with `<site_id>`. Destroying the resource only removes it from Terraform state.",
		Attributes:          attributes,
	}
}

func (r *ipsSettingResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config ipsSettingModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Mode.IsNull() && !config.Mode.IsUnknown() && !slices.Contains(ipsModes, config.Mode.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("mode"), "Invalid mode", fmt.Sprintf("mode must be one of %s; got %q.", strings.Join(ipsModes, ", "), config.Mode.ValueString()))
	}
}

func (r *ipsSettingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.providerData = configureResource(req, resp)
}

func (r *ipsSettingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *ipsSettingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *ipsSettingResource) apply(ctx context.Context, planned tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics) {
	var plan ipsSettingModel
	diags.Append(planned.Get(ctx, &plan)...)
	if diags.HasError() {
		return
	}
	siteID := plan.SiteID.ValueString()
	legacyIDs, err := r.providerData.client.LegacyNetworkIDs(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to read networks", err.Error())
		return
	}
	fields := map[string]any{"ips_mode": plan.Mode.ValueString()}
	if !plan.NetworkIDs.IsNull() && !plan.NetworkIDs.IsUnknown() {
		enabled := []string{}
		for _, id := range setToStrings(ctx, plan.NetworkIDs, "network_ids", diags) {
			legacyID, ok := legacyIDs[id]
			if !ok {
				diags.AddAttributeError(path.Root("network_ids"), "Unknown network", fmt.Sprintf("No network with ID %q in site %s.", id, siteID))
				continue
			}
			enabled = append(enabled, legacyID)
		}
		slices.Sort(enabled)
		fields["enabled_networks"] = enabled
	}
	if !plan.Categories.IsNull() && !plan.Categories.IsUnknown() {
		categories := append([]string{}, setToStrings(ctx, plan.Categories, "categories", diags)...)
		slices.Sort(categories)
		fields["enabled_categories"] = categories
	}
	if diags.HasError() {
		return
	}
	setting := updateSiteSetting(ctx, r.providerData, siteID, ipsSettingKey, fields, diags)
	if setting == nil {
		return
	}
	model := flattenIPSSetting(ctx, plan.SiteID, setting, legacyIDs, diags)
	setStateIfNoError(ctx, state, diags, &model)
}

func (r *ipsSettingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ipsSettingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	setting := readSiteSetting(ctx, r.providerData, state.SiteID.ValueString(), ipsSettingKey, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if setting == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	legacyIDs, err := r.providerData.client.LegacyNetworkIDs(ctx, state.SiteID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read networks", err.Error())
		return
	}
	model := flattenIPSSetting(ctx, state.SiteID, setting, legacyIDs, &resp.Diagnostics)
	setStateIfNoError(ctx, &resp.State, &resp.Diagnostics, &model)
}

// Delete leaves the IPS as it is: the setting can't be removed, and turning
// protection off on destroy would be a surprising downgrade.
func (r *ipsSettingResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *ipsSettingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importSiteSetting(ctx, req, resp)
}

func decodeSettingStrings(setting client.SiteSetting, field string, diags *diag.Diagnostics) []string {
	values := []string{}
	if _, err := setting.Decode(field, &values); err != nil {
		diags.AddError("Unexpected setting value", err.Error())
	}
	if values == nil {
		values = []string{}
	}
	return values
}

func flattenIPSSetting(ctx context.Context, siteID types.String, setting client.SiteSetting, legacyIDs map[string]string, diags *diag.Diagnostics) ipsSettingModel {
	integrationIDs := make(map[string]string, len(legacyIDs))
	for integrationID, legacyID := range legacyIDs {
		integrationIDs[legacyID] = integrationID
	}
	networks := []string{}
	for _, legacyID := range decodeSettingStrings(setting, "enabled_networks", diags) {
		integrationID, ok := integrationIDs[legacyID]
		if !ok {
			diags.AddAttributeError(path.Root("network_ids"), "Network without an integration ID", fmt.Sprintf("The IPS covers legacy network %s, which has no integration network ID.", legacyID))
			continue
		}
		networks = append(networks, integrationID)
	}
	networkSet, d := types.SetValueFrom(ctx, types.StringType, networks)
	diags.Append(d...)
	categorySet, d := types.SetValueFrom(ctx, types.StringType, decodeSettingStrings(setting, "enabled_categories", diags))
	diags.Append(d...)
	return ipsSettingModel{
		ID:         siteID,
		SiteID:     siteID,
		Mode:       types.StringValue(decodeSettingString(setting, "ips_mode", diags)),
		NetworkIDs: networkSet,
		Categories: categorySet,
	}
}
