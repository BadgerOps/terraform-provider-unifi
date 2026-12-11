package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ resource.Resource                   = (*aclRuleResource)(nil)
	_ resource.ResourceWithConfigure      = (*aclRuleResource)(nil)
	_ resource.ResourceWithImportState    = (*aclRuleResource)(nil)
	_ resource.ResourceWithValidateConfig = (*aclRuleResource)(nil)
)

var (
	aclRuleTypes      = stringOneOf{"IPV4", "MAC"}
	aclRuleActions    = stringOneOf{"ALLOW", "BLOCK"}
	aclRuleProtocols  = stringSetOneOf{"TCP", "UDP"}
	aclIPFilterTypes  = stringOneOf{"IP_ADDRESSES_OR_SUBNETS", "NETWORKS", "PORTS"}
	aclMACFilterTypes = stringOneOf{"MAC_ADDRESSES"}
)

type aclRuleResource struct {
	providerData *providerData
}

type aclRuleResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	SiteID               types.String `tfsdk:"site_id"`
	Type                 types.String `tfsdk:"type"`
	Enabled              types.Bool   `tfsdk:"enabled"`
	Name                 types.String `tfsdk:"name"`
	Description          types.String `tfsdk:"description"`
	Action               types.String `tfsdk:"action"`
	EnforcingDeviceIDs   types.Set    `tfsdk:"enforcing_device_ids"`
	ProtocolFilter       types.Set    `tfsdk:"protocol_filter"`
	NetworkIDFilter      types.String `tfsdk:"network_id_filter"`
	SourceIPFilter       types.Object `tfsdk:"source_ip_filter"`
	DestinationIPFilter  types.Object `tfsdk:"destination_ip_filter"`
	SourceMACFilter      types.Object `tfsdk:"source_mac_filter"`
	DestinationMACFilter types.Object `tfsdk:"destination_mac_filter"`
	Index                types.Int64  `tfsdk:"index"`
}

type aclIPFilterModel struct {
	Type                 types.String `tfsdk:"type"`
	IPAddressesOrSubnets types.Set    `tfsdk:"ip_addresses_or_subnets"`
	NetworkIDs           types.Set    `tfsdk:"network_ids"`
	Ports                types.Set    `tfsdk:"ports"`
}

type aclMACFilterModel struct {
	Type         types.String `tfsdk:"type"`
	MacAddresses types.Set    `tfsdk:"mac_addresses"`
	PrefixLength types.Int64  `tfsdk:"prefix_length"`
}

func aclIPFilterAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":                    types.StringType,
		"ip_addresses_or_subnets": types.SetType{ElemType: types.StringType},
		"network_ids":             types.SetType{ElemType: types.StringType},
		"ports":                   types.SetType{ElemType: types.Int64Type},
	}
}

func aclMACFilterAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":          types.StringType,
		"mac_addresses": types.SetType{ElemType: types.StringType},
		"prefix_length": types.Int64Type,
	}
}

func NewACLRuleResource() resource.Resource {
	return &aclRuleResource{}
}

func (r *aclRuleResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_acl_rule"
}

func (r *aclRuleResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi ACL rule. The active nested filter blocks depend on `type`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
			},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the ACL rule. Changing the site replaces the ACL rule.",
			},
			"type": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{aclRuleTypes},
				MarkdownDescription: "ACL rule type. Supported values: `IPV4`, `MAC`.",
			},
			"enabled": schema.BoolAttribute{
				Required: true,
			},
			"name": schema.StringAttribute{
				Required:   true,
				Validators: []validator.String{stringNotEmpty{}},
			},
			"description": schema.StringAttribute{
				Optional: true,
			},
			"action": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{aclRuleActions},
				MarkdownDescription: "ACL rule action. Supported values: `ALLOW`, `BLOCK`.",
			},
			"enforcing_device_ids": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Optional list of switch-capable device IDs where the ACL rule is enforced. When omitted, the rule applies to all compatible switches.",
			},
			"protocol_filter": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				Validators:          []validator.Set{aclRuleProtocols},
				MarkdownDescription: "Optional protocol filter for `IPV4` ACL rules. Supported values: `TCP`, `UDP`.",
			},
			"network_id_filter": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Required for `MAC` ACL rules. The network ID to which the rule applies.",
			},
			"source_ip_filter": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:   true,
						Validators: []validator.String{aclIPFilterTypes},
					},
					"ip_addresses_or_subnets": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
					"network_ids": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
					"ports": schema.SetAttribute{
						Optional:    true,
						ElementType: types.Int64Type,
					},
				},
			},
			"destination_ip_filter": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:   true,
						Validators: []validator.String{aclIPFilterTypes},
					},
					"ip_addresses_or_subnets": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
					"network_ids": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
					"ports": schema.SetAttribute{
						Optional:    true,
						ElementType: types.Int64Type,
					},
				},
			},
			"source_mac_filter": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:   true,
						Validators: []validator.String{aclMACFilterTypes},
					},
					"mac_addresses": schema.SetAttribute{
						Required:    true,
						ElementType: types.StringType,
					},
					"prefix_length": schema.Int64Attribute{
						Optional: true,
					},
				},
			},
			"destination_mac_filter": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:   true,
						Validators: []validator.String{aclMACFilterTypes},
					},
					"mac_addresses": schema.SetAttribute{
						Required:    true,
						ElementType: types.StringType,
					},
					"prefix_length": schema.Int64Attribute{
						Optional: true,
					},
				},
			},
			"index": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Controller-assigned ACL rule ordering index.",
			},
		},
	}
}

func (r *aclRuleResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *aclRuleResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config aclRuleResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateACLRuleModel(ctx, config, &response.Diagnostics)
}

func (r *aclRuleResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan aclRuleResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateACLRuleModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiRule := r.expandACLRule(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	created, err := r.providerData.client.CreateACLRule(ctx, plan.SiteID.ValueString(), apiRule)
	if err != nil {
		response.Diagnostics.AddError("Unable to create ACL rule", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, created)
}

func (r *aclRuleResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state aclRuleResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	aclRule, err := r.providerData.client.GetACLRule(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.AddError("Unable to read ACL rule", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, aclRule)
}

func (r *aclRuleResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan aclRuleResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	var state aclRuleResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateACLRuleModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiRule := r.expandACLRule(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	updated, err := r.providerData.client.UpdateACLRule(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), apiRule)
	if err != nil {
		response.Diagnostics.AddError("Unable to update ACL rule", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, updated)
}

func (r *aclRuleResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state aclRuleResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteACLRule(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		response.Diagnostics.AddError("Unable to delete ACL rule", err.Error())
	}
}

func (r *aclRuleResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	importCompositeID(ctx, request, response)
}

func (r *aclRuleResource) expandACLRule(ctx context.Context, plan aclRuleResourceModel, diags *diag.Diagnostics) client.ACLRule {
	rule := client.ACLRule{
		Type:        plan.Type.ValueString(),
		Enabled:     plan.Enabled.ValueBool(),
		Name:        plan.Name.ValueString(),
		Description: stringPointerValue(plan.Description),
		Action:      plan.Action.ValueString(),
	}

	deviceIDs := setToStrings(ctx, plan.EnforcingDeviceIDs, "enforcing_device_ids", diags)
	if len(deviceIDs) > 0 {
		rule.EnforcingDeviceFilter = &client.ACLRuleDeviceFilter{
			Type:      "DEVICES",
			DeviceIDs: deviceIDs,
		}
	}

	switch plan.Type.ValueString() {
	case "IPV4":
		rule.ProtocolFilter = setToStrings(ctx, plan.ProtocolFilter, "protocol_filter", diags)
		rule.SourceFilter = expandACLIPFilter(ctx, plan.SourceIPFilter, "source_ip_filter", diags)
		rule.DestinationFilter = expandACLIPFilter(ctx, plan.DestinationIPFilter, "destination_ip_filter", diags)
	case "MAC":
		rule.NetworkIDFilter = stringPointerValue(plan.NetworkIDFilter)
		rule.SourceFilter = expandACLMACFilter(ctx, plan.SourceMACFilter, "source_mac_filter", diags)
		rule.DestinationFilter = expandACLMACFilter(ctx, plan.DestinationMACFilter, "destination_mac_filter", diags)
	}

	return rule
}

func validateACLRuleModel(ctx context.Context, plan aclRuleResourceModel, diags *diag.Diagnostics) {
	if isKnownValue(plan.Action) {
		if action := plan.Action.ValueString(); action != "ALLOW" && action != "BLOCK" {
			diags.AddAttributeError(path.Root("action"), "Invalid ACL rule action", "action must be one of ALLOW or BLOCK")
		}
	}

	if !isKnownValue(plan.Type) {
		return
	}

	switch plan.Type.ValueString() {
	case "IPV4":
		validateACLIPv4Rule(ctx, plan, diags)
	case "MAC":
		validateACLMACRule(ctx, plan, diags)
	default:
		diags.AddAttributeError(path.Root("type"), "Invalid ACL rule type", "type must be one of IPV4 or MAC")
	}
}

func validateACLIPv4Rule(ctx context.Context, plan aclRuleResourceModel, diags *diag.Diagnostics) {
	if isKnownValue(plan.NetworkIDFilter) {
		diags.AddAttributeError(path.Root("network_id_filter"), "Invalid attribute for IPV4 ACL rule", "network_id_filter is only valid for MAC ACL rules")
	}
	if isKnownValue(plan.SourceMACFilter) {
		diags.AddAttributeError(path.Root("source_mac_filter"), "Invalid attribute for IPV4 ACL rule", "source_mac_filter is only valid for MAC ACL rules")
	}
	if isKnownValue(plan.DestinationMACFilter) {
		diags.AddAttributeError(path.Root("destination_mac_filter"), "Invalid attribute for IPV4 ACL rule", "destination_mac_filter is only valid for MAC ACL rules")
	}

	validateACLProtocolFilter(plan.ProtocolFilter, path.Root("protocol_filter"), diags)
	validateACLIPFilterObject(ctx, plan.SourceIPFilter, path.Root("source_ip_filter"), diags)
	validateACLIPFilterObject(ctx, plan.DestinationIPFilter, path.Root("destination_ip_filter"), diags)
}

func validateACLMACRule(ctx context.Context, plan aclRuleResourceModel, diags *diag.Diagnostics) {
	if isKnownValue(plan.ProtocolFilter) {
		diags.AddAttributeError(path.Root("protocol_filter"), "Invalid attribute for MAC ACL rule", "protocol_filter is only valid for IPV4 ACL rules")
	}
	if isKnownValue(plan.SourceIPFilter) {
		diags.AddAttributeError(path.Root("source_ip_filter"), "Invalid attribute for MAC ACL rule", "source_ip_filter is only valid for IPV4 ACL rules")
	}
	if isKnownValue(plan.DestinationIPFilter) {
		diags.AddAttributeError(path.Root("destination_ip_filter"), "Invalid attribute for MAC ACL rule", "destination_ip_filter is only valid for IPV4 ACL rules")
	}
	if plan.NetworkIDFilter.IsNull() || (isKnownValue(plan.NetworkIDFilter) && plan.NetworkIDFilter.ValueString() == "") {
		diags.AddAttributeError(path.Root("network_id_filter"), "Missing required attribute", "network_id_filter is required when type is MAC")
	}

	validateACLMACFilterObject(ctx, plan.SourceMACFilter, path.Root("source_mac_filter"), diags)
	validateACLMACFilterObject(ctx, plan.DestinationMACFilter, path.Root("destination_mac_filter"), diags)
}

func validateACLProtocolFilter(value types.Set, at path.Path, diags *diag.Diagnostics) {
	for _, protocol := range knownStringSetValues(value) {
		if protocol != "TCP" && protocol != "UDP" {
			diags.AddAttributeError(at, "Invalid ACL protocol filter", fmt.Sprintf("protocol_filter values must be TCP or UDP; got %q", protocol))
		}
	}
}

func validateACLIPFilterObject(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var model aclIPFilterModel
	if objDiags := value.As(ctx, &model, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid ACL IP filter", fmt.Sprintf("unable to decode %s", at.String()))
		return
	}
	if !isKnownValue(model.Type) {
		return
	}

	switch model.Type.ValueString() {
	case "IP_ADDRESSES_OR_SUBNETS":
		validateACLSetRequired(model.IPAddressesOrSubnets, at.AtName("ip_addresses_or_subnets"), "IP_ADDRESSES_OR_SUBNETS", diags)
		validateACLSetForbidden(model.NetworkIDs, at.AtName("network_ids"), "IP_ADDRESSES_OR_SUBNETS", diags)
	case "NETWORKS":
		validateACLSetRequired(model.NetworkIDs, at.AtName("network_ids"), "NETWORKS", diags)
		validateACLSetForbidden(model.IPAddressesOrSubnets, at.AtName("ip_addresses_or_subnets"), "NETWORKS", diags)
	case "PORTS":
		validateACLSetRequired(model.Ports, at.AtName("ports"), "PORTS", diags)
		validateACLSetForbidden(model.IPAddressesOrSubnets, at.AtName("ip_addresses_or_subnets"), "PORTS", diags)
		validateACLSetForbidden(model.NetworkIDs, at.AtName("network_ids"), "PORTS", diags)
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid ACL IP filter type", fmt.Sprintf("%s.type must be one of IP_ADDRESSES_OR_SUBNETS, NETWORKS, or PORTS", at.String()))
	}
}

func validateACLSetRequired(value types.Set, at path.Path, filterType string, diags *diag.Diagnostics) {
	if value.IsUnknown() {
		return
	}
	if value.IsNull() || len(value.Elements()) == 0 {
		diags.AddAttributeError(at, "Missing required attribute", fmt.Sprintf("%s is required when type is %s", at.String(), filterType))
	}
}

func validateACLSetForbidden(value types.Set, at path.Path, filterType string, diags *diag.Diagnostics) {
	if isKnownValue(value) && len(value.Elements()) > 0 {
		diags.AddAttributeError(at, "Invalid attribute for ACL filter type", fmt.Sprintf("%s is not valid when type is %s", at.String(), filterType))
	}
}

func validateACLMACFilterObject(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var model aclMACFilterModel
	if objDiags := value.As(ctx, &model, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid ACL MAC filter", fmt.Sprintf("unable to decode %s", at.String()))
		return
	}

	if isKnownValue(model.Type) && model.Type.ValueString() != "MAC_ADDRESSES" {
		diags.AddAttributeError(at.AtName("type"), "Invalid ACL MAC filter type", fmt.Sprintf("%s.type must be MAC_ADDRESSES", at.String()))
	}
	if !model.MacAddresses.IsUnknown() && (model.MacAddresses.IsNull() || len(model.MacAddresses.Elements()) == 0) {
		diags.AddAttributeError(at.AtName("mac_addresses"), "Missing required attribute", fmt.Sprintf("%s.mac_addresses must contain at least one value", at.String()))
	}
}

func expandACLIPFilter(ctx context.Context, value types.Object, path string, diags *diag.Diagnostics) *client.ACLRuleEndpointFilter {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var model aclIPFilterModel
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}

	return &client.ACLRuleEndpointFilter{
		Type:                 model.Type.ValueString(),
		IPAddressesOrSubnets: setToStrings(ctx, model.IPAddressesOrSubnets, path+".ip_addresses_or_subnets", diags),
		NetworkIDs:           setToStrings(ctx, model.NetworkIDs, path+".network_ids", diags),
		PortFilter:           setToInt64s(ctx, model.Ports, path+".ports", diags),
	}
}

func expandACLMACFilter(ctx context.Context, value types.Object, path string, diags *diag.Diagnostics) *client.ACLRuleEndpointFilter {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var model aclMACFilterModel
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return nil
	}

	return &client.ACLRuleEndpointFilter{
		Type:         model.Type.ValueString(),
		MacAddresses: setToStrings(ctx, model.MacAddresses, path+".mac_addresses", diags),
		PrefixLength: int64PointerValue(model.PrefixLength),
	}
}

func (r *aclRuleResource) writeState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, aclRule *client.ACLRule) {
	model, diagnostics := buildACLRuleStateModel(ctx, siteID, aclRule)
	diags.Append(diagnostics...)
	if diags.HasError() {
		return
	}

	diags.Append(state.Set(ctx, &model)...)
}

func buildACLRuleStateModel(ctx context.Context, siteID types.String, aclRule *client.ACLRule) (aclRuleDataSourceModel, diag.Diagnostics) {
	enforcingDeviceIDs := types.SetNull(types.StringType)
	if aclRule.EnforcingDeviceFilter != nil {
		var diagnostics diag.Diagnostics
		enforcingDeviceIDs, diagnostics = stringSetValue(ctx, aclRule.EnforcingDeviceFilter.DeviceIDs)
		if diagnostics.HasError() {
			return aclRuleDataSourceModel{}, diagnostics
		}
	}

	protocolFilter := types.SetNull(types.StringType)
	if len(aclRule.ProtocolFilter) > 0 {
		var diagnostics diag.Diagnostics
		protocolFilter, diagnostics = stringSetValue(ctx, aclRule.ProtocolFilter)
		if diagnostics.HasError() {
			return aclRuleDataSourceModel{}, diagnostics
		}
	}

	sourceIPFilter, diagnostics := flattenACLIPFilter(ctx, aclRule.Type, aclRule.SourceFilter)
	if diagnostics.HasError() {
		return aclRuleDataSourceModel{}, diagnostics
	}
	destinationIPFilter, diagnostics := flattenACLIPFilter(ctx, aclRule.Type, aclRule.DestinationFilter)
	if diagnostics.HasError() {
		return aclRuleDataSourceModel{}, diagnostics
	}
	sourceMACFilter, diagnostics := flattenACLMACFilter(ctx, aclRule.Type, aclRule.SourceFilter)
	if diagnostics.HasError() {
		return aclRuleDataSourceModel{}, diagnostics
	}
	destinationMACFilter, diagnostics := flattenACLMACFilter(ctx, aclRule.Type, aclRule.DestinationFilter)
	if diagnostics.HasError() {
		return aclRuleDataSourceModel{}, diagnostics
	}

	model := aclRuleDataSourceModel{
		ID:                   types.StringValue(aclRule.ID),
		SiteID:               siteID,
		Type:                 types.StringValue(aclRule.Type),
		Enabled:              types.BoolValue(aclRule.Enabled),
		Name:                 types.StringValue(aclRule.Name),
		Description:          nullableString(aclRule.Description),
		Action:               types.StringValue(aclRule.Action),
		EnforcingDeviceIDs:   enforcingDeviceIDs,
		ProtocolFilter:       protocolFilter,
		NetworkIDFilter:      nullableString(aclRule.NetworkIDFilter),
		SourceIPFilter:       sourceIPFilter,
		DestinationIPFilter:  destinationIPFilter,
		SourceMACFilter:      sourceMACFilter,
		DestinationMACFilter: destinationMACFilter,
		Index:                types.Int64Value(aclRule.Index),
	}

	return model, nil
}

func flattenACLIPFilter(ctx context.Context, ruleType string, filter *client.ACLRuleEndpointFilter) (types.Object, diag.Diagnostics) {
	if ruleType != "IPV4" || filter == nil {
		return types.ObjectNull(aclIPFilterAttrTypes()), nil
	}

	subnets, diagnostics := stringSetValue(ctx, filter.IPAddressesOrSubnets)
	if diagnostics.HasError() {
		return types.ObjectNull(aclIPFilterAttrTypes()), diagnostics
	}
	networkIDs, diagnosticsSet := stringSetValue(ctx, filter.NetworkIDs)
	diagnostics.Append(diagnosticsSet...)
	ports, diagnosticsSet := int64SetValue(ctx, filter.PortFilter)
	diagnostics.Append(diagnosticsSet...)

	model := aclIPFilterModel{
		Type:                 types.StringValue(filter.Type),
		IPAddressesOrSubnets: subnets,
		NetworkIDs:           networkIDs,
		Ports:                ports,
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, aclIPFilterAttrTypes(), model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}

func flattenACLMACFilter(ctx context.Context, ruleType string, filter *client.ACLRuleEndpointFilter) (types.Object, diag.Diagnostics) {
	if ruleType != "MAC" || filter == nil {
		return types.ObjectNull(aclMACFilterAttrTypes()), nil
	}

	macAddresses, diagnostics := stringSetValue(ctx, filter.MacAddresses)
	if diagnostics.HasError() {
		return types.ObjectNull(aclMACFilterAttrTypes()), diagnostics
	}

	model := aclMACFilterModel{
		Type:         types.StringValue(filter.Type),
		MacAddresses: macAddresses,
		PrefixLength: nullableInt64(filter.PrefixLength),
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, aclMACFilterAttrTypes(), model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}
