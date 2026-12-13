package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

const backupSettingKey = "super_mgmt"

var (
	_ resource.Resource                   = (*backupSettingResource)(nil)
	_ resource.ResourceWithConfigure      = (*backupSettingResource)(nil)
	_ resource.ResourceWithImportState    = (*backupSettingResource)(nil)
	_ resource.ResourceWithValidateConfig = (*backupSettingResource)(nil)
)

type backupSettingResource struct{ providerData *providerData }

type backupSettingModel struct {
	ID            types.String `tfsdk:"id"`
	SiteID        types.String `tfsdk:"site_id"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	Schedule      types.String `tfsdk:"schedule"`
	MaxFiles      types.Int64  `tfsdk:"max_files"`
	RetentionDays types.Int64  `tfsdk:"retention_days"`
	CloudEnabled  types.Bool   `tfsdk:"cloud_enabled"`
}

func NewBackupSettingResource() resource.Resource { return &backupSettingResource{} }

func (r *backupSettingResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_setting_backup"
}

func optionalComputedInt64(description string) schema.Int64Attribute {
	return schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, MarkdownDescription: description + " Keeps the controller's value when not set."}
}

func (r *backupSettingResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := siteSettingIDAttributes()
	attributes["enabled"] = schema.BoolAttribute{Required: true, MarkdownDescription: "Automatic backups of the Network application."}
	attributes["schedule"] = schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, MarkdownDescription: "When to back up, as five cron fields (minute hour day-of-month month day-of-week) in the console's backup time zone, for example `0 3 * * *` for daily at 03:00. Keeps the controller's value when not set."}
	attributes["max_files"] = optionalComputedInt64("How many automatic backups to keep.")
	attributes["retention_days"] = optionalComputedInt64("How many days of statistics the backups include.")
	attributes["cloud_enabled"] = optionalComputedBool("Also store the backups in the UniFi cloud, so they survive the loss of the console.")
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage the automatic backups of the Network application, part of the legacy local Network API setting `super_mgmt`. The other console settings in that document (data retention, analytics, inform host) keep the values set in the UI. The setting exists once: the resource takes over the existing document, or creates it on a console that has never saved it, and changes only the configured fields. Each write sends the document back whole, to preserve the fields it doesn't model. Import with `<site_id>`. Destroying the resource only removes it from Terraform state and leaves backups as they are.",
		Attributes:          attributes,
	}
}

func (r *backupSettingResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config backupSettingModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !config.Schedule.IsNull() && !config.Schedule.IsUnknown() && len(strings.Fields(config.Schedule.ValueString())) != 5 {
		resp.Diagnostics.AddAttributeError(path.Root("schedule"), "Invalid schedule", fmt.Sprintf("schedule needs five cron fields (minute hour day-of-month month day-of-week); got %q.", config.Schedule.ValueString()))
	}
	for name, value := range map[string]types.Int64{"max_files": config.MaxFiles, "retention_days": config.RetentionDays} {
		if !value.IsNull() && !value.IsUnknown() && value.ValueInt64() < 1 {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Invalid value", fmt.Sprintf("%s must be at least 1; got %d.", name, value.ValueInt64()))
		}
	}
}

func (r *backupSettingResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.providerData = configureResource(req, resp)
}

func (r *backupSettingResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *backupSettingResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, &resp.State, &resp.Diagnostics)
}

func (r *backupSettingResource) apply(ctx context.Context, planned tfsdk.Plan, state *tfsdk.State, diags *diag.Diagnostics) {
	var plan backupSettingModel
	diags.Append(planned.Get(ctx, &plan)...)
	if diags.HasError() {
		return
	}
	fields := map[string]any{"autobackup_enabled": plan.Enabled.ValueBool()}
	if !plan.Schedule.IsNull() && !plan.Schedule.IsUnknown() {
		fields["autobackup_cron_expr"] = plan.Schedule.ValueString()
	}
	if !plan.MaxFiles.IsNull() && !plan.MaxFiles.IsUnknown() {
		fields["autobackup_max_files"] = plan.MaxFiles.ValueInt64()
	}
	if !plan.RetentionDays.IsNull() && !plan.RetentionDays.IsUnknown() {
		fields["autobackup_days"] = plan.RetentionDays.ValueInt64()
	}
	setKnownBool(fields, "backup_to_cloud_enabled", plan.CloudEnabled)
	setting := updateSiteSetting(ctx, r.providerData, plan.SiteID.ValueString(), backupSettingKey, fields, diags)
	if setting == nil {
		return
	}
	model := flattenBackupSetting(plan.SiteID, setting, diags)
	setStateIfNoError(ctx, state, diags, &model)
}

func (r *backupSettingResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state backupSettingModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	setting := readSiteSetting(ctx, r.providerData, state.SiteID.ValueString(), backupSettingKey, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	if setting == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	model := flattenBackupSetting(state.SiteID, setting, &resp.Diagnostics)
	setStateIfNoError(ctx, &resp.State, &resp.Diagnostics, &model)
}

// Delete leaves backups as they are: the setting can't be removed, and
// switching backups off on destroy would be a surprising loss.
func (r *backupSettingResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func (r *backupSettingResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importSiteSetting(ctx, req, resp)
}

func decodeSettingInt64(setting client.SiteSetting, field string, diags *diag.Diagnostics) types.Int64 {
	var value int64
	found, err := setting.Decode(field, &value)
	if err != nil {
		diags.AddError("Unexpected setting value", err.Error())
		return types.Int64Null()
	}
	if !found {
		return types.Int64Null()
	}
	return types.Int64Value(value)
}

func flattenBackupSetting(siteID types.String, setting client.SiteSetting, diags *diag.Diagnostics) backupSettingModel {
	return backupSettingModel{
		ID:            siteID,
		SiteID:        siteID,
		Enabled:       decodeSettingBool(setting, "autobackup_enabled", diags),
		Schedule:      types.StringValue(decodeSettingString(setting, "autobackup_cron_expr", diags)),
		MaxFiles:      decodeSettingInt64(setting, "autobackup_max_files", diags),
		RetentionDays: decodeSettingInt64(setting, "autobackup_days", diags),
		CloudEnabled:  decodeSettingBool(setting, "backup_to_cloud_enabled", diags),
	}
}
