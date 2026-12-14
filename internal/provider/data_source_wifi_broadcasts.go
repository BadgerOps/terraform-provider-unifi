package provider

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*wifiBroadcastsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*wifiBroadcastsDataSource)(nil)
)

type wifiBroadcastsDataSource struct {
	clientProvider *providerData
}

type wifiBroadcastsDataSourceModel struct {
	SiteID         types.String             `tfsdk:"site_id"`
	NameRegex      types.String             `tfsdk:"name_regex"`
	Enabled        types.Bool               `tfsdk:"enabled"`
	Type           types.String             `tfsdk:"type"`
	WifiBroadcasts []wifiBroadcastItemModel `tfsdk:"wifi_broadcasts"`
}

type wifiBroadcastItemModel struct {
	ID                                  types.String `tfsdk:"id"`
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

func NewWifiBroadcastsDataSource() datasource.DataSource {
	return &wifiBroadcastsDataSource{}
}

func (d *wifiBroadcastsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_wifi_broadcasts"
}

func (d *wifiBroadcastsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi WiFi broadcasts within a site. Optionally filter by `name_regex`, `enabled`, or `type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter WiFi broadcasts by `name`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether the WiFi broadcast is enabled.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{wifiBroadcastTypes},
				MarkdownDescription: "Optional case-sensitive WiFi broadcast type filter. Valid values: `STANDARD`, `IOT_OPTIMIZED`.",
			},
			"wifi_broadcasts": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched WiFi broadcasts sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":      schema.StringAttribute{Computed: true},
						"type":    schema.StringAttribute{Computed: true},
						"name":    schema.StringAttribute{Computed: true},
						"enabled": schema.BoolAttribute{Computed: true},
						"network": schema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]schema.Attribute{
								"type":       schema.StringAttribute{Computed: true},
								"network_id": schema.StringAttribute{Computed: true},
							},
						},
						"security_configuration": schema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]schema.Attribute{
								"type":                         schema.StringAttribute{Computed: true},
								"passphrase":                   schema.StringAttribute{Computed: true, Sensitive: true},
								"encryption":                   schema.StringAttribute{Computed: true},
								"pmf_mode":                     schema.StringAttribute{Computed: true},
								"fast_roaming_enabled":         schema.BoolAttribute{Computed: true},
								"group_rekey_interval_seconds": schema.Int64Attribute{Computed: true},
								"wpa3_fast_roaming_enabled":    schema.BoolAttribute{Computed: true},
								"sae_configuration": schema.SingleNestedAttribute{
									Computed: true,
									Attributes: map[string]schema.Attribute{
										"anticlogging_threshold_seconds": schema.Int64Attribute{Computed: true},
										"sync_time_seconds":              schema.Int64Attribute{Computed: true},
									},
								},
								"radius_configuration": schema.SingleNestedAttribute{
									Computed: true,
									Attributes: map[string]schema.Attribute{
										"profile_id": schema.StringAttribute{Computed: true},
										"nas_id": schema.SingleNestedAttribute{
											Computed: true,
											Attributes: map[string]schema.Attribute{
												"type":   schema.StringAttribute{Computed: true},
												"source": schema.StringAttribute{Computed: true},
												"value":  schema.StringAttribute{Computed: true},
											},
										},
										"mac_authentication_configuration": schema.SingleNestedAttribute{
											Computed: true,
											Attributes: map[string]schema.Attribute{
												"mac_address_format": schema.StringAttribute{Computed: true},
											},
										},
									},
								},
								"coa_enabled":   schema.BoolAttribute{Computed: true},
								"security_mode": schema.StringAttribute{Computed: true},
								"preshared_keys": schema.ListNestedAttribute{
									Computed: true,
									NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
										"passphrase": schema.StringAttribute{Computed: true, Sensitive: true},
										"network": schema.SingleNestedAttribute{
											Computed: true,
											Attributes: map[string]schema.Attribute{
												"type":       schema.StringAttribute{Computed: true},
												"network_id": schema.StringAttribute{Computed: true},
											},
										},
									}},
								},
							},
						},
						"client_isolation_enabled": schema.BoolAttribute{Computed: true},
						"hide_name":                schema.BoolAttribute{Computed: true},
						"uapsd_enabled":            schema.BoolAttribute{Computed: true},
						"multicast_to_unicast_conversion_enabled": schema.BoolAttribute{Computed: true},
						"broadcasting_frequencies_ghz":            schema.SetAttribute{Computed: true, ElementType: types.Float64Type},
						"broadcasting_device_filter": schema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]schema.Attribute{
								"type":           schema.StringAttribute{Computed: true},
								"device_tag_ids": schema.SetAttribute{Computed: true, ElementType: types.StringType},
							},
						},
						"advertise_device_name":      schema.BoolAttribute{Computed: true},
						"arp_proxy_enabled":          schema.BoolAttribute{Computed: true},
						"band_steering_enabled":      schema.BoolAttribute{Computed: true},
						"bss_transition_enabled":     schema.BoolAttribute{Computed: true},
						"channel_2g_locked_to_6":     schema.BoolAttribute{Computed: true},
						"dtim_period_2g_locked_to_3": schema.BoolAttribute{Computed: true},
						"dns_assistance_configuration": schema.SingleNestedAttribute{
							Computed: true,
							Attributes: map[string]schema.Attribute{
								"mode":    schema.StringAttribute{Computed: true},
								"servers": schema.ListAttribute{Computed: true, ElementType: types.StringType},
							},
						},
					},
				},
			},
		},
	}
}

func (d *wifiBroadcastsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *wifiBroadcastsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state wifiBroadcastsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	broadcasts, err := d.clientProvider.client.ListWifiBroadcasts(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list WiFi broadcasts", err.Error())
		return
	}

	sort.Slice(broadcasts, func(i, j int) bool {
		return broadcasts[i].ID < broadcasts[j].ID
	})

	items := make([]wifiBroadcastItemModel, 0, len(broadcasts))
	for i := range broadcasts {
		broadcast := &broadcasts[i]
		if !matchesOptionalRegex(nameRegex, broadcast.Name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, broadcast.Enabled) {
			continue
		}
		if !matchesOptionalString(state.Type, broadcast.Type) {
			continue
		}

		model, diagnostics := buildWifiBroadcastStateModel(ctx, state.SiteID, broadcast)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, wifiBroadcastItemModel{
			ID:                                  model.ID,
			Type:                                model.Type,
			Name:                                model.Name,
			Enabled:                             model.Enabled,
			Network:                             model.Network,
			SecurityConfiguration:               model.SecurityConfiguration,
			ClientIsolationEnabled:              model.ClientIsolationEnabled,
			HideName:                            model.HideName,
			UAPSDEnabled:                        model.UAPSDEnabled,
			MulticastToUnicastConversionEnabled: model.MulticastToUnicastConversionEnabled,
			BroadcastingFrequenciesGHz:          model.BroadcastingFrequenciesGHz,
			BroadcastingDeviceFilter:            model.BroadcastingDeviceFilter,
			AdvertiseDeviceName:                 model.AdvertiseDeviceName,
			ARPProxyEnabled:                     model.ARPProxyEnabled,
			BandSteeringEnabled:                 model.BandSteeringEnabled,
			BSSTransitionEnabled:                model.BSSTransitionEnabled,
			Channel2GLockedTo6:                  model.Channel2GLockedTo6,
			DTIMPeriod2GLockedTo3:               model.DTIMPeriod2GLockedTo3,
			DNSAssistanceConfiguration:          model.DNSAssistanceConfiguration,
		})
	}

	state.WifiBroadcasts = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
