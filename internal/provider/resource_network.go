package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ resource.Resource                   = (*networkResource)(nil)
	_ resource.ResourceWithConfigure      = (*networkResource)(nil)
	_ resource.ResourceWithIdentity       = (*networkResource)(nil)
	_ resource.ResourceWithImportState    = (*networkResource)(nil)
	_ resource.ResourceWithValidateConfig = (*networkResource)(nil)
)

var (
	networkManagementModes = stringOneOf{"UNMANAGED", "GATEWAY", "SWITCH"}
	networkDHCPModes       = stringOneOf{"SERVER", "RELAY"}
)

type networkResource struct {
	providerData *providerData
}

type networkResourceModel struct {
	ID                    types.String `tfsdk:"id"`
	SiteID                types.String `tfsdk:"site_id"`
	Management            types.String `tfsdk:"management"`
	Name                  types.String `tfsdk:"name"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	VLANID                types.Int64  `tfsdk:"vlan_id"`
	IsolationEnabled      types.Bool   `tfsdk:"isolation_enabled"`
	CellularBackupEnabled types.Bool   `tfsdk:"cellular_backup_enabled"`
	ZoneID                types.String `tfsdk:"zone_id"`
	DeviceID              types.String `tfsdk:"device_id"`
	InternetAccessEnabled types.Bool   `tfsdk:"internet_access_enabled"`
	MDNSForwardingEnabled types.Bool   `tfsdk:"mdns_forwarding_enabled"`
	DHCPGuarding          types.Object `tfsdk:"dhcp_guarding"`
	IPv4Configuration     types.Object `tfsdk:"ipv4_configuration"`
	Default               types.Bool   `tfsdk:"default"`
}

type networkDHCPGuardingModel struct {
	TrustedDHCPServerIPAddresses types.Set `tfsdk:"trusted_dhcp_server_ip_addresses"`
}

type networkIPv4DHCPConfigurationModel struct {
	Mode                         types.String `tfsdk:"mode"`
	StartIPAddress               types.String `tfsdk:"start_ip_address"`
	EndIPAddress                 types.String `tfsdk:"end_ip_address"`
	DHCPServerIPAddresses        types.Set    `tfsdk:"dhcp_server_ip_addresses"`
	LeaseTimeSeconds             types.Int64  `tfsdk:"lease_time_seconds"`
	DNSServerIPAddresses         types.Set    `tfsdk:"dns_server_ip_addresses"`
	PingConflictDetectionEnabled types.Bool   `tfsdk:"ping_conflict_detection_enabled"`
	GatewayIPAddressOverride     types.String `tfsdk:"gateway_ip_address_override"`
	DomainName                   types.String `tfsdk:"domain_name"`
}

type networkIPv4ConfigurationModel struct {
	AutoScaleEnabled        types.Bool   `tfsdk:"auto_scale_enabled"`
	HostIPAddress           types.String `tfsdk:"host_ip_address"`
	PrefixLength            types.Int64  `tfsdk:"prefix_length"`
	AdditionalHostIPSubnets types.Set    `tfsdk:"additional_host_ip_subnets"`
	DHCPConfiguration       types.Object `tfsdk:"dhcp_configuration"`
}

func networkDHCPGuardingAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"trusted_dhcp_server_ip_addresses": types.SetType{ElemType: types.StringType},
	}
}

func networkIPv4DHCPConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"mode":                            types.StringType,
		"start_ip_address":                types.StringType,
		"end_ip_address":                  types.StringType,
		"dhcp_server_ip_addresses":        types.SetType{ElemType: types.StringType},
		"lease_time_seconds":              types.Int64Type,
		"dns_server_ip_addresses":         types.SetType{ElemType: types.StringType},
		"ping_conflict_detection_enabled": types.BoolType,
		"gateway_ip_address_override":     types.StringType,
		"domain_name":                     types.StringType,
	}
}

func networkIPv4ConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"auto_scale_enabled":         types.BoolType,
		"host_ip_address":            types.StringType,
		"prefix_length":              types.Int64Type,
		"additional_host_ip_subnets": types.SetType{ElemType: types.StringType},
		"dhcp_configuration":         types.ObjectType{AttrTypes: networkIPv4DHCPConfigurationAttrTypes()},
	}
}

func NewNetworkResource() resource.Resource {
	return &networkResource{}
}

func (r *networkResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_network"
}

func (r *networkResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi network using the current integration API network model. Updates read the existing controller network before sending PUT so unmodelled controller settings (such as IPv6 configuration, outbound NAT configuration, and unmodelled DHCP options like NTP, PXE, option 43, TFTP, time offset, WPAD, and WINS) are preserved intact. Clearing a modelled optional attribute removes it on update; changing `management` or DHCP `mode` drops unmodelled settings that are invalid for the new mode.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the network. Changing the site replaces the network.",
			},
			"management": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{networkManagementModes},
				MarkdownDescription: "Network management mode. Supported values: `UNMANAGED`, `GATEWAY`, `SWITCH`.",
			},
			"name": schema.StringAttribute{
				Required:   true,
				Validators: []validator.String{stringNotEmpty{}},
			},
			"enabled": schema.BoolAttribute{
				Required: true,
			},
			"vlan_id": schema.Int64Attribute{
				Required:   true,
				Validators: []validator.Int64{int64Between{min: 1, max: 4094}},
			},
			"isolation_enabled": schema.BoolAttribute{
				Optional: true,
			},
			"cellular_backup_enabled": schema.BoolAttribute{
				Optional: true,
			},
			"zone_id": schema.StringAttribute{
				Optional: true,
			},
			"device_id": schema.StringAttribute{
				Optional: true,
			},
			"internet_access_enabled": schema.BoolAttribute{
				Optional: true,
			},
			"mdns_forwarding_enabled": schema.BoolAttribute{
				Optional: true,
			},
			"dhcp_guarding": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"trusted_dhcp_server_ip_addresses": schema.SetAttribute{
						Required:    true,
						ElementType: types.StringType,
					},
				},
			},
			"ipv4_configuration": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"auto_scale_enabled": schema.BoolAttribute{
						Required: true,
					},
					"host_ip_address": schema.StringAttribute{
						Required:   true,
						Validators: []validator.String{ipv4AddressValidator{}},
					},
					"prefix_length": schema.Int64Attribute{
						Required:   true,
						Validators: []validator.Int64{int64Between{min: 1, max: 32}},
					},
					"additional_host_ip_subnets": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
					"dhcp_configuration": schema.SingleNestedAttribute{
						Optional: true,
						Attributes: map[string]schema.Attribute{
							"mode": schema.StringAttribute{
								Required:   true,
								Validators: []validator.String{networkDHCPModes},
							},
							"start_ip_address": schema.StringAttribute{
								Optional:   true,
								Validators: []validator.String{ipv4AddressValidator{allowEmpty: true}},
							},
							"end_ip_address": schema.StringAttribute{
								Optional:   true,
								Validators: []validator.String{ipv4AddressValidator{allowEmpty: true}},
							},
							"dhcp_server_ip_addresses": schema.SetAttribute{
								Optional:    true,
								ElementType: types.StringType,
							},
							"lease_time_seconds": schema.Int64Attribute{
								Optional: true,
							},
							"dns_server_ip_addresses": schema.SetAttribute{
								Optional:    true,
								ElementType: types.StringType,
							},
							"ping_conflict_detection_enabled": schema.BoolAttribute{
								Optional: true,
							},
							"gateway_ip_address_override": schema.StringAttribute{
								Optional:   true,
								Validators: []validator.String{ipv4AddressValidator{allowEmpty: true}},
							},
							"domain_name": schema.StringAttribute{
								Optional: true,
							},
						},
					},
				},
			},
			"default": schema.BoolAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *networkResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = siteObjectIdentitySchema("Network UUID.")
}

func (r *networkResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *networkResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config networkResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateNetworkModel(ctx, config, &response.Diagnostics)
}

func (r *networkResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan networkResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateNetworkModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiNetwork := r.expandNetwork(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	created, err := r.providerData.client.CreateNetwork(ctx, plan.SiteID.ValueString(), apiNetwork)
	if err != nil {
		response.Diagnostics.AddError("Unable to create network", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, created)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), created.ID)
}

func (r *networkResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state networkResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	network, err := r.providerData.client.GetNetwork(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			response.State.RemoveResource(ctx)
			setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), state.ID.ValueString())
			return
		}
		response.Diagnostics.AddError("Unable to read network", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, network)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), network.ID)
}

func (r *networkResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan networkResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	var state networkResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateNetworkModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiNetwork := r.expandNetwork(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	updated, err := r.providerData.client.UpdateNetwork(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), apiNetwork)
	if err != nil {
		response.Diagnostics.AddError("Unable to update network", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, updated)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), updated.ID)
}

func (r *networkResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state networkResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteNetwork(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		response.Diagnostics.AddError("Unable to delete network", err.Error())
	}
}

func (r *networkResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	importCompositeID(ctx, request, response)
}

func (r *networkResource) expandNetwork(ctx context.Context, plan networkResourceModel, diags *diag.Diagnostics) client.Network {
	network := client.Network{
		Management: plan.Management.ValueString(),
		Name:       plan.Name.ValueString(),
		Enabled:    plan.Enabled.ValueBool(),
		VLANID:     plan.VLANID.ValueInt64(),
	}

	if !plan.DHCPGuarding.IsNull() && !plan.DHCPGuarding.IsUnknown() {
		var guarding networkDHCPGuardingModel
		diags.Append(plan.DHCPGuarding.As(ctx, &guarding, basetypes.ObjectAsOptions{})...)
		network.DHCPGuarding = &client.DHCPGuarding{
			TrustedDHCPServerIPAddresses: setToStrings(ctx, guarding.TrustedDHCPServerIPAddresses, "dhcp_guarding.trusted_dhcp_server_ip_addresses", diags),
		}
	}

	switch plan.Management.ValueString() {
	case "UNMANAGED":
		return network
	case "GATEWAY", "SWITCH":
		network.IsolationEnabled = boolPointerValue(plan.IsolationEnabled)
		network.CellularBackupEnabled = boolPointerValue(plan.CellularBackupEnabled)

		if !plan.IPv4Configuration.IsNull() && !plan.IPv4Configuration.IsUnknown() {
			var ipv4Configuration networkIPv4ConfigurationModel
			diags.Append(plan.IPv4Configuration.As(ctx, &ipv4Configuration, basetypes.ObjectAsOptions{})...)
			network.IPv4Configuration = expandNetworkIPv4Configuration(ctx, ipv4Configuration, diags)
		}

		if plan.Management.ValueString() == "GATEWAY" {
			network.InternetAccessEnabled = boolPointerValue(plan.InternetAccessEnabled)
			network.MDNSForwardingEnabled = boolPointerValue(plan.MDNSForwardingEnabled)
			network.ZoneID = stringPointerValue(plan.ZoneID)
		}

		if plan.Management.ValueString() == "SWITCH" {
			network.DeviceID = stringPointerValue(plan.DeviceID)
		}
	}

	return network
}

func expandNetworkIPv4Configuration(ctx context.Context, model networkIPv4ConfigurationModel, diags *diag.Diagnostics) *client.IPv4Configuration {
	configuration := &client.IPv4Configuration{
		AutoScaleEnabled:        model.AutoScaleEnabled.ValueBool(),
		HostIPAddress:           model.HostIPAddress.ValueString(),
		PrefixLength:            model.PrefixLength.ValueInt64(),
		AdditionalHostIPSubnets: setToStrings(ctx, model.AdditionalHostIPSubnets, "ipv4_configuration.additional_host_ip_subnets", diags),
	}

	if model.DHCPConfiguration.IsNull() || model.DHCPConfiguration.IsUnknown() {
		return configuration
	}

	var dhcpConfiguration networkIPv4DHCPConfigurationModel
	diags.Append(model.DHCPConfiguration.As(ctx, &dhcpConfiguration, basetypes.ObjectAsOptions{})...)

	configuration.DHCPConfiguration = &client.IPv4DHCPConfiguration{
		Mode:                         dhcpConfiguration.Mode.ValueString(),
		DHCPServerIPAddresses:        setToStrings(ctx, dhcpConfiguration.DHCPServerIPAddresses, "ipv4_configuration.dhcp_configuration.dhcp_server_ip_addresses", diags),
		DNSServerIPAddressesOverride: setToStrings(ctx, dhcpConfiguration.DNSServerIPAddresses, "ipv4_configuration.dhcp_configuration.dns_server_ip_addresses", diags),
		LeaseTimeSeconds:             int64PointerValue(dhcpConfiguration.LeaseTimeSeconds),
		PingConflictDetectionEnabled: boolPointerValue(dhcpConfiguration.PingConflictDetectionEnabled),
		GatewayIPAddressOverride:     stringPointerValue(dhcpConfiguration.GatewayIPAddressOverride),
		DomainName:                   stringPointerValue(dhcpConfiguration.DomainName),
	}

	if !dhcpConfiguration.StartIPAddress.IsNull() && !dhcpConfiguration.EndIPAddress.IsNull() {
		configuration.DHCPConfiguration.IPAddressRange = &client.IPAddressRange{
			Start: dhcpConfiguration.StartIPAddress.ValueString(),
			Stop:  dhcpConfiguration.EndIPAddress.ValueString(),
		}
	}

	return configuration
}

func validateNetworkModel(ctx context.Context, plan networkResourceModel, diags *diag.Diagnostics) {
	if isKnownValue(plan.Management) {
		switch plan.Management.ValueString() {
		case "UNMANAGED":
			validateNetworkUnmanaged(plan, diags)
		case "GATEWAY":
			validateNetworkGateway(plan, diags)
		case "SWITCH":
			validateNetworkSwitch(plan, diags)
		}
	}

	validateNetworkIPv4Configuration(ctx, plan.IPv4Configuration, path.Root("ipv4_configuration"), diags)
}

func validateNetworkUnmanaged(plan networkResourceModel, diags *diag.Diagnostics) {
	if isKnownValue(plan.IPv4Configuration) {
		diags.AddAttributeError(path.Root("ipv4_configuration"), "Invalid attribute for UNMANAGED network", "ipv4_configuration is not supported for UNMANAGED networks")
	}
	forbidden := []struct {
		name  string
		value attr.Value
	}{
		{"isolation_enabled", plan.IsolationEnabled},
		{"cellular_backup_enabled", plan.CellularBackupEnabled},
		{"zone_id", plan.ZoneID},
		{"device_id", plan.DeviceID},
		{"internet_access_enabled", plan.InternetAccessEnabled},
		{"mdns_forwarding_enabled", plan.MDNSForwardingEnabled},
	}
	for _, field := range forbidden {
		if isKnownValue(field.value) {
			diags.AddAttributeError(path.Root(field.name), "Invalid attribute for UNMANAGED network", fmt.Sprintf("%s must not be set for UNMANAGED networks", field.name))
		}
	}
}

func validateNetworkGateway(plan networkResourceModel, diags *diag.Diagnostics) {
	required := []struct {
		name  string
		value attr.Value
	}{
		{"ipv4_configuration", plan.IPv4Configuration},
		{"isolation_enabled", plan.IsolationEnabled},
		{"cellular_backup_enabled", plan.CellularBackupEnabled},
		{"internet_access_enabled", plan.InternetAccessEnabled},
		{"mdns_forwarding_enabled", plan.MDNSForwardingEnabled},
	}
	for _, field := range required {
		if field.value.IsNull() {
			diags.AddAttributeError(path.Root(field.name), "Missing required attribute", fmt.Sprintf("%s is required for GATEWAY networks", field.name))
		}
	}
	if isKnownValue(plan.DeviceID) {
		diags.AddAttributeError(path.Root("device_id"), "Invalid attribute for GATEWAY network", "device_id is only valid for SWITCH networks")
	}
}

func validateNetworkSwitch(plan networkResourceModel, diags *diag.Diagnostics) {
	required := []struct {
		name  string
		value attr.Value
	}{
		{"ipv4_configuration", plan.IPv4Configuration},
		{"isolation_enabled", plan.IsolationEnabled},
		{"cellular_backup_enabled", plan.CellularBackupEnabled},
		{"device_id", plan.DeviceID},
	}
	for _, field := range required {
		if field.value.IsNull() {
			diags.AddAttributeError(path.Root(field.name), "Missing required attribute", fmt.Sprintf("%s is required for SWITCH networks", field.name))
		}
	}
	forbidden := []struct {
		name  string
		value attr.Value
	}{
		{"zone_id", plan.ZoneID},
		{"internet_access_enabled", plan.InternetAccessEnabled},
		{"mdns_forwarding_enabled", plan.MDNSForwardingEnabled},
	}
	for _, field := range forbidden {
		if isKnownValue(field.value) {
			diags.AddAttributeError(path.Root(field.name), "Invalid attribute for SWITCH network", fmt.Sprintf("%s is only valid for GATEWAY networks", field.name))
		}
	}
}

func validateNetworkIPv4Configuration(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var ipv4Configuration networkIPv4ConfigurationModel
	if objDiags := value.As(ctx, &ipv4Configuration, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid IPv4 configuration", "unable to decode ipv4_configuration")
		return
	}

	validateNetworkDHCPConfiguration(ctx, ipv4Configuration.DHCPConfiguration, at.AtName("dhcp_configuration"), diags)
}

func validateNetworkDHCPConfiguration(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var dhcp networkIPv4DHCPConfigurationModel
	if objDiags := value.As(ctx, &dhcp, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid DHCP configuration", "unable to decode ipv4_configuration.dhcp_configuration")
		return
	}
	if !isKnownValue(dhcp.Mode) {
		return
	}

	switch dhcp.Mode.ValueString() {
	case "SERVER":
		if dhcp.StartIPAddress.IsNull() {
			diags.AddAttributeError(at.AtName("start_ip_address"), "Missing required attribute", "start_ip_address is required when dhcp_configuration.mode is SERVER")
		}
		if dhcp.EndIPAddress.IsNull() {
			diags.AddAttributeError(at.AtName("end_ip_address"), "Missing required attribute", "end_ip_address is required when dhcp_configuration.mode is SERVER")
		}
		if dhcp.LeaseTimeSeconds.IsNull() {
			diags.AddAttributeError(at.AtName("lease_time_seconds"), "Missing required attribute", "lease_time_seconds is required when dhcp_configuration.mode is SERVER")
		}
	case "RELAY":
		if dhcp.DHCPServerIPAddresses.IsNull() {
			diags.AddAttributeError(at.AtName("dhcp_server_ip_addresses"), "Missing required attribute", "dhcp_server_ip_addresses is required when dhcp_configuration.mode is RELAY")
		}
	}
}

// flattenNetworkDHCPGuarding preserves real trusted servers while discarding
// unused blank UI slots. Unlike the optional generic stringSetValue helper,
// the required child of a present guarding object must be a known set.
func flattenNetworkDHCPGuarding(ctx context.Context, guarding *client.DHCPGuarding) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if guarding == nil {
		return types.ObjectNull(networkDHCPGuardingAttrTypes()), diagnostics
	}
	seen := make(map[string]bool)
	elements := make([]attr.Value, 0, len(guarding.TrustedDHCPServerIPAddresses))
	for _, address := range guarding.TrustedDHCPServerIPAddresses {
		if address == "" || seen[address] {
			continue
		}
		seen[address] = true
		elements = append(elements, types.StringValue(address))
	}
	servers, setDiagnostics := types.SetValue(types.StringType, elements)
	diagnostics.Append(setDiagnostics...)
	if diagnostics.HasError() {
		return types.ObjectNull(networkDHCPGuardingAttrTypes()), diagnostics
	}
	value, objectDiagnostics := types.ObjectValueFrom(ctx, networkDHCPGuardingAttrTypes(), networkDHCPGuardingModel{
		TrustedDHCPServerIPAddresses: servers,
	})
	diagnostics.Append(objectDiagnostics...)
	return value, diagnostics
}

func (r *networkResource) writeState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, network *client.Network) {
	model, diagnostics := buildNetworkStateModel(ctx, siteID, network)
	diags.Append(diagnostics...)
	setStateIfNoError(ctx, state, diags, &model)
}

func buildNetworkStateModel(ctx context.Context, siteID types.String, network *client.Network) (networkResourceModel, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	dhcpGuarding, guardingDiagnostics := flattenNetworkDHCPGuarding(ctx, network.DHCPGuarding)
	diagnostics.Append(guardingDiagnostics...)
	if diagnostics.HasError() {
		return networkResourceModel{}, diagnostics
	}

	ipv4Configuration := types.ObjectNull(networkIPv4ConfigurationAttrTypes())
	if network.IPv4Configuration != nil {
		value, ipv4Diagnostics := flattenNetworkIPv4Configuration(ctx, network.IPv4Configuration)
		diagnostics.Append(ipv4Diagnostics...)
		ipv4Configuration = value
	}

	return networkResourceModel{
		ID:                    types.StringValue(network.ID),
		SiteID:                siteID,
		Management:            types.StringValue(network.Management),
		Name:                  types.StringValue(network.Name),
		Enabled:               types.BoolValue(network.Enabled),
		VLANID:                types.Int64Value(network.VLANID),
		IsolationEnabled:      nullableBool(network.IsolationEnabled),
		CellularBackupEnabled: nullableBool(network.CellularBackupEnabled),
		ZoneID:                nullableString(network.ZoneID),
		DeviceID:              nullableString(network.DeviceID),
		InternetAccessEnabled: nullableBool(network.InternetAccessEnabled),
		MDNSForwardingEnabled: nullableBool(network.MDNSForwardingEnabled),
		DHCPGuarding:          dhcpGuarding,
		IPv4Configuration:     ipv4Configuration,
		Default:               types.BoolValue(network.Default),
	}, diagnostics
}

func flattenNetworkIPv4Configuration(ctx context.Context, ipv4Configuration *client.IPv4Configuration) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics

	dhcpConfiguration := types.ObjectNull(networkIPv4DHCPConfigurationAttrTypes())
	if ipv4Configuration.DHCPConfiguration != nil {
		dnsServerIPAddresses, diagnosticsSet := stringSetValue(ctx, ipv4Configuration.DHCPConfiguration.DNSServerIPAddressesOverride)
		diagnostics.Append(diagnosticsSet...)
		dhcpServerIPAddresses, diagnosticsSet := stringSetValue(ctx, ipv4Configuration.DHCPConfiguration.DHCPServerIPAddresses)
		diagnostics.Append(diagnosticsSet...)

		dhcpModel := networkIPv4DHCPConfigurationModel{
			Mode:                         types.StringValue(ipv4Configuration.DHCPConfiguration.Mode),
			StartIPAddress:               types.StringNull(),
			EndIPAddress:                 types.StringNull(),
			DHCPServerIPAddresses:        dhcpServerIPAddresses,
			LeaseTimeSeconds:             nullableInt64(ipv4Configuration.DHCPConfiguration.LeaseTimeSeconds),
			DNSServerIPAddresses:         dnsServerIPAddresses,
			PingConflictDetectionEnabled: nullableBool(ipv4Configuration.DHCPConfiguration.PingConflictDetectionEnabled),
			GatewayIPAddressOverride:     nullableString(ipv4Configuration.DHCPConfiguration.GatewayIPAddressOverride),
			DomainName:                   nullableString(ipv4Configuration.DHCPConfiguration.DomainName),
		}

		if ipv4Configuration.DHCPConfiguration.IPAddressRange != nil {
			dhcpModel.StartIPAddress = types.StringValue(ipv4Configuration.DHCPConfiguration.IPAddressRange.Start)
			dhcpModel.EndIPAddress = types.StringValue(ipv4Configuration.DHCPConfiguration.IPAddressRange.Stop)
		}

		value, diagnosticsObject := types.ObjectValueFrom(ctx, networkIPv4DHCPConfigurationAttrTypes(), dhcpModel)
		diagnostics.Append(diagnosticsObject...)
		dhcpConfiguration = value
	}

	additionalHostSubnets, diagnosticsSet := stringSetValue(ctx, ipv4Configuration.AdditionalHostIPSubnets)
	diagnostics.Append(diagnosticsSet...)

	ipv4Model := networkIPv4ConfigurationModel{
		AutoScaleEnabled:        types.BoolValue(ipv4Configuration.AutoScaleEnabled),
		HostIPAddress:           types.StringValue(ipv4Configuration.HostIPAddress),
		PrefixLength:            types.Int64Value(ipv4Configuration.PrefixLength),
		AdditionalHostIPSubnets: additionalHostSubnets,
		DHCPConfiguration:       dhcpConfiguration,
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, networkIPv4ConfigurationAttrTypes(), ipv4Model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}
