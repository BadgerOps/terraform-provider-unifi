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
	_ datasource.DataSource              = (*networksDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*networksDataSource)(nil)
)

type networksDataSource struct {
	clientProvider *providerData
}

type networksDataSourceModel struct {
	SiteID     types.String       `tfsdk:"site_id"`
	NameRegex  types.String       `tfsdk:"name_regex"`
	Enabled    types.Bool         `tfsdk:"enabled"`
	Management types.String       `tfsdk:"management"`
	Networks   []networkItemModel `tfsdk:"networks"`
}

type networkItemModel struct {
	ID         types.String `tfsdk:"id"`
	Management types.String `tfsdk:"management"`
	Name       types.String `tfsdk:"name"`
	Enabled    types.Bool   `tfsdk:"enabled"`
	VLANID     types.Int64  `tfsdk:"vlan_id"`
	Default    types.Bool   `tfsdk:"default"`
}

func NewNetworksDataSource() datasource.DataSource {
	return &networksDataSource{}
}

func (d *networksDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_networks"
}

func (d *networksDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi networks within a site. Optionally filter by `name_regex`, `enabled`, or `management`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter networks by `name`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether the network is enabled.",
			},
			"management": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{networkManagementModes},
				MarkdownDescription: "Optional case-sensitive network management mode filter. Valid values: `UNMANAGED`, `GATEWAY`, `SWITCH`.",
			},
			"networks": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched networks sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":         schema.StringAttribute{Computed: true},
						"management": schema.StringAttribute{Computed: true},
						"name":       schema.StringAttribute{Computed: true},
						"enabled":    schema.BoolAttribute{Computed: true},
						"vlan_id":    schema.Int64Attribute{Computed: true},
						"default":    schema.BoolAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *networksDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *networksDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state networksDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	networks, err := d.clientProvider.client.ListNetworks(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi networks", err.Error())
		return
	}

	sort.Slice(networks, func(i, j int) bool {
		return networks[i].ID < networks[j].ID
	})

	items := make([]networkItemModel, 0, len(networks))
	for _, network := range networks {
		if !matchesOptionalRegex(nameRegex, network.Name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, network.Enabled) {
			continue
		}
		if !matchesOptionalString(state.Management, network.Management) {
			continue
		}
		items = append(items, networkItemModel{
			ID:         types.StringValue(network.ID),
			Management: types.StringValue(network.Management),
			Name:       types.StringValue(network.Name),
			Enabled:    types.BoolValue(network.Enabled),
			VLANID:     types.Int64Value(network.VLANID),
			Default:    types.BoolValue(network.Default),
		})
	}

	state.Networks = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
