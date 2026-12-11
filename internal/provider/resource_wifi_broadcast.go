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
	_ resource.Resource                   = (*wifiBroadcastResource)(nil)
	_ resource.ResourceWithConfigure      = (*wifiBroadcastResource)(nil)
	_ resource.ResourceWithImportState    = (*wifiBroadcastResource)(nil)
	_ resource.ResourceWithValidateConfig = (*wifiBroadcastResource)(nil)
)

var (
	wifiBroadcastTypes   = stringOneOf{"STANDARD", "IOT_OPTIMIZED"}
	wifiNetworkTypes     = stringOneOf{"NATIVE", "SPECIFIC"}
	wifiSecurityTypes    = stringOneOf{"OPEN", "WPA2_PERSONAL", "WPA3_PERSONAL", "WPA2_WPA3_PERSONAL", "WPA2_ENTERPRISE", "WPA2_WPA3_ENTERPRISE", "WPA3_ENTERPRISE"}
	wifiEncryptionModes  = stringOneOf{"ENHANCED_OPEN", "ENHANCED_OPEN_WITH_TRANSITION"}
	wifiPMFModes         = stringOneOf{"OPTIONAL", "REQUIRED"}
	wifiNASIDTypes       = stringOneOf{"DERIVED", "USER_DEFINED"}
	wifiNASIDSources     = stringOneOf{"DEVICE_MAC_ADDRESS", "DEVICE_NAME", "SITE_NAME", "BSSID"}
	wifiMACAuthFormats   = stringOneOf{"UPPERCASE_NOT_SEPARATED", "UPPERCASE_DASH_SEPARATED", "UPPERCASE_COLON_SEPARATED", "LOWERCASE_NOT_SEPARATED", "LOWERCASE_COLON_SEPARATED", "LOWERCASE_DASH_SEPARATED"}
	wifiSecurityModes    = stringOneOf{"DEFAULT", "HIGH_SECURITY_192_BIT"}
	wifiDeviceFilterType = stringOneOf{"DEVICE_TAGS"}
	wifiDNSAssistModes   = stringOneOf{"AUTO", "MANUAL"}
)

type wifiBroadcastResource struct {
	providerData *providerData
}

type wifiBroadcastResourceModel struct {
	ID                                  types.String `tfsdk:"id"`
	SiteID                              types.String `tfsdk:"site_id"`
	Type                                types.String `tfsdk:"type"`
	Name                                types.String `tfsdk:"name"`
	Enabled                             types.Bool   `tfsdk:"enabled"`
	Network                             types.Object `tfsdk:"network"`
	SecurityConfiguration               types.Object `tfsdk:"security_configuration"`
	ClientIsolationEnabled              types.Bool   `tfsdk:"client_isolation_enabled"`
	HideName                            types.Bool   `tfsdk:"hide_name"`
	UAPSDEnabled                        types.Bool   `tfsdk:"uapsd_enabled"`
	MulticastToUnicastConversionEnabled types.Bool   `tfsdk:"multicast_to_unicast_conversion_enabled"`
	BroadcastingFrequenciesGHz          types.Set    `tfsdk:"broadcasting_frequencies_ghz"`
	BroadcastingDeviceFilter            types.Object `tfsdk:"broadcasting_device_filter"`
	AdvertiseDeviceName                 types.Bool   `tfsdk:"advertise_device_name"`
	ARPProxyEnabled                     types.Bool   `tfsdk:"arp_proxy_enabled"`
	BandSteeringEnabled                 types.Bool   `tfsdk:"band_steering_enabled"`
	BSSTransitionEnabled                types.Bool   `tfsdk:"bss_transition_enabled"`
	Channel2GLockedTo6                  types.Bool   `tfsdk:"channel_2g_locked_to_6"`
	DTIMPeriod2GLockedTo3               types.Bool   `tfsdk:"dtim_period_2g_locked_to_3"`
	DNSAssistanceConfiguration          types.Object `tfsdk:"dns_assistance_configuration"`
}

type wifiNetworkModel struct {
	Type      types.String `tfsdk:"type"`
	NetworkID types.String `tfsdk:"network_id"`
}

type wifiSAEConfigurationModel struct {
	AnticloggingThresholdSeconds types.Int64 `tfsdk:"anticlogging_threshold_seconds"`
	SyncTimeSeconds              types.Int64 `tfsdk:"sync_time_seconds"`
}

type wifiNASIDConfigurationModel struct {
	Type   types.String `tfsdk:"type"`
	Source types.String `tfsdk:"source"`
	Value  types.String `tfsdk:"value"`
}

type wifiRadiusMACAuthenticationConfigurationModel struct {
	MACAddressFormat types.String `tfsdk:"mac_address_format"`
}

type wifiRadiusConfigurationModel struct {
	ProfileID                      types.String `tfsdk:"profile_id"`
	NASID                          types.Object `tfsdk:"nas_id"`
	MACAuthenticationConfiguration types.Object `tfsdk:"mac_authentication_configuration"`
}

type wifiPresharedKeyModel struct {
	Passphrase types.String `tfsdk:"passphrase"`
	Network    types.Object `tfsdk:"network"`
}

type wifiSecurityConfigurationModel struct {
	Type                      types.String `tfsdk:"type"`
	Passphrase                types.String `tfsdk:"passphrase"`
	Encryption                types.String `tfsdk:"encryption"`
	PMFMode                   types.String `tfsdk:"pmf_mode"`
	FastRoamingEnabled        types.Bool   `tfsdk:"fast_roaming_enabled"`
	GroupRekeyIntervalSeconds types.Int64  `tfsdk:"group_rekey_interval_seconds"`
	WPA3FastRoamingEnabled    types.Bool   `tfsdk:"wpa3_fast_roaming_enabled"`
	SAEConfiguration          types.Object `tfsdk:"sae_configuration"`
	RadiusConfiguration       types.Object `tfsdk:"radius_configuration"`
	CoAEnabled                types.Bool   `tfsdk:"coa_enabled"`
	SecurityMode              types.String `tfsdk:"security_mode"`
	PresharedKeys             types.List   `tfsdk:"preshared_keys"`
}

type wifiDNSAssistanceConfigurationModel struct {
	Mode    types.String `tfsdk:"mode"`
	Servers types.List   `tfsdk:"servers"`
}

type wifiBroadcastingDeviceFilterModel struct {
	Type         types.String `tfsdk:"type"`
	DeviceTagIDs types.Set    `tfsdk:"device_tag_ids"`
}

func wifiNetworkAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":       types.StringType,
		"network_id": types.StringType,
	}
}

func wifiSAEConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"anticlogging_threshold_seconds": types.Int64Type,
		"sync_time_seconds":              types.Int64Type,
	}
}

func wifiNASIDConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":   types.StringType,
		"source": types.StringType,
		"value":  types.StringType,
	}
}

func wifiRadiusMACAuthenticationConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{"mac_address_format": types.StringType}
}

func wifiRadiusConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"profile_id":                       types.StringType,
		"nas_id":                           types.ObjectType{AttrTypes: wifiNASIDConfigurationAttrTypes()},
		"mac_authentication_configuration": types.ObjectType{AttrTypes: wifiRadiusMACAuthenticationConfigurationAttrTypes()},
	}
}

func wifiPresharedKeyAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"passphrase": types.StringType,
		"network":    types.ObjectType{AttrTypes: wifiNetworkAttrTypes()},
	}
}

func wifiSecurityConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":                         types.StringType,
		"passphrase":                   types.StringType,
		"encryption":                   types.StringType,
		"pmf_mode":                     types.StringType,
		"fast_roaming_enabled":         types.BoolType,
		"group_rekey_interval_seconds": types.Int64Type,
		"wpa3_fast_roaming_enabled":    types.BoolType,
		"sae_configuration":            types.ObjectType{AttrTypes: wifiSAEConfigurationAttrTypes()},
		"radius_configuration":         types.ObjectType{AttrTypes: wifiRadiusConfigurationAttrTypes()},
		"coa_enabled":                  types.BoolType,
		"security_mode":                types.StringType,
		"preshared_keys":               types.ListType{ElemType: types.ObjectType{AttrTypes: wifiPresharedKeyAttrTypes()}},
	}
}

func wifiDNSAssistanceConfigurationAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"mode":    types.StringType,
		"servers": types.ListType{ElemType: types.StringType},
	}
}

func wifiBroadcastingDeviceFilterAttrTypes() map[string]attr.Type {
	return map[string]attr.Type{
		"type":           types.StringType,
		"device_tag_ids": types.SetType{ElemType: types.StringType},
	}
}

func NewWifiBroadcastResource() resource.Resource {
	return &wifiBroadcastResource{}
}

func (r *wifiBroadcastResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_wifi_broadcast"
}

func (r *wifiBroadcastResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi WiFi broadcast. Enterprise security references an existing RADIUS profile; `unifi_radius_profile` is a data source because the UniFi Integration API exposes RADIUS profiles as supporting/read-only resources. WPA2 PPSK and Enterprise authentication are separate security modes and must not be assumed to coexist on one broadcast. UniFi responses may omit PPSK passphrases; known state secrets are preserved during refresh, while imported PPSK broadcasts require the passphrases to be supplied in configuration.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the WiFi broadcast. Changing the site replaces the WiFi broadcast.",
			},
			"type": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{wifiBroadcastTypes},
				MarkdownDescription: "Broadcast type. Supported values: `STANDARD`, `IOT_OPTIMIZED`.",
			},
			"name": schema.StringAttribute{
				Required:   true,
				Validators: []validator.String{stringNotEmpty{}},
			},
			"enabled": schema.BoolAttribute{
				Required: true,
			},
			"network": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Network this broadcast is bound to. Required unless `security_configuration.preshared_keys` is set, which the controller forbids combining with a broadcast-level network because each preshared key carries its own.",
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						Validators:          []validator.String{wifiNetworkTypes},
						MarkdownDescription: "WiFi network binding. Supported values: `NATIVE`, `SPECIFIC`.",
					},
					"network_id": schema.StringAttribute{
						Optional: true,
					},
				},
			},
			"security_configuration": schema.SingleNestedAttribute{
				Required: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						Validators:          []validator.String{wifiSecurityTypes},
						MarkdownDescription: "Security mode. Supported values: `OPEN`, `WPA2_PERSONAL`, `WPA3_PERSONAL`, `WPA2_WPA3_PERSONAL`, `WPA2_ENTERPRISE`, `WPA2_WPA3_ENTERPRISE`, `WPA3_ENTERPRISE`.",
					},
					"passphrase": schema.StringAttribute{
						Optional:  true,
						Sensitive: true,
					},
					"encryption": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{wifiEncryptionModes},
						MarkdownDescription: "Open security encryption mode. Supported values for `OPEN` security: `ENHANCED_OPEN`, `ENHANCED_OPEN_WITH_TRANSITION`. Leave unset for plain open WiFi.",
					},
					"pmf_mode": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{wifiPMFModes},
						MarkdownDescription: "Protected Management Frames mode. Supported values: `OPTIONAL`, `REQUIRED`. Required for `WPA2_WPA3_PERSONAL` and `WPA2_WPA3_ENTERPRISE`. Setting it for `OPEN` security or for an `IOT_OPTIMIZED` broadcast is deprecated and will be rejected from v0.6.0. `IOT_OPTIMIZED` broadcasts only support `OPEN`, `WPA2_PERSONAL`, and `WPA2_ENTERPRISE`, so mixed/WPA3 modes that need PMF are rejected at plan time.",
					},
					"fast_roaming_enabled": schema.BoolAttribute{
						Optional:            true,
						MarkdownDescription: "Fast roaming enabled flag. Recent controllers reject a `STANDARD` broadcast that uses WPA security without this set, reporting `WPA security combined with standard WiFi requires fast roaming setting`. Setting it for `OPEN` security or for an `IOT_OPTIMIZED` broadcast is deprecated and will be rejected from v0.6.0.",
					},
					"group_rekey_interval_seconds": schema.Int64Attribute{
						Optional:            true,
						MarkdownDescription: "Group rekey interval in seconds. Disabled when omitted. Setting it for `OPEN` security or for an `IOT_OPTIMIZED` broadcast is deprecated and will be rejected from v0.6.0.",
					},
					"wpa3_fast_roaming_enabled": schema.BoolAttribute{
						Optional:            true,
						MarkdownDescription: "WPA3 fast roaming enabled flag. Used by `WPA2_WPA3_PERSONAL` and `WPA2_WPA3_ENTERPRISE`. Setting it for `OPEN`, `WPA2_PERSONAL` or `WPA3_PERSONAL` security is deprecated and will be rejected from v0.6.0.",
					},
					"sae_configuration": schema.SingleNestedAttribute{
						Optional:            true,
						MarkdownDescription: "WPA3 SAE settings. Required for `WPA3_PERSONAL` and `WPA2_WPA3_PERSONAL`. Setting it for `OPEN` or `WPA2_PERSONAL` security is deprecated and will be rejected from v0.6.0.",
						Attributes: map[string]schema.Attribute{
							"anticlogging_threshold_seconds": schema.Int64Attribute{
								Required: true,
							},
							"sync_time_seconds": schema.Int64Attribute{
								Required: true,
							},
						},
					},
					"radius_configuration": schema.SingleNestedAttribute{
						Optional: true,
						Attributes: map[string]schema.Attribute{
							"profile_id": schema.StringAttribute{Required: true, Validators: []validator.String{stringNotEmpty{}}},
							"nas_id": schema.SingleNestedAttribute{
								Required: true,
								Attributes: map[string]schema.Attribute{
									"type":   schema.StringAttribute{Required: true, Validators: []validator.String{wifiNASIDTypes}},
									"source": schema.StringAttribute{Optional: true, Validators: []validator.String{wifiNASIDSources}},
									"value":  schema.StringAttribute{Optional: true},
								},
							},
							"mac_authentication_configuration": schema.SingleNestedAttribute{
								Optional: true,
								Attributes: map[string]schema.Attribute{
									"mac_address_format": schema.StringAttribute{Required: true, Validators: []validator.String{wifiMACAuthFormats}},
								},
							},
						},
					},
					"coa_enabled": schema.BoolAttribute{Optional: true},
					"security_mode": schema.StringAttribute{
						Optional:            true,
						Validators:          []validator.String{wifiSecurityModes},
						MarkdownDescription: "WPA3 Enterprise security mode. Supported values: `DEFAULT`, `HIGH_SECURITY_192_BIT`.",
					},
					"preshared_keys": schema.ListNestedAttribute{
						Optional: true,
						NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
							"passphrase": schema.StringAttribute{Required: true, Sensitive: true},
							"network": schema.SingleNestedAttribute{
								Required: true,
								Attributes: map[string]schema.Attribute{
									"type":       schema.StringAttribute{Required: true, Validators: []validator.String{wifiNetworkTypes}},
									"network_id": schema.StringAttribute{Optional: true},
								},
							},
						}},
					},
				},
			},
			"client_isolation_enabled": schema.BoolAttribute{
				Required: true,
			},
			"hide_name": schema.BoolAttribute{
				Required: true,
			},
			"uapsd_enabled": schema.BoolAttribute{
				Required: true,
			},
			"multicast_to_unicast_conversion_enabled": schema.BoolAttribute{
				Required: true,
			},
			"broadcasting_frequencies_ghz": schema.SetAttribute{
				Optional:    true,
				ElementType: types.Float64Type,
				MarkdownDescription: "Radio bands to broadcast on, in GHz. Supported values: `2.4`, `5`, `6`. " +
					"Values are matched to those bands with a small tolerance so float64 representations of `2.4` " +
					"from the controller and from configuration do not cause perpetual no-op plans.",
				PlanModifiers: []planmodifier.Set{
					wifiFrequenciesSuppressDrift(),
				},
			},
			"broadcasting_device_filter": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						Validators:          []validator.String{wifiDeviceFilterType},
						MarkdownDescription: "Broadcasting device filter type. Current supported value: `DEVICE_TAGS`.",
					},
					"device_tag_ids": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
				},
			},
			"advertise_device_name": schema.BoolAttribute{
				Optional: true,
			},
			"arp_proxy_enabled": schema.BoolAttribute{
				Optional: true,
			},
			"band_steering_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Band steering enabled flag. Controllers often default this to `false` when omitted; marked Computed so refresh and import keep that API value instead of drifting back to null.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"bss_transition_enabled": schema.BoolAttribute{
				Optional: true,
			},
			"channel_2g_locked_to_6": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Locks the 2.4 GHz radio channel to 6 on all broadcasting devices. Requires UniFi Network `10.6` or newer; older controllers do not report this field.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"dtim_period_2g_locked_to_3": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Locks the DTIM period to 3 for the 2.4 GHz radio. Requires UniFi Network `10.6` or newer; older controllers do not report this field.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"dns_assistance_configuration": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "DNS assistance configuration for `STANDARD` WiFi broadcasts. Supported modes: `AUTO`, `MANUAL`.",
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						Required:   true,
						Validators: []validator.String{wifiDNSAssistModes},
					},
					"servers": schema.ListAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
				},
			},
		},
	}
}

func (r *wifiBroadcastResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *wifiBroadcastResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config wifiBroadcastResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	for _, deprecation := range wifiBroadcastDeprecations(ctx, config) {
		response.Diagnostics.AddAttributeWarning(
			path.Root("security_configuration").AtName(deprecation.Field),
			"Deprecated WiFi security attribute",
			deprecation.Detail,
		)
	}

	validateWifiBroadcastModel(ctx, config, &response.Diagnostics)
}

func (r *wifiBroadcastResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan wifiBroadcastResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateWifiBroadcastModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiBroadcast := r.expandWifiBroadcast(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	created, err := r.providerData.client.CreateWifiBroadcast(ctx, plan.SiteID.ValueString(), apiBroadcast)
	if err != nil {
		response.Diagnostics.AddError("Unable to create WiFi broadcast", err.Error())
		return
	}
	preserveWifiSecuritySecrets(ctx, created.SecurityConfiguration, plan.SecurityConfiguration, &response.Diagnostics)

	r.writeStateFromPlan(ctx, &response.State, &response.Diagnostics, plan, created)
}

func (r *wifiBroadcastResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state wifiBroadcastResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	broadcast, err := r.providerData.client.GetWifiBroadcast(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.AddError("Unable to read WiFi broadcast", err.Error())
		return
	}
	preserveWifiSecuritySecrets(ctx, broadcast.SecurityConfiguration, state.SecurityConfiguration, &response.Diagnostics)

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, broadcast)
}

func (r *wifiBroadcastResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan wifiBroadcastResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	var state wifiBroadcastResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateWifiBroadcastModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiBroadcast := r.expandWifiBroadcast(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	updated, err := r.providerData.client.UpdateWifiBroadcast(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), apiBroadcast)
	if err != nil {
		response.Diagnostics.AddError("Unable to update WiFi broadcast", err.Error())
		return
	}
	preserveWifiSecuritySecrets(ctx, updated.SecurityConfiguration, plan.SecurityConfiguration, &response.Diagnostics)

	r.writeStateFromPlan(ctx, &response.State, &response.Diagnostics, plan, updated)
}

func (r *wifiBroadcastResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state wifiBroadcastResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteWifiBroadcast(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		response.Diagnostics.AddError("Unable to delete WiFi broadcast", err.Error())
	}
}

func (r *wifiBroadcastResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	importCompositeID(ctx, request, response)
}

func (r *wifiBroadcastResource) expandWifiBroadcast(ctx context.Context, plan wifiBroadcastResourceModel, diags *diag.Diagnostics) client.WifiBroadcast {
	broadcast := client.WifiBroadcast{
		Type:                                plan.Type.ValueString(),
		Name:                                plan.Name.ValueString(),
		Enabled:                             plan.Enabled.ValueBool(),
		ClientIsolationEnabled:              plan.ClientIsolationEnabled.ValueBool(),
		HideName:                            plan.HideName.ValueBool(),
		UAPSDEnabled:                        plan.UAPSDEnabled.ValueBool(),
		MulticastToUnicastConversionEnabled: plan.MulticastToUnicastConversionEnabled.ValueBool(),
		BroadcastingFrequenciesGHz:          canonicalizeWifiFrequencies(setToFloat64s(ctx, plan.BroadcastingFrequenciesGHz, "broadcasting_frequencies_ghz", diags)),
		AdvertiseDeviceName:                 boolPointerValue(plan.AdvertiseDeviceName),
		ARPProxyEnabled:                     boolPointerValue(plan.ARPProxyEnabled),
		BandSteeringEnabled:                 boolPointerValue(plan.BandSteeringEnabled),
		BSSTransitionEnabled:                boolPointerValue(plan.BSSTransitionEnabled),
		Channel2GLockedTo6:                  boolPointerValue(plan.Channel2GLockedTo6),
		DTIMPeriod2GLockedTo3:               boolPointerValue(plan.DTIMPeriod2GLockedTo3),
	}

	if !plan.Network.IsNull() && !plan.Network.IsUnknown() {
		var network wifiNetworkModel
		diags.Append(plan.Network.As(ctx, &network, basetypes.ObjectAsOptions{})...)
		broadcast.Network = &client.WifiNetworkReference{
			Type:      network.Type.ValueString(),
			NetworkID: network.NetworkID.ValueString(),
		}
	}

	var security wifiSecurityConfigurationModel
	diags.Append(plan.SecurityConfiguration.As(ctx, &security, basetypes.ObjectAsOptions{})...)
	broadcast.SecurityConfiguration = expandWifiSecurityConfiguration(ctx, security, diags)

	if !plan.BroadcastingDeviceFilter.IsNull() && !plan.BroadcastingDeviceFilter.IsUnknown() {
		var deviceFilter wifiBroadcastingDeviceFilterModel
		diags.Append(plan.BroadcastingDeviceFilter.As(ctx, &deviceFilter, basetypes.ObjectAsOptions{})...)
		broadcast.BroadcastingDeviceFilter = &client.WifiBroadcastingDeviceFilter{
			Type:         deviceFilter.Type.ValueString(),
			DeviceTagIDs: setToStrings(ctx, deviceFilter.DeviceTagIDs, "broadcasting_device_filter.device_tag_ids", diags),
		}
	}

	if !plan.DNSAssistanceConfiguration.IsNull() && !plan.DNSAssistanceConfiguration.IsUnknown() {
		var dnsAssistance wifiDNSAssistanceConfigurationModel
		diags.Append(plan.DNSAssistanceConfiguration.As(ctx, &dnsAssistance, basetypes.ObjectAsOptions{})...)
		configuration := &client.WifiDNSAssistanceConfiguration{
			Mode: dnsAssistance.Mode.ValueString(),
		}
		if !dnsAssistance.Servers.IsNull() && !dnsAssistance.Servers.IsUnknown() {
			servers := listToStrings(ctx, dnsAssistance.Servers, "dns_assistance_configuration.servers", diags)
			configuration.Servers = &servers
		}
		broadcast.DNSAssistanceConfiguration = configuration
	}

	return broadcast
}

func expandWifiSecurityConfiguration(ctx context.Context, model wifiSecurityConfigurationModel, diags *diag.Diagnostics) *client.WifiSecurityConfiguration {
	configuration := &client.WifiSecurityConfiguration{
		Type: model.Type.ValueString(),
	}

	switch configuration.Type {
	case "OPEN":
		configuration.Encryption = stringPointerValue(model.Encryption)
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		// Deprecated for OPEN (see deprecatedWifiSecurityFields); still sent so
		// existing configurations apply exactly as they did in 0.4.0.
		configuration.PMFMode = stringPointerValue(model.PMFMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
		configuration.WPA3FastRoamingEnabled = boolPointerValue(model.WPA3FastRoamingEnabled)
	case "WPA2_PERSONAL":
		configuration.Passphrase = stringPointerValue(model.Passphrase)
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		configuration.PMFMode = stringPointerValue(model.PMFMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
		configuration.PresharedKeys = expandWifiPresharedKeys(ctx, model.PresharedKeys, diags)
		// Deprecated for WPA2_PERSONAL; still sent as in 0.4.0.
		configuration.WPA3FastRoamingEnabled = boolPointerValue(model.WPA3FastRoamingEnabled)
	case "WPA3_PERSONAL":
		configuration.Passphrase = stringPointerValue(model.Passphrase)
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		configuration.PMFMode = stringPointerValue(model.PMFMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
		// Deprecated for WPA3_PERSONAL; still sent as in 0.4.0.
		configuration.WPA3FastRoamingEnabled = boolPointerValue(model.WPA3FastRoamingEnabled)
	case "WPA2_WPA3_PERSONAL":
		configuration.Passphrase = stringPointerValue(model.Passphrase)
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		configuration.PMFMode = stringPointerValue(model.PMFMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
		configuration.WPA3FastRoamingEnabled = boolPointerValue(model.WPA3FastRoamingEnabled)
	case "WPA2_ENTERPRISE":
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		configuration.CoAEnabled = boolPointerValue(model.CoAEnabled)
		configuration.PMFMode = stringPointerValue(model.PMFMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
	case "WPA2_WPA3_ENTERPRISE":
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		configuration.CoAEnabled = boolPointerValue(model.CoAEnabled)
		configuration.PMFMode = stringPointerValue(model.PMFMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
		configuration.WPA3FastRoamingEnabled = boolPointerValue(model.WPA3FastRoamingEnabled)
	case "WPA3_ENTERPRISE":
		configuration.RadiusConfiguration = expandWifiRadiusConfiguration(ctx, model.RadiusConfiguration, diags)
		configuration.CoAEnabled = boolPointerValue(model.CoAEnabled)
		configuration.SecurityMode = stringPointerValue(model.SecurityMode)
		configuration.FastRoamingEnabled = boolPointerValue(model.FastRoamingEnabled)
		configuration.GroupRekeyIntervalSeconds = int64PointerValue(model.GroupRekeyIntervalSeconds)
	}

	if model.SAEConfiguration.IsNull() || model.SAEConfiguration.IsUnknown() {
		return configuration
	}

	var saeModel wifiSAEConfigurationModel
	diags.Append(model.SAEConfiguration.As(ctx, &saeModel, basetypes.ObjectAsOptions{})...)
	configuration.SAEConfiguration = &client.SAEConfiguration{
		AnticloggingThresholdSeconds: saeModel.AnticloggingThresholdSeconds.ValueInt64(),
		SyncTimeSeconds:              saeModel.SyncTimeSeconds.ValueInt64(),
	}

	return configuration
}

func expandWifiRadiusConfiguration(ctx context.Context, value types.Object, diags *diag.Diagnostics) *client.WifiRadiusConfiguration {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var model wifiRadiusConfigurationModel
	diags.Append(value.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	var nasID wifiNASIDConfigurationModel
	diags.Append(model.NASID.As(ctx, &nasID, basetypes.ObjectAsOptions{})...)
	configuration := &client.WifiRadiusConfiguration{
		ProfileID: model.ProfileID.ValueString(),
		NASID: client.WifiNASIDConfiguration{
			Type:   nasID.Type.ValueString(),
			Source: stringPointerValue(nasID.Source),
			Value:  stringPointerValue(nasID.Value),
		},
	}
	if !model.MACAuthenticationConfiguration.IsNull() && !model.MACAuthenticationConfiguration.IsUnknown() {
		var macAuth wifiRadiusMACAuthenticationConfigurationModel
		diags.Append(model.MACAuthenticationConfiguration.As(ctx, &macAuth, basetypes.ObjectAsOptions{})...)
		configuration.MACAuthenticationConfiguration = &client.WifiRadiusMACAuthenticationConfiguration{MACAddressFormat: macAuth.MACAddressFormat.ValueString()}
	}
	return configuration
}

func expandWifiPresharedKeys(ctx context.Context, value types.List, diags *diag.Diagnostics) []client.WifiPresharedKey {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	var models []wifiPresharedKeyModel
	diags.Append(value.ElementsAs(ctx, &models, false)...)
	keys := make([]client.WifiPresharedKey, 0, len(models))
	for _, model := range models {
		var network wifiNetworkModel
		diags.Append(model.Network.As(ctx, &network, basetypes.ObjectAsOptions{})...)
		keys = append(keys, client.WifiPresharedKey{
			Passphrase: stringPointerValue(model.Passphrase),
			Network:    client.WifiNetworkReference{Type: network.Type.ValueString(), NetworkID: network.NetworkID.ValueString()},
		})
	}
	return keys
}

func preserveWifiSecuritySecrets(ctx context.Context, security *client.WifiSecurityConfiguration, priorValue types.Object, diags *diag.Diagnostics) {
	if security == nil || priorValue.IsNull() || priorValue.IsUnknown() {
		return
	}
	var prior wifiSecurityConfigurationModel
	diags.Append(priorValue.As(ctx, &prior, basetypes.ObjectAsOptions{})...)
	if diags.HasError() {
		return
	}
	if security.Passphrase == nil && !prior.Passphrase.IsNull() && !prior.Passphrase.IsUnknown() {
		security.Passphrase = stringPointerValue(prior.Passphrase)
	}
	if len(security.PresharedKeys) == 0 || prior.PresharedKeys.IsNull() || prior.PresharedKeys.IsUnknown() {
		return
	}
	var priorKeys []wifiPresharedKeyModel
	diags.Append(prior.PresharedKeys.ElementsAs(ctx, &priorKeys, false)...)
	usedPriorKeys := make([]bool, len(priorKeys))
	for index := range security.PresharedKeys {
		if security.PresharedKeys[index].Passphrase != nil {
			continue
		}
		for priorIndex, priorKey := range priorKeys {
			if usedPriorKeys[priorIndex] {
				continue
			}
			var network wifiNetworkModel
			diags.Append(priorKey.Network.As(ctx, &network, basetypes.ObjectAsOptions{})...)
			if network.Type.ValueString() == security.PresharedKeys[index].Network.Type && network.NetworkID.ValueString() == security.PresharedKeys[index].Network.NetworkID {
				security.PresharedKeys[index].Passphrase = stringPointerValue(priorKey.Passphrase)
				usedPriorKeys[priorIndex] = true
				break
			}
		}
	}
}

func validateWifiBroadcastModel(ctx context.Context, plan wifiBroadcastResourceModel, diags *diag.Diagnostics) {
	// ValidateConfig calls this with values that may be unknown until apply.
	// Every rule that depends on an unknown value is skipped here and enforced
	// when Create/Update calls this again with the final values.
	if !isKnownValue(plan.Type) || !isKnownValue(plan.SecurityConfiguration) {
		return
	}

	broadcastType := plan.Type.ValueString()
	if broadcastType != "STANDARD" && broadcastType != "IOT_OPTIMIZED" {
		diags.AddAttributeError(path.Root("type"), "Invalid WiFi broadcast type", "type must be STANDARD or IOT_OPTIMIZED")
		return
	}

	var security wifiSecurityConfigurationModel
	if objDiags := plan.SecurityConfiguration.As(ctx, &security, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(path.Root("security_configuration"), "Invalid security configuration", "unable to decode security_configuration block")
		return
	}
	if !isKnownValue(security.Type) {
		return
	}

	validateWifiBroadcastNetworkBinding(ctx, plan.Network, security.PresharedKeys, path.Root("network"), diags)
	validateWifiBroadcastSecurity(ctx, broadcastType, security, path.Root("security_configuration"), diags)
	validateWifiBroadcastTypeAttributes(ctx, broadcastType, plan, diags)
	validateWifiDNSAssistanceConfiguration(ctx, plan.DNSAssistanceConfiguration, path.Root("dns_assistance_configuration"), diags)
	validateWifiBroadcastingDeviceFilter(ctx, plan.BroadcastingDeviceFilter, path.Root("broadcasting_device_filter"), diags)
}

func validateWifiBroadcastNetworkBinding(ctx context.Context, networkVal types.Object, presharedKeys types.List, at path.Path, diags *diag.Diagnostics) {
	switch {
	case presharedKeys.IsUnknown():
		// Whether network is allowed depends on the list; decided at apply.
	case !presharedKeys.IsNull():
		if isKnownValue(networkVal) {
			diags.AddAttributeError(at, "Conflicting network binding", "network must not be set when security_configuration.preshared_keys is set, because each preshared key carries its own network")
		}
	case networkVal.IsNull():
		diags.AddAttributeError(at, "Missing network binding", "network is required unless security_configuration.preshared_keys is set")
	}

	validateWifiNetworkObject(ctx, networkVal, at, diags)
}

func validateWifiNetworkObject(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var network wifiNetworkModel
	if objDiags := value.As(ctx, &network, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid network block", fmt.Sprintf("unable to decode %s block", at.String()))
		return
	}
	if !isKnownValue(network.Type) {
		return
	}

	switch network.Type.ValueString() {
	case "NATIVE":
		if isKnownValue(network.NetworkID) {
			diags.AddAttributeError(at.AtName("network_id"), "Invalid network ID", fmt.Sprintf("%s.network_id must not be set when %s.type is NATIVE", at.String(), at.String()))
		}
	case "SPECIFIC":
		if network.NetworkID.IsNull() {
			diags.AddAttributeError(at.AtName("network_id"), "Missing network ID", fmt.Sprintf("%s.network_id is required when %s.type is SPECIFIC", at.String(), at.String()))
		}
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid network type", fmt.Sprintf("%s.type must be NATIVE or SPECIFIC", at.String()))
	}
}

func validateWifiBroadcastSecurity(ctx context.Context, broadcastType string, security wifiSecurityConfigurationModel, at path.Path, diags *diag.Diagnostics) {
	securityType := security.Type.ValueString()
	switch securityType {
	case "OPEN":
		rejectSecurityFields(security, securityType, at, diags, "passphrase", "coa_enabled", "security_mode", "preshared_keys")
	case "WPA2_PERSONAL":
		validateWifiWPA2PersonalSecurity(ctx, security, at, diags)
	case "WPA3_PERSONAL":
		rejectIoTRestrictedSecurityType(broadcastType, securityType, at.AtName("type"), diags)
		validateWifiRequiredSecurityFields(at, diags, "security_configuration.passphrase and security_configuration.sae_configuration are required for WPA3_PERSONAL",
			namedAttr{"passphrase", security.Passphrase},
			namedAttr{"sae_configuration", security.SAEConfiguration},
		)
		rejectSecurityFields(security, securityType, at, diags, "encryption", "coa_enabled", "security_mode", "preshared_keys")
	case "WPA2_WPA3_PERSONAL":
		rejectIoTRestrictedSecurityType(broadcastType, securityType, at.AtName("type"), diags)
		validateWifiRequiredSecurityFields(at, diags, "security_configuration.passphrase, pmf_mode, sae_configuration, and wpa3_fast_roaming_enabled are required for WPA2_WPA3_PERSONAL",
			namedAttr{"passphrase", security.Passphrase},
			namedAttr{"pmf_mode", security.PMFMode},
			namedAttr{"sae_configuration", security.SAEConfiguration},
			namedAttr{"wpa3_fast_roaming_enabled", security.WPA3FastRoamingEnabled},
		)
		rejectSecurityFields(security, securityType, at, diags, "encryption", "coa_enabled", "security_mode", "preshared_keys")
	case "WPA2_ENTERPRISE", "WPA2_WPA3_ENTERPRISE", "WPA3_ENTERPRISE":
		validateWifiEnterpriseSecurity(broadcastType, security, at, diags)
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid security type", "security_configuration.type must be OPEN, WPA2_PERSONAL, WPA3_PERSONAL, WPA2_WPA3_PERSONAL, WPA2_ENTERPRISE, WPA2_WPA3_ENTERPRISE, or WPA3_ENTERPRISE")
		return
	}

	validateWifiRadiusConfiguration(ctx, security.RadiusConfiguration, securityType, at.AtName("radius_configuration"), diags)
	validateWifiSecurityOptionalEnums(security, at, diags)
}

type namedAttr struct {
	name  string
	value attr.Value
}

func validateWifiRequiredSecurityFields(at path.Path, diags *diag.Diagnostics, detail string, fields ...namedAttr) {
	for _, field := range fields {
		if field.value.IsNull() {
			diags.AddAttributeError(at.AtName(field.name), "Missing required security attribute", detail)
		}
	}
}

func validateWifiWPA2PersonalSecurity(ctx context.Context, security wifiSecurityConfigurationModel, at path.Path, diags *diag.Diagnostics) {
	if security.Passphrase.IsNull() && security.PresharedKeys.IsNull() && security.RadiusConfiguration.IsNull() {
		diags.AddAttributeError(at, "Missing required security attribute", "security_configuration.passphrase, preshared_keys, or radius_configuration is required for WPA2_PERSONAL")
	}
	if isKnownValue(security.Passphrase) && isKnownValue(security.PresharedKeys) {
		diags.AddAttributeError(at.AtName("passphrase"), "Conflicting security attributes", "security_configuration.passphrase and security_configuration.preshared_keys are mutually exclusive")
	}
	rejectSecurityFields(security, "WPA2_PERSONAL", at, diags, "encryption", "coa_enabled", "security_mode")
	validateWifiPresharedKeys(ctx, security.PresharedKeys, at.AtName("preshared_keys"), diags)
}

func validateWifiEnterpriseSecurity(broadcastType string, security wifiSecurityConfigurationModel, at path.Path, diags *diag.Diagnostics) {
	securityType := security.Type.ValueString()
	switch securityType {
	case "WPA2_ENTERPRISE":
		validateWifiRequiredSecurityFields(at, diags, "security_configuration.radius_configuration and security_configuration.coa_enabled are required for WPA2_ENTERPRISE",
			namedAttr{"radius_configuration", security.RadiusConfiguration},
			namedAttr{"coa_enabled", security.CoAEnabled},
		)
		rejectSecurityFields(security, securityType, at, diags, "passphrase", "encryption", "wpa3_fast_roaming_enabled", "sae_configuration", "security_mode", "preshared_keys")
	case "WPA2_WPA3_ENTERPRISE":
		rejectIoTRestrictedSecurityType(broadcastType, securityType, at.AtName("type"), diags)
		validateWifiRequiredSecurityFields(at, diags, "security_configuration.radius_configuration, coa_enabled, pmf_mode, and wpa3_fast_roaming_enabled are required for WPA2_WPA3_ENTERPRISE",
			namedAttr{"radius_configuration", security.RadiusConfiguration},
			namedAttr{"coa_enabled", security.CoAEnabled},
			namedAttr{"pmf_mode", security.PMFMode},
			namedAttr{"wpa3_fast_roaming_enabled", security.WPA3FastRoamingEnabled},
		)
		rejectSecurityFields(security, securityType, at, diags, "passphrase", "encryption", "sae_configuration", "security_mode", "preshared_keys")
	case "WPA3_ENTERPRISE":
		rejectIoTRestrictedSecurityType(broadcastType, securityType, at.AtName("type"), diags)
		validateWifiRequiredSecurityFields(at, diags, "security_configuration.radius_configuration, coa_enabled, and security_mode are required for WPA3_ENTERPRISE",
			namedAttr{"radius_configuration", security.RadiusConfiguration},
			namedAttr{"coa_enabled", security.CoAEnabled},
			namedAttr{"security_mode", security.SecurityMode},
		)
		rejectSecurityFields(security, securityType, at, diags, "passphrase", "encryption", "pmf_mode", "wpa3_fast_roaming_enabled", "sae_configuration", "preshared_keys")
	}
}

func validateWifiSecurityOptionalEnums(security wifiSecurityConfigurationModel, at path.Path, diags *diag.Diagnostics) {
	validateWifiSecurityMode(security.SecurityMode, at.AtName("security_mode"), diags)

	if isKnownValue(security.Encryption) {
		if security.Type.ValueString() != "OPEN" {
			diags.AddAttributeError(at.AtName("encryption"), "Invalid encryption setting", "security_configuration.encryption is only valid when security_configuration.type is OPEN")
		} else if enc := security.Encryption.ValueString(); enc != "ENHANCED_OPEN" && enc != "ENHANCED_OPEN_WITH_TRANSITION" {
			diags.AddAttributeError(at.AtName("encryption"), "Invalid encryption mode", "security_configuration.encryption must be ENHANCED_OPEN or ENHANCED_OPEN_WITH_TRANSITION")
		}
	}

	if isKnownValue(security.PMFMode) {
		if pmf := security.PMFMode.ValueString(); pmf != "" && pmf != "OPTIONAL" && pmf != "REQUIRED" {
			diags.AddAttributeError(at.AtName("pmf_mode"), "Invalid PMF mode", "security_configuration.pmf_mode must be OPTIONAL or REQUIRED")
		}
	}
}

func validateWifiBroadcastTypeAttributes(ctx context.Context, broadcastType string, plan wifiBroadcastResourceModel, diags *diag.Diagnostics) {
	if broadcastType == "STANDARD" {
		required := []namedAttr{
			{"broadcasting_frequencies_ghz", plan.BroadcastingFrequenciesGHz},
			{"advertise_device_name", plan.AdvertiseDeviceName},
			{"arp_proxy_enabled", plan.ARPProxyEnabled},
			{"bss_transition_enabled", plan.BSSTransitionEnabled},
		}
		for _, field := range required {
			if field.value.IsNull() {
				diags.AddAttributeError(path.Root(field.name), "Missing required attribute", "broadcasting_frequencies_ghz, advertise_device_name, arp_proxy_enabled, and bss_transition_enabled are required for STANDARD broadcasts")
			}
		}
		if isKnownValue(plan.BroadcastingFrequenciesGHz) {
			if err := validateWifiFrequencies(ctx, plan.BroadcastingFrequenciesGHz); err != nil {
				diags.AddAttributeError(path.Root("broadcasting_frequencies_ghz"), "Invalid broadcasting frequencies", err.Error())
			}
		}
		return
	}

	standardOnly := []namedAttr{
		{"broadcasting_frequencies_ghz", plan.BroadcastingFrequenciesGHz},
		{"advertise_device_name", plan.AdvertiseDeviceName},
		{"arp_proxy_enabled", plan.ARPProxyEnabled},
		{"bss_transition_enabled", plan.BSSTransitionEnabled},
		{"band_steering_enabled", plan.BandSteeringEnabled},
		{"dns_assistance_configuration", plan.DNSAssistanceConfiguration},
	}
	for _, field := range standardOnly {
		if isKnownValue(field.value) {
			diags.AddAttributeError(path.Root(field.name), "Invalid attribute for IOT_OPTIMIZED broadcast", "standard-only attributes must not be set for IOT_OPTIMIZED broadcasts")
		}
	}
}

func validateWifiDNSAssistanceConfiguration(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var dnsAssistance wifiDNSAssistanceConfigurationModel
	if objDiags := value.As(ctx, &dnsAssistance, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid DNS assistance configuration", "unable to decode dns_assistance_configuration block")
		return
	}
	if !isKnownValue(dnsAssistance.Mode) {
		return
	}

	switch dnsAssistance.Mode.ValueString() {
	case "AUTO":
		if isKnownValue(dnsAssistance.Servers) {
			diags.AddAttributeError(at.AtName("servers"), "Invalid DNS servers", "dns_assistance_configuration.servers must not be set when mode is AUTO")
		}
	case "MANUAL":
		if dnsAssistance.Servers.IsNull() {
			diags.AddAttributeError(at.AtName("servers"), "Missing DNS servers", "dns_assistance_configuration.servers is required when mode is MANUAL")
		} else if !dnsAssistance.Servers.IsUnknown() && len(dnsAssistance.Servers.Elements()) > 2 {
			diags.AddAttributeError(at.AtName("servers"), "Too many DNS servers", "dns_assistance_configuration.servers supports at most two DNS servers")
		}
	default:
		diags.AddAttributeError(at.AtName("mode"), "Invalid DNS assistance mode", "dns_assistance_configuration.mode must be AUTO or MANUAL")
	}
}

func validateWifiBroadcastingDeviceFilter(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	var deviceFilter wifiBroadcastingDeviceFilterModel
	if objDiags := value.As(ctx, &deviceFilter, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid device filter", "unable to decode broadcasting_device_filter block")
		return
	}
	if deviceFilter.Type.IsUnknown() {
		return
	}
	if deviceFilter.Type.IsNull() || deviceFilter.Type.ValueString() == "" {
		diags.AddAttributeError(at.AtName("type"), "Invalid device filter type", "broadcasting_device_filter.type must not be empty")
		return
	}

	if deviceFilter.Type.ValueString() == "DEVICE_TAGS" {
		if !deviceFilter.DeviceTagIDs.IsUnknown() && len(deviceFilter.DeviceTagIDs.Elements()) == 0 {
			diags.AddAttributeError(at.AtName("device_tag_ids"), "Missing device tag IDs", "broadcasting_device_filter.device_tag_ids must contain at least one device tag id when type is DEVICE_TAGS")
		}
		return
	}
	if isKnownValue(deviceFilter.DeviceTagIDs) {
		diags.AddAttributeError(at.AtName("device_tag_ids"), "Invalid device tag IDs", "broadcasting_device_filter.device_tag_ids is only supported when broadcasting_device_filter.type is DEVICE_TAGS")
	}
}

// rejectIoTRestrictedSecurityType rejects WPA3 and mixed WPA2/WPA3 modes on
// IOT_OPTIMIZED broadcasts. Live controllers reject those with
// "IoT optimized WiFi requires any of [open security, WPA2 personal security,
// WPA2 enterprise security]" and also forbid PMF, which mixed modes need.
func rejectIoTRestrictedSecurityType(broadcastType, securityType string, at path.Path, diags *diag.Diagnostics) {
	if broadcastType != "IOT_OPTIMIZED" {
		return
	}
	diags.AddAttributeError(at, "Unsupported security type for IOT_OPTIMIZED broadcast", fmt.Sprintf("security_configuration.type %s is not supported for IOT_OPTIMIZED broadcasts; use OPEN, WPA2_PERSONAL, or WPA2_ENTERPRISE", securityType))
}

// wifiDeprecationRemovalVersion is the release in which the deprecated
// combinations below become plan-time errors.
const wifiDeprecationRemovalVersion = "0.6.0"

// deprecatedWifiSecurityFields lists, per security type, fields that 0.4.0
// accepted but the UniFi Integration API does not support for that type. They
// warn rather than fail so existing configurations keep applying, and are still
// sent to the controller as before. The Enterprise types have no entries
// because no released version accepted these fields for them.
var deprecatedWifiSecurityFields = map[string][]string{
	"OPEN":          {"pmf_mode", "fast_roaming_enabled", "group_rekey_interval_seconds", "wpa3_fast_roaming_enabled", "sae_configuration"},
	"WPA2_PERSONAL": {"wpa3_fast_roaming_enabled", "sae_configuration"},
	"WPA3_PERSONAL": {"wpa3_fast_roaming_enabled"},
}

// deprecatedIoTSecurityFields are documented as unavailable for IoT
// configuration but were accepted for IOT_OPTIMIZED broadcasts by 0.4.0.
var deprecatedIoTSecurityFields = []string{"pmf_mode", "fast_roaming_enabled", "group_rekey_interval_seconds"}

// wifiDeprecation is one plan-time warning about a security field that is
// deprecated for the configured security type or broadcast type.
type wifiDeprecation struct {
	Field  string
	Detail string
}

// wifiBroadcastDeprecations lists the deprecated security fields configured on
// model, each reported at most once.
func wifiBroadcastDeprecations(ctx context.Context, model wifiBroadcastResourceModel) []wifiDeprecation {
	if !isKnownValue(model.SecurityConfiguration) {
		return nil
	}
	var security wifiSecurityConfigurationModel
	if diags := model.SecurityConfiguration.As(ctx, &security, basetypes.ObjectAsOptions{}); diags.HasError() {
		return nil
	}

	set := deprecatedFieldsConfigured(security)
	securityType := security.Type.ValueString()
	reported := make(map[string]bool)
	var deprecations []wifiDeprecation
	for _, field := range deprecatedWifiSecurityFields[securityType] {
		if set[field] {
			reported[field] = true
			deprecations = append(deprecations, wifiDeprecation{
				Field:  field,
				Detail: fmt.Sprintf("security_configuration.%s is not supported for %s security by the UniFi Integration API and will be rejected from v%s. Remove it from the configuration.", field, securityType, wifiDeprecationRemovalVersion),
			})
		}
	}
	if model.Type.ValueString() == "IOT_OPTIMIZED" {
		for _, field := range deprecatedIoTSecurityFields {
			if set[field] && !reported[field] {
				deprecations = append(deprecations, wifiDeprecation{
					Field:  field,
					Detail: fmt.Sprintf("security_configuration.%s is not available for IOT_OPTIMIZED broadcasts and will be rejected from v%s. Remove it from the configuration.", field, wifiDeprecationRemovalVersion),
				})
			}
		}
	}
	return deprecations
}

func validateWifiSecurityMode(value types.String, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) || value.ValueString() == "DEFAULT" || value.ValueString() == "HIGH_SECURITY_192_BIT" {
		return
	}
	diags.AddAttributeError(at, "Invalid security mode", "security_configuration.security_mode must be DEFAULT or HIGH_SECURITY_192_BIT")
}

func isNonEnterpriseSecurityType(value string) bool {
	switch value {
	case "OPEN", "WPA2_PERSONAL", "WPA3_PERSONAL", "WPA2_WPA3_PERSONAL":
		return true
	default:
		return false
	}
}

// deprecatedFieldsConfigured reports which fields are present in the
// configuration. Unlike securityFieldsSet it counts unknown values as set,
// because a warning only needs to know the attribute was written.
func deprecatedFieldsConfigured(security wifiSecurityConfigurationModel) map[string]bool {
	return map[string]bool{
		"pmf_mode":                     !security.PMFMode.IsNull(),
		"fast_roaming_enabled":         !security.FastRoamingEnabled.IsNull(),
		"group_rekey_interval_seconds": !security.GroupRekeyIntervalSeconds.IsNull(),
		"wpa3_fast_roaming_enabled":    !security.WPA3FastRoamingEnabled.IsNull(),
		"sae_configuration":            !security.SAEConfiguration.IsNull(),
	}
}

func securityFieldsSet(security wifiSecurityConfigurationModel) map[string]bool {
	return map[string]bool{
		"passphrase": isKnownValue(security.Passphrase), "encryption": isKnownValue(security.Encryption), "pmf_mode": isKnownValue(security.PMFMode),
		"fast_roaming_enabled": isKnownValue(security.FastRoamingEnabled), "group_rekey_interval_seconds": isKnownValue(security.GroupRekeyIntervalSeconds),
		"wpa3_fast_roaming_enabled": isKnownValue(security.WPA3FastRoamingEnabled), "sae_configuration": isKnownValue(security.SAEConfiguration),
		"radius_configuration": isKnownValue(security.RadiusConfiguration), "coa_enabled": isKnownValue(security.CoAEnabled), "security_mode": isKnownValue(security.SecurityMode),
		"preshared_keys": isKnownValue(security.PresharedKeys),
	}
}

func rejectSecurityFields(security wifiSecurityConfigurationModel, securityType string, at path.Path, diags *diag.Diagnostics, fields ...string) {
	set := securityFieldsSet(security)
	for _, field := range fields {
		if set[field] {
			diags.AddAttributeError(at.AtName(field), "Invalid WiFi security attribute", fmt.Sprintf("security_configuration.%s is not valid for %s", field, securityType))
		}
	}
}

func validateWifiRadiusConfiguration(ctx context.Context, value types.Object, securityType string, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}
	var radius wifiRadiusConfigurationModel
	if objDiags := value.As(ctx, &radius, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid RADIUS configuration", "unable to decode security_configuration.radius_configuration")
		return
	}
	if isNonEnterpriseSecurityType(securityType) && radius.MACAuthenticationConfiguration.IsNull() {
		diags.AddAttributeError(at.AtName("mac_authentication_configuration"), "Missing MAC authentication configuration", "security_configuration.radius_configuration.mac_authentication_configuration is required for non-Enterprise security")
	}
	if isKnownValue(radius.NASID) {
		var nasID wifiNASIDConfigurationModel
		if objDiags := radius.NASID.As(ctx, &nasID, basetypes.ObjectAsOptions{}); objDiags.HasError() {
			diags.AddAttributeError(at.AtName("nas_id"), "Invalid NAS-ID configuration", "unable to decode security_configuration.radius_configuration.nas_id")
		} else {
			validateWifiNASID(nasID, at.AtName("nas_id"), diags)
		}
	}
	validateWifiRadiusMACAuth(ctx, radius.MACAuthenticationConfiguration, at.AtName("mac_authentication_configuration"), diags)
}

func validateWifiRadiusMACAuth(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}
	var macAuth wifiRadiusMACAuthenticationConfigurationModel
	if objDiags := value.As(ctx, &macAuth, basetypes.ObjectAsOptions{}); objDiags.HasError() {
		diags.AddAttributeError(at, "Invalid MAC authentication configuration", "unable to decode MAC authentication configuration")
		return
	}
	if !isKnownValue(macAuth.MACAddressFormat) {
		return
	}
	if !stringSliceContains(wifiMACAuthFormats, macAuth.MACAddressFormat.ValueString()) {
		diags.AddAttributeError(at.AtName("mac_address_format"), "Invalid MAC address format", "unsupported MAC authentication address format")
	}
}

func validateWifiNASID(nasID wifiNASIDConfigurationModel, at path.Path, diags *diag.Diagnostics) {
	if nasID.Type.IsUnknown() || nasID.Source.IsUnknown() || nasID.Value.IsUnknown() {
		return
	}
	switch nasID.Type.ValueString() {
	case "DERIVED":
		if nasID.Source.IsNull() || !nasID.Value.IsNull() {
			diags.AddAttributeError(at, "Invalid NAS-ID configuration", "derived NAS-ID requires source and forbids value")
			return
		}
		if !stringSliceContains(wifiNASIDSources, nasID.Source.ValueString()) {
			diags.AddAttributeError(at.AtName("source"), "Invalid NAS-ID source", "NAS-ID source must be DEVICE_MAC_ADDRESS, DEVICE_NAME, SITE_NAME, or BSSID")
		}
	case "USER_DEFINED":
		if nasID.Value.IsNull() || !nasID.Source.IsNull() {
			diags.AddAttributeError(at, "Invalid NAS-ID configuration", "user-defined NAS-ID requires value and forbids source")
		}
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid NAS-ID type", "NAS-ID type must be DERIVED or USER_DEFINED")
	}
}

func validateWifiPresharedKeys(ctx context.Context, value types.List, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}
	elements := value.Elements()
	if len(elements) == 0 {
		diags.AddAttributeError(at, "Missing preshared keys", "security_configuration.preshared_keys must contain at least one key")
		return
	}
	for i, element := range elements {
		object, ok := element.(types.Object)
		if !ok || !isKnownValue(object) {
			continue
		}
		keyPath := at.AtListIndex(i)
		var key wifiPresharedKeyModel
		if objDiags := object.As(ctx, &key, basetypes.ObjectAsOptions{}); objDiags.HasError() {
			diags.AddAttributeError(keyPath, "Invalid preshared key", fmt.Sprintf("unable to decode preshared key %d", i))
			continue
		}
		validateWifiNetworkObject(ctx, key.Network, keyPath.AtName("network"), diags)
	}
}

func (r *wifiBroadcastResource) writeState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, broadcast *client.WifiBroadcast) {
	model, diagnostics := buildWifiBroadcastStateModel(ctx, siteID, broadcast)
	diags.Append(diagnostics...)
	if diags.HasError() {
		return
	}

	diags.Append(state.Set(ctx, &model)...)
}

// writeStateFromPlan writes API state after create/update, keeping optional
// attributes null in Terraform when the plan left them unset. Controllers often
// echo defaults (for example band_steering_enabled=false) that would otherwise
// produce "Provider produced inconsistent result after apply".
func (r *wifiBroadcastResource) writeStateFromPlan(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, plan wifiBroadcastResourceModel, broadcast *client.WifiBroadcast) {
	model, diagnostics := buildWifiBroadcastStateModel(ctx, plan.SiteID, broadcast)
	diags.Append(diagnostics...)
	if diags.HasError() {
		return
	}

	preserveNullOptionalWifiAttrs(&model, plan)
	diags.Append(state.Set(ctx, &model)...)
}

func preserveNullOptionalWifiAttrs(model *wifiBroadcastResourceModel, plan wifiBroadcastResourceModel) {
	// band_steering_enabled / channel_2g_locked_to_6 / dtim_period_2g_locked_to_3
	// are Optional+Computed: omitted config is Unknown at create, so the API
	// value is written into state and kept on refresh/import.
	if plan.BroadcastingDeviceFilter.IsNull() {
		model.BroadcastingDeviceFilter = types.ObjectNull(wifiBroadcastingDeviceFilterAttrTypes())
	}
	if plan.DNSAssistanceConfiguration.IsNull() {
		model.DNSAssistanceConfiguration = types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes())
	}
}

func buildWifiBroadcastStateModel(ctx context.Context, siteID types.String, broadcast *client.WifiBroadcast) (wifiBroadcastResourceModel, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	network, networkDiagnostics := flattenWifiNetwork(ctx, broadcast.Network)
	diagnostics.Append(networkDiagnostics...)
	securityConfiguration, securityDiagnostics := flattenWifiSecurityConfiguration(ctx, broadcast.SecurityConfiguration)
	diagnostics.Append(securityDiagnostics...)
	broadcastingFrequencies, frequenciesDiagnostics := wifiFrequencySetValue(ctx, broadcast.BroadcastingFrequenciesGHz)
	diagnostics.Append(frequenciesDiagnostics...)
	broadcastingDeviceFilter, deviceFilterDiagnostics := flattenWifiBroadcastingDeviceFilter(ctx, broadcast.BroadcastingDeviceFilter)
	diagnostics.Append(deviceFilterDiagnostics...)
	dnsAssistanceConfiguration, dnsAssistanceDiagnostics := flattenWifiDNSAssistanceConfiguration(ctx, broadcast.DNSAssistanceConfiguration)
	diagnostics.Append(dnsAssistanceDiagnostics...)

	model := wifiBroadcastResourceModel{
		ID:                                  types.StringValue(broadcast.ID),
		SiteID:                              siteID,
		Type:                                types.StringValue(broadcast.Type),
		Name:                                types.StringValue(broadcast.Name),
		Enabled:                             types.BoolValue(broadcast.Enabled),
		Network:                             network,
		SecurityConfiguration:               securityConfiguration,
		ClientIsolationEnabled:              types.BoolValue(broadcast.ClientIsolationEnabled),
		HideName:                            types.BoolValue(broadcast.HideName),
		UAPSDEnabled:                        types.BoolValue(broadcast.UAPSDEnabled),
		MulticastToUnicastConversionEnabled: types.BoolValue(broadcast.MulticastToUnicastConversionEnabled),
		BroadcastingFrequenciesGHz:          broadcastingFrequencies,
		BroadcastingDeviceFilter:            broadcastingDeviceFilter,
		AdvertiseDeviceName:                 nullableBool(broadcast.AdvertiseDeviceName),
		ARPProxyEnabled:                     nullableBool(broadcast.ARPProxyEnabled),
		BandSteeringEnabled:                 nullableBool(broadcast.BandSteeringEnabled),
		BSSTransitionEnabled:                nullableBool(broadcast.BSSTransitionEnabled),
		Channel2GLockedTo6:                  nullableBool(broadcast.Channel2GLockedTo6),
		DTIMPeriod2GLockedTo3:               nullableBool(broadcast.DTIMPeriod2GLockedTo3),
		DNSAssistanceConfiguration:          dnsAssistanceConfiguration,
	}

	return model, diagnostics
}

func flattenWifiNetwork(ctx context.Context, network *client.WifiNetworkReference) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if network == nil {
		return types.ObjectNull(wifiNetworkAttrTypes()), diagnostics
	}

	model := wifiNetworkModel{
		Type:      types.StringValue(network.Type),
		NetworkID: types.StringNull(),
	}
	if network.NetworkID != "" {
		model.NetworkID = types.StringValue(network.NetworkID)
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, wifiNetworkAttrTypes(), model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}

func flattenWifiSecurityConfiguration(ctx context.Context, security *client.WifiSecurityConfiguration) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if security == nil {
		return types.ObjectNull(wifiSecurityConfigurationAttrTypes()), diagnostics
	}

	saeConfiguration := types.ObjectNull(wifiSAEConfigurationAttrTypes())
	if security.SAEConfiguration != nil {
		saeModel := wifiSAEConfigurationModel{
			AnticloggingThresholdSeconds: types.Int64Value(security.SAEConfiguration.AnticloggingThresholdSeconds),
			SyncTimeSeconds:              types.Int64Value(security.SAEConfiguration.SyncTimeSeconds),
		}
		value, diagnosticsObject := types.ObjectValueFrom(ctx, wifiSAEConfigurationAttrTypes(), saeModel)
		diagnostics.Append(diagnosticsObject...)
		saeConfiguration = value
	}
	radiusConfiguration, radiusDiagnostics := flattenWifiRadiusConfiguration(ctx, security.RadiusConfiguration)
	diagnostics.Append(radiusDiagnostics...)
	presharedKeys, pskDiagnostics := flattenWifiPresharedKeys(ctx, security.PresharedKeys)
	diagnostics.Append(pskDiagnostics...)

	model := wifiSecurityConfigurationModel{
		Type:                      types.StringValue(security.Type),
		Passphrase:                nullableString(security.Passphrase),
		Encryption:                nullableString(security.Encryption),
		PMFMode:                   nullableString(security.PMFMode),
		FastRoamingEnabled:        nullableBool(security.FastRoamingEnabled),
		GroupRekeyIntervalSeconds: nullableInt64(security.GroupRekeyIntervalSeconds),
		WPA3FastRoamingEnabled:    nullableBool(security.WPA3FastRoamingEnabled),
		SAEConfiguration:          saeConfiguration,
		RadiusConfiguration:       radiusConfiguration,
		CoAEnabled:                nullableBool(security.CoAEnabled),
		SecurityMode:              nullableString(security.SecurityMode),
		PresharedKeys:             presharedKeys,
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, wifiSecurityConfigurationAttrTypes(), model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}

func flattenWifiRadiusConfiguration(ctx context.Context, configuration *client.WifiRadiusConfiguration) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if configuration == nil {
		return types.ObjectNull(wifiRadiusConfigurationAttrTypes()), diagnostics
	}
	nasID, nasDiagnostics := types.ObjectValueFrom(ctx, wifiNASIDConfigurationAttrTypes(), wifiNASIDConfigurationModel{
		Type: types.StringValue(configuration.NASID.Type), Source: nullableString(configuration.NASID.Source), Value: nullableString(configuration.NASID.Value),
	})
	diagnostics.Append(nasDiagnostics...)
	macAuth := types.ObjectNull(wifiRadiusMACAuthenticationConfigurationAttrTypes())
	if configuration.MACAuthenticationConfiguration != nil {
		var macDiagnostics diag.Diagnostics
		macAuth, macDiagnostics = types.ObjectValueFrom(ctx, wifiRadiusMACAuthenticationConfigurationAttrTypes(), wifiRadiusMACAuthenticationConfigurationModel{
			MACAddressFormat: types.StringValue(configuration.MACAuthenticationConfiguration.MACAddressFormat),
		})
		diagnostics.Append(macDiagnostics...)
	}
	value, objectDiagnostics := types.ObjectValueFrom(ctx, wifiRadiusConfigurationAttrTypes(), wifiRadiusConfigurationModel{
		ProfileID: types.StringValue(configuration.ProfileID), NASID: nasID, MACAuthenticationConfiguration: macAuth,
	})
	diagnostics.Append(objectDiagnostics...)
	return value, diagnostics
}

func flattenWifiPresharedKeys(ctx context.Context, keys []client.WifiPresharedKey) (types.List, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if keys == nil {
		return types.ListNull(types.ObjectType{AttrTypes: wifiPresharedKeyAttrTypes()}), diagnostics
	}
	models := make([]wifiPresharedKeyModel, 0, len(keys))
	for _, key := range keys {
		network, networkDiagnostics := flattenWifiNetwork(ctx, &key.Network)
		diagnostics.Append(networkDiagnostics...)
		models = append(models, wifiPresharedKeyModel{Passphrase: nullableString(key.Passphrase), Network: network})
	}
	value, listDiagnostics := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: wifiPresharedKeyAttrTypes()}, models)
	diagnostics.Append(listDiagnostics...)
	return value, diagnostics
}

func flattenWifiDNSAssistanceConfiguration(ctx context.Context, configuration *client.WifiDNSAssistanceConfiguration) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if configuration == nil {
		return types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes()), diagnostics
	}

	servers := types.ListNull(types.StringType)
	if configuration.Servers != nil {
		serverList, diagnosticsList := stringListValue(ctx, *configuration.Servers)
		diagnostics.Append(diagnosticsList...)
		servers = serverList
	}

	model := wifiDNSAssistanceConfigurationModel{
		Mode:    types.StringValue(configuration.Mode),
		Servers: servers,
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, wifiDNSAssistanceConfigurationAttrTypes(), model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}

func flattenWifiBroadcastingDeviceFilter(ctx context.Context, filter *client.WifiBroadcastingDeviceFilter) (types.Object, diag.Diagnostics) {
	var diagnostics diag.Diagnostics
	if filter == nil {
		return types.ObjectNull(wifiBroadcastingDeviceFilterAttrTypes()), diagnostics
	}

	deviceTagIDs, diagnosticsSet := stringSetValue(ctx, filter.DeviceTagIDs)
	diagnostics.Append(diagnosticsSet...)

	model := wifiBroadcastingDeviceFilterModel{
		Type:         types.StringValue(filter.Type),
		DeviceTagIDs: deviceTagIDs,
	}

	value, diagnosticsObject := types.ObjectValueFrom(ctx, wifiBroadcastingDeviceFilterAttrTypes(), model)
	diagnostics.Append(diagnosticsObject...)
	return value, diagnostics
}
