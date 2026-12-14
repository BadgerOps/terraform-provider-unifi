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
	_ datasource.DataSource              = (*portForwardsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*portForwardsDataSource)(nil)
)

type portForwardsDataSource struct {
	clientProvider *providerData
}

type portForwardsDataSourceModel struct {
	SiteID       types.String           `tfsdk:"site_id"`
	NameRegex    types.String           `tfsdk:"name_regex"`
	Enabled      types.Bool             `tfsdk:"enabled"`
	Protocol     types.String           `tfsdk:"protocol"`
	PortForwards []portForwardItemModel `tfsdk:"port_forwards"`
}

type portForwardItemModel struct {
	ID              types.String `tfsdk:"id"`
	Name            types.String `tfsdk:"name"`
	Enabled         types.Bool   `tfsdk:"enabled"`
	WANInterface    types.String `tfsdk:"wan_interface"`
	Protocol        types.String `tfsdk:"protocol"`
	Source          types.String `tfsdk:"source"`
	DestinationPort types.String `tfsdk:"destination_port"`
	ForwardIP       types.String `tfsdk:"forward_ip"`
	ForwardPort     types.String `tfsdk:"forward_port"`
	LoggingEnabled  types.Bool   `tfsdk:"logging_enabled"`
}

func NewPortForwardsDataSource() datasource.DataSource {
	return &portForwardsDataSource{}
}

func (d *portForwardsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_port_forwards"
}

func (d *portForwardsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi port forwarding rules within a site using the legacy local Network API. Optionally filter by `name_regex`, `enabled`, or `protocol`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Integration site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter port forwards by `name`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether the port forward rule is enabled.",
			},
			"protocol": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{portForwardProtocols},
				MarkdownDescription: "Optional case-sensitive protocol filter. Valid values: `tcp`, `udp`, `tcp_udp`.",
			},
			"port_forwards": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched port forwarding rules sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":               schema.StringAttribute{Computed: true},
						"name":             schema.StringAttribute{Computed: true},
						"enabled":          schema.BoolAttribute{Computed: true},
						"wan_interface":    schema.StringAttribute{Computed: true},
						"protocol":         schema.StringAttribute{Computed: true},
						"source":           schema.StringAttribute{Computed: true},
						"destination_port": schema.StringAttribute{Computed: true},
						"forward_ip":       schema.StringAttribute{Computed: true},
						"forward_port":     schema.StringAttribute{Computed: true},
						"logging_enabled":  schema.BoolAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *portForwardsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *portForwardsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state portForwardsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	rules, err := d.clientProvider.client.ListPortForwards(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list port forwards", err.Error())
		return
	}

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].ID < rules[j].ID
	})

	items := make([]portForwardItemModel, 0, len(rules))
	for i := range rules {
		rule := &rules[i]
		if !matchesOptionalRegex(nameRegex, rule.Name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, rule.Enabled) {
			continue
		}
		if !matchesOptionalString(state.Protocol, rule.Protocol) {
			continue
		}

		flat := flattenPortForward(state.SiteID, rule)
		items = append(items, portForwardItemModel{
			ID:              flat.ID,
			Name:            flat.Name,
			Enabled:         flat.Enabled,
			WANInterface:    flat.WANInterface,
			Protocol:        flat.Protocol,
			Source:          flat.Source,
			DestinationPort: flat.DestinationPort,
			ForwardIP:       flat.ForwardIP,
			ForwardPort:     flat.ForwardPort,
			LoggingEnabled:  flat.LoggingEnabled,
		})
	}

	state.PortForwards = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
