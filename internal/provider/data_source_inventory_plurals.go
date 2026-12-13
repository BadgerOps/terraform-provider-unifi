package provider

import (
	"context"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*radiusProfilesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*radiusProfilesDataSource)(nil)
	_ datasource.DataSource              = (*deviceTagsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*deviceTagsDataSource)(nil)
	_ datasource.DataSource              = (*vpnServersDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*vpnServersDataSource)(nil)
	_ datasource.DataSource              = (*siteToSiteVPNTunnelsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*siteToSiteVPNTunnelsDataSource)(nil)
	_ datasource.DataSource              = (*dpiApplicationsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*dpiApplicationsDataSource)(nil)
	_ datasource.DataSource              = (*dpiApplicationCategoriesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*dpiApplicationCategoriesDataSource)(nil)
	_ datasource.DataSource              = (*countriesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*countriesDataSource)(nil)
	_ datasource.DataSource              = (*wansDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*wansDataSource)(nil)
	_ datasource.DataSource              = (*switchStacksDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*switchStacksDataSource)(nil)
	_ datasource.DataSource              = (*mcLagDomainsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*mcLagDomainsDataSource)(nil)
)

// --- unifi_radius_profiles ---

type radiusProfilesDataSource struct {
	clientProvider *providerData
}

type radiusProfilesDataSourceModel struct {
	SiteID         types.String             `tfsdk:"site_id"`
	NameRegex      types.String             `tfsdk:"name_regex"`
	RadiusProfiles []radiusProfileItemModel `tfsdk:"radius_profiles"`
}

type radiusProfileItemModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func NewRadiusProfilesDataSource() datasource.DataSource { return &radiusProfilesDataSource{} }

func (d *radiusProfilesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_radius_profiles"
}

func (d *radiusProfilesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi RADIUS profiles within a site. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter RADIUS profiles by `name`.",
			},
			"radius_profiles": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched RADIUS profiles sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":   schema.StringAttribute{Computed: true},
						"name": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *radiusProfilesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *radiusProfilesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state radiusProfilesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	profiles, err := d.clientProvider.client.ListRadiusProfiles(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi RADIUS profiles", err.Error())
		return
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].ID < profiles[j].ID })
	items := make([]radiusProfileItemModel, 0, len(profiles))
	for _, profile := range profiles {
		if !matchesOptionalRegex(nameRegex, profile.Name) {
			continue
		}
		items = append(items, radiusProfileItemModel{
			ID:   types.StringValue(profile.ID),
			Name: types.StringValue(profile.Name),
		})
	}
	state.RadiusProfiles = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_device_tags ---

type deviceTagsDataSource struct {
	clientProvider *providerData
}

type deviceTagsDataSourceModel struct {
	SiteID     types.String         `tfsdk:"site_id"`
	NameRegex  types.String         `tfsdk:"name_regex"`
	DeviceTags []deviceTagItemModel `tfsdk:"device_tags"`
}

type deviceTagItemModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	DeviceIDs types.Set    `tfsdk:"device_ids"`
}

func NewDeviceTagsDataSource() datasource.DataSource { return &deviceTagsDataSource{} }

func (d *deviceTagsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_device_tags"
}

func (d *deviceTagsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi device tags within a site. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter device tags by `name`.",
			},
			"device_tags": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched device tags sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":         schema.StringAttribute{Computed: true},
						"name":       schema.StringAttribute{Computed: true},
						"device_ids": schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *deviceTagsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *deviceTagsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state deviceTagsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	tags, err := d.clientProvider.client.ListDeviceTags(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi device tags", err.Error())
		return
	}
	sort.Slice(tags, func(i, j int) bool { return tags[i].ID < tags[j].ID })
	items := make([]deviceTagItemModel, 0, len(tags))
	for _, tag := range tags {
		if !matchesOptionalRegex(nameRegex, tag.Name) {
			continue
		}
		deviceIDs, diagnostics := stringSetValue(ctx, tag.DeviceIDs)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}
		items = append(items, deviceTagItemModel{
			ID:        types.StringValue(tag.ID),
			Name:      types.StringValue(tag.Name),
			DeviceIDs: deviceIDs,
		})
	}
	state.DeviceTags = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_vpn_servers ---

type vpnServersDataSource struct {
	clientProvider *providerData
}

type vpnServersDataSourceModel struct {
	SiteID     types.String         `tfsdk:"site_id"`
	NameRegex  types.String         `tfsdk:"name_regex"`
	Enabled    types.Bool           `tfsdk:"enabled"`
	Type       types.String         `tfsdk:"type"`
	VPNServers []vpnServerItemModel `tfsdk:"vpn_servers"`
}

type vpnServerItemModel struct {
	ID      types.String `tfsdk:"id"`
	Name    types.String `tfsdk:"name"`
	Type    types.String `tfsdk:"type"`
	Enabled types.Bool   `tfsdk:"enabled"`
	Origin  types.String `tfsdk:"origin"`
}

func NewVPNServersDataSource() datasource.DataSource { return &vpnServersDataSource{} }

func (d *vpnServersDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_vpn_servers"
}

func (d *vpnServersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi VPN servers within a site. Optionally filter by `name_regex`, `enabled`, or `type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter VPN servers by `name`.",
			},
			"enabled": schema.BoolAttribute{Optional: true, MarkdownDescription: "Optional filter for whether the VPN server is enabled."},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{vpnServerTypes},
				MarkdownDescription: "Optional case-sensitive VPN server type filter. Valid values: `OPENVPN`, `WIREGUARD`, `L2TP`, `PPTP`, `UID`.",
			},
			"vpn_servers": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched VPN servers sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":      schema.StringAttribute{Computed: true},
						"name":    schema.StringAttribute{Computed: true},
						"type":    schema.StringAttribute{Computed: true},
						"enabled": schema.BoolAttribute{Computed: true},
						"origin":  schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *vpnServersDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *vpnServersDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state vpnServersDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	servers, err := d.clientProvider.client.ListVPNServers(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi VPN servers", err.Error())
		return
	}
	sort.Slice(servers, func(i, j int) bool { return servers[i].ID < servers[j].ID })
	items := make([]vpnServerItemModel, 0, len(servers))
	for _, server := range servers {
		if !matchesOptionalRegex(nameRegex, server.Name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, server.Enabled) {
			continue
		}
		if !matchesOptionalString(state.Type, server.Type) {
			continue
		}
		items = append(items, vpnServerItemModel{
			ID:      types.StringValue(server.ID),
			Name:    types.StringValue(server.Name),
			Type:    types.StringValue(server.Type),
			Enabled: types.BoolValue(server.Enabled),
			Origin:  types.StringValue(server.Metadata.Origin),
		})
	}
	state.VPNServers = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_site_to_site_vpn_tunnels ---

type siteToSiteVPNTunnelsDataSource struct {
	clientProvider *providerData
}

type siteToSiteVPNTunnelsDataSourceModel struct {
	SiteID               types.String                   `tfsdk:"site_id"`
	NameRegex            types.String                   `tfsdk:"name_regex"`
	Type                 types.String                   `tfsdk:"type"`
	SiteToSiteVPNTunnels []siteToSiteVPNTunnelItemModel `tfsdk:"site_to_site_vpn_tunnels"`
}

type siteToSiteVPNTunnelItemModel struct {
	ID     types.String `tfsdk:"id"`
	Name   types.String `tfsdk:"name"`
	Type   types.String `tfsdk:"type"`
	Origin types.String `tfsdk:"origin"`
}

func NewSiteToSiteVPNTunnelsDataSource() datasource.DataSource {
	return &siteToSiteVPNTunnelsDataSource{}
}

func (d *siteToSiteVPNTunnelsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_site_to_site_vpn_tunnels"
}

func (d *siteToSiteVPNTunnelsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi site-to-site VPN tunnels within a site. Optionally filter by `name_regex` or `type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter site-to-site VPN tunnels by `name`.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{siteToSiteVPNTunnelTypes},
				MarkdownDescription: "Optional case-sensitive tunnel type filter. Valid values: `OPENVPN`, `IPSEC`, `WIREGUARD`.",
			},
			"site_to_site_vpn_tunnels": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched site-to-site VPN tunnels sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":     schema.StringAttribute{Computed: true},
						"name":   schema.StringAttribute{Computed: true},
						"type":   schema.StringAttribute{Computed: true},
						"origin": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *siteToSiteVPNTunnelsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *siteToSiteVPNTunnelsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state siteToSiteVPNTunnelsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	tunnels, err := d.clientProvider.client.ListSiteToSiteVPNTunnels(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi site-to-site VPN tunnels", err.Error())
		return
	}
	sort.Slice(tunnels, func(i, j int) bool { return tunnels[i].ID < tunnels[j].ID })
	items := make([]siteToSiteVPNTunnelItemModel, 0, len(tunnels))
	for _, tunnel := range tunnels {
		if !matchesOptionalRegex(nameRegex, tunnel.Name) {
			continue
		}
		if !matchesOptionalString(state.Type, tunnel.Type) {
			continue
		}
		items = append(items, siteToSiteVPNTunnelItemModel{
			ID:     types.StringValue(tunnel.ID),
			Name:   types.StringValue(tunnel.Name),
			Type:   types.StringValue(tunnel.Type),
			Origin: types.StringValue(tunnel.Metadata.Origin),
		})
	}
	state.SiteToSiteVPNTunnels = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_dpi_applications ---

type dpiApplicationsDataSource struct {
	clientProvider *providerData
}

type dpiApplicationsDataSourceModel struct {
	NameRegex       types.String              `tfsdk:"name_regex"`
	DPIApplications []dpiApplicationItemModel `tfsdk:"dpi_applications"`
}

type dpiApplicationItemModel struct {
	ID   types.Int64  `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func NewDPIApplicationsDataSource() datasource.DataSource { return &dpiApplicationsDataSource{} }

func (d *dpiApplicationsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dpi_applications"
}

func (d *dpiApplicationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi DPI applications on the controller. Optionally filter by `name_regex`. Results are sorted deterministically by numeric `id`.",
		Attributes: map[string]schema.Attribute{
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter DPI applications by `name`.",
			},
			"dpi_applications": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched DPI applications sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":   schema.Int64Attribute{Computed: true},
						"name": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *dpiApplicationsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *dpiApplicationsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state dpiApplicationsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	applications, err := d.clientProvider.client.ListDPIApplications(ctx)
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi DPI applications", err.Error())
		return
	}
	sort.Slice(applications, func(i, j int) bool { return applications[i].ID < applications[j].ID })
	items := make([]dpiApplicationItemModel, 0, len(applications))
	for _, app := range applications {
		if !matchesOptionalRegex(nameRegex, app.Name) {
			continue
		}
		items = append(items, dpiApplicationItemModel{
			ID:   types.Int64Value(app.ID),
			Name: types.StringValue(app.Name),
		})
	}
	state.DPIApplications = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_dpi_application_categories ---

type dpiApplicationCategoriesDataSource struct {
	clientProvider *providerData
}

type dpiApplicationCategoriesDataSourceModel struct {
	NameRegex                types.String                      `tfsdk:"name_regex"`
	DPIApplicationCategories []dpiApplicationCategoryItemModel `tfsdk:"dpi_application_categories"`
}

type dpiApplicationCategoryItemModel struct {
	ID   types.Int64  `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func NewDPIApplicationCategoriesDataSource() datasource.DataSource {
	return &dpiApplicationCategoriesDataSource{}
}

func (d *dpiApplicationCategoriesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dpi_application_categories"
}

func (d *dpiApplicationCategoriesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi DPI application categories on the controller. Optionally filter by `name_regex`. Results are sorted deterministically by numeric `id`.",
		Attributes: map[string]schema.Attribute{
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter DPI application categories by `name`.",
			},
			"dpi_application_categories": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched DPI application categories sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":   schema.Int64Attribute{Computed: true},
						"name": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *dpiApplicationCategoriesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *dpiApplicationCategoriesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state dpiApplicationCategoriesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	categories, err := d.clientProvider.client.ListDPIApplicationCategories(ctx)
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi DPI application categories", err.Error())
		return
	}
	sort.Slice(categories, func(i, j int) bool { return categories[i].ID < categories[j].ID })
	items := make([]dpiApplicationCategoryItemModel, 0, len(categories))
	for _, cat := range categories {
		if !matchesOptionalRegex(nameRegex, cat.Name) {
			continue
		}
		items = append(items, dpiApplicationCategoryItemModel{
			ID:   types.Int64Value(cat.ID),
			Name: types.StringValue(cat.Name),
		})
	}
	state.DPIApplicationCategories = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_countries ---

type countriesDataSource struct {
	clientProvider *providerData
}

type countriesDataSourceModel struct {
	NameRegex types.String       `tfsdk:"name_regex"`
	Countries []countryItemModel `tfsdk:"countries"`
}

type countryItemModel struct {
	Code types.String `tfsdk:"code"`
	Name types.String `tfsdk:"name"`
}

func NewCountriesDataSource() datasource.DataSource { return &countriesDataSource{} }

func (d *countriesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_countries"
}

func (d *countriesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi country definitions on the controller. Optionally filter by `name_regex`. Results are sorted deterministically by ISO 3166-1 alpha-2 `code`.",
		Attributes: map[string]schema.Attribute{
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter countries by `name`.",
			},
			"countries": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched countries sorted by `code`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"code": schema.StringAttribute{Computed: true},
						"name": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *countriesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *countriesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state countriesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	countries, err := d.clientProvider.client.ListCountries(ctx)
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi countries", err.Error())
		return
	}
	sort.Slice(countries, func(i, j int) bool { return countries[i].Code < countries[j].Code })
	items := make([]countryItemModel, 0, len(countries))
	for _, country := range countries {
		if !matchesOptionalRegex(nameRegex, country.Name) {
			continue
		}
		items = append(items, countryItemModel{
			Code: types.StringValue(country.Code),
			Name: types.StringValue(country.Name),
		})
	}
	state.Countries = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_wans ---

type wansDataSource struct {
	clientProvider *providerData
}

type wansDataSourceModel struct {
	SiteID    types.String   `tfsdk:"site_id"`
	NameRegex types.String   `tfsdk:"name_regex"`
	WANs      []wanItemModel `tfsdk:"wans"`
}

type wanItemModel struct {
	ID   types.String `tfsdk:"id"`
	Name types.String `tfsdk:"name"`
}

func NewWANsDataSource() datasource.DataSource { return &wansDataSource{} }

func (d *wansDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_wans"
}

func (d *wansDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi WAN interfaces within a site. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter WAN interfaces by `name`.",
			},
			"wans": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched WAN interfaces sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":   schema.StringAttribute{Computed: true},
						"name": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *wansDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *wansDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state wansDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	wans, err := d.clientProvider.client.ListWANs(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi WAN interfaces", err.Error())
		return
	}
	sort.Slice(wans, func(i, j int) bool { return wans[i].ID < wans[j].ID })
	items := make([]wanItemModel, 0, len(wans))
	for _, wan := range wans {
		if !matchesOptionalRegex(nameRegex, wan.Name) {
			continue
		}
		items = append(items, wanItemModel{
			ID:   types.StringValue(wan.ID),
			Name: types.StringValue(wan.Name),
		})
	}
	state.WANs = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_switch_stacks ---

type switchStacksDataSource struct {
	clientProvider *providerData
}

type switchStacksDataSourceModel struct {
	SiteID       types.String           `tfsdk:"site_id"`
	NameRegex    types.String           `tfsdk:"name_regex"`
	SwitchStacks []switchStackItemModel `tfsdk:"switch_stacks"`
}

type switchStackItemModel struct {
	ID               types.String `tfsdk:"id"`
	Name             types.String `tfsdk:"name"`
	DeviceID         types.String `tfsdk:"device_id"`
	MemberDeviceIDs  types.Set    `tfsdk:"member_device_ids"`
	UnitMacAddresses types.Set    `tfsdk:"unit_mac_addresses"`
	LagIDs           types.Set    `tfsdk:"lag_ids"`
}

func NewSwitchStacksDataSource() datasource.DataSource { return &switchStacksDataSource{} }

func (d *switchStacksDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_switch_stacks"
}

func (d *switchStacksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi switch stacks within a site. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter switch stacks by `name`.",
			},
			"switch_stacks": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched switch stacks sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                 schema.StringAttribute{Computed: true},
						"name":               schema.StringAttribute{Computed: true},
						"device_id":          schema.StringAttribute{Computed: true},
						"member_device_ids":  schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"unit_mac_addresses": schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"lag_ids":            schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *switchStacksDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *switchStacksDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state switchStacksDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	stacks, err := d.clientProvider.client.ListSwitchStacks(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi switch stacks", err.Error())
		return
	}
	sort.Slice(stacks, func(i, j int) bool { return stacks[i].ID < stacks[j].ID })
	items := make([]switchStackItemModel, 0, len(stacks))
	for _, stack := range stacks {
		if !matchesOptionalRegex(nameRegex, stack.Name) {
			continue
		}
		unitMacAddresses := flattenSwitchStackUnitMacAddresses(stack.Units)
		memberDeviceIDs := flattenSwitchStackMemberDeviceIDs(stack.Members)
		if len(memberDeviceIDs) == 0 && len(unitMacAddresses) > 0 {
			memberDeviceIDs, err = d.clientProvider.client.ResolveDeviceIDsByMAC(ctx, state.SiteID.ValueString(), unitMacAddresses)
			if err != nil {
				response.Diagnostics.AddError("Unable to resolve UniFi switch stack units", err.Error())
				return
			}
		}

		var diagnostics diag.Diagnostics
		membersSet, diagnostics := stringSetValue(ctx, memberDeviceIDs)
		response.Diagnostics.Append(diagnostics...)
		unitsSet, diagnostics := stringSetValue(ctx, unitMacAddresses)
		response.Diagnostics.Append(diagnostics...)
		lagsSet, diagnostics := stringSetValue(ctx, flattenSwitchStackLagIDs(stack.Lags))
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, switchStackItemModel{
			ID:               types.StringValue(stack.ID),
			Name:             types.StringValue(stack.Name),
			DeviceID:         nullableString(stack.DeviceID),
			MemberDeviceIDs:  membersSet,
			UnitMacAddresses: unitsSet,
			LagIDs:           lagsSet,
		})
	}
	state.SwitchStacks = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}

// --- unifi_mc_lag_domains ---

type mcLagDomainsDataSource struct {
	clientProvider *providerData
}

type mcLagDomainsDataSourceModel struct {
	SiteID       types.String           `tfsdk:"site_id"`
	NameRegex    types.String           `tfsdk:"name_regex"`
	McLagDomains []mcLagDomainItemModel `tfsdk:"mc_lag_domains"`
}

type mcLagDomainItemModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	PeerDeviceIDs types.Set    `tfsdk:"peer_device_ids"`
	LagIDs        types.Set    `tfsdk:"lag_ids"`
}

func NewMcLagDomainsDataSource() datasource.DataSource { return &mcLagDomainsDataSource{} }

func (d *mcLagDomainsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_mc_lag_domains"
}

func (d *mcLagDomainsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi MC-LAG domains within a site. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{Required: true, MarkdownDescription: "Site UUID."},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter MC-LAG domains by `name`.",
			},
			"mc_lag_domains": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched MC-LAG domains sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":              schema.StringAttribute{Computed: true},
						"name":            schema.StringAttribute{Computed: true},
						"peer_device_ids": schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"lag_ids":         schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *mcLagDomainsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *mcLagDomainsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state mcLagDomainsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}
	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}
	domains, err := d.clientProvider.client.ListMcLagDomains(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi MC-LAG domains", err.Error())
		return
	}
	sort.Slice(domains, func(i, j int) bool { return domains[i].ID < domains[j].ID })
	items := make([]mcLagDomainItemModel, 0, len(domains))
	for _, domain := range domains {
		if !matchesOptionalRegex(nameRegex, domain.Name) {
			continue
		}
		var diagnostics diag.Diagnostics
		peerDeviceIDs, diagnostics := stringSetValue(ctx, flattenMcLagPeerDeviceIDs(domain.Peers))
		response.Diagnostics.Append(diagnostics...)
		lagIDs, diagnostics := stringSetValue(ctx, flattenMcLagLagIDs(domain.Lags))
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}
		items = append(items, mcLagDomainItemModel{
			ID:            types.StringValue(domain.ID),
			Name:          types.StringValue(domain.Name),
			PeerDeviceIDs: peerDeviceIDs,
			LagIDs:        lagIDs,
		})
	}
	state.McLagDomains = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
