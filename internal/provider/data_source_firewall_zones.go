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
	_ datasource.DataSource              = (*firewallZonesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*firewallZonesDataSource)(nil)
)

type firewallZonesDataSource struct {
	clientProvider *providerData
}

type firewallZonesDataSourceModel struct {
	SiteID        types.String            `tfsdk:"site_id"`
	NameRegex     types.String            `tfsdk:"name_regex"`
	FirewallZones []firewallZoneItemModel `tfsdk:"firewall_zones"`
}

type firewallZoneItemModel struct {
	ID         types.String `tfsdk:"id"`
	Name       types.String `tfsdk:"name"`
	NetworkIDs types.Set    `tfsdk:"network_ids"`
}

func NewFirewallZonesDataSource() datasource.DataSource {
	return &firewallZonesDataSource{}
}

func (d *firewallZonesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_firewall_zones"
}

func (d *firewallZonesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi firewall zones within a site. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter firewall zones by `name`.",
			},
			"firewall_zones": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched firewall zones sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":          schema.StringAttribute{Computed: true},
						"name":        schema.StringAttribute{Computed: true},
						"network_ids": schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *firewallZonesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *firewallZonesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state firewallZonesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	zones, err := d.clientProvider.client.ListFirewallZones(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi firewall zones", err.Error())
		return
	}

	sort.Slice(zones, func(i, j int) bool {
		return zones[i].ID < zones[j].ID
	})

	items := make([]firewallZoneItemModel, 0, len(zones))
	for _, zone := range zones {
		if !matchesOptionalRegex(nameRegex, zone.Name) {
			continue
		}
		networkIDs, diagnostics := stringSetValue(ctx, zone.NetworkIDs)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}
		items = append(items, firewallZoneItemModel{
			ID:         types.StringValue(zone.ID),
			Name:       types.StringValue(zone.Name),
			NetworkIDs: networkIDs,
		})
	}

	state.FirewallZones = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
