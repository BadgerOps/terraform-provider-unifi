package provider

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*trafficMatchingListsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*trafficMatchingListsDataSource)(nil)
)

type trafficMatchingListsDataSource struct {
	clientProvider *providerData
}

type trafficMatchingListsDataSourceModel struct {
	SiteID               types.String                   `tfsdk:"site_id"`
	NameRegex            types.String                   `tfsdk:"name_regex"`
	Type                 types.String                   `tfsdk:"type"`
	TrafficMatchingLists []trafficMatchingListItemModel `tfsdk:"traffic_matching_lists"`
}

type trafficMatchingListItemModel struct {
	ID            types.String `tfsdk:"id"`
	Type          types.String `tfsdk:"type"`
	Name          types.String `tfsdk:"name"`
	Ports         types.Set    `tfsdk:"ports"`
	IPv4Addresses types.Set    `tfsdk:"ipv4_addresses"`
	IPv6Addresses types.Set    `tfsdk:"ipv6_addresses"`
}

func NewTrafficMatchingListsDataSource() datasource.DataSource {
	return &trafficMatchingListsDataSource{}
}

func (d *trafficMatchingListsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_traffic_matching_lists"
}

func (d *trafficMatchingListsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi traffic matching lists within a site. Optionally filter by `name_regex` or `type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter traffic matching lists by `name`.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{trafficMatchingListTypes},
				MarkdownDescription: "Optional case-sensitive type filter. Valid values: `PORTS`, `IPV4_ADDRESSES`, `IPV6_ADDRESSES`.",
			},
			"traffic_matching_lists": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched traffic matching lists sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":             schema.StringAttribute{Computed: true},
						"type":           schema.StringAttribute{Computed: true},
						"name":           schema.StringAttribute{Computed: true},
						"ports":          schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"ipv4_addresses": schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"ipv6_addresses": schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *trafficMatchingListsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *trafficMatchingListsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state trafficMatchingListsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	lists, err := d.clientProvider.client.ListTrafficMatchingLists(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list traffic matching lists", err.Error())
		return
	}

	sort.Slice(lists, func(i, j int) bool {
		return lists[i].ID < lists[j].ID
	})

	items := make([]trafficMatchingListItemModel, 0, len(lists))
	for _, list := range lists {
		if !matchesOptionalRegex(nameRegex, list.Name) {
			continue
		}
		if !matchesOptionalString(state.Type, list.Type) {
			continue
		}

		values, err := flattenTrafficMatchingListItems(list.Type, list.Items)
		if err != nil {
			response.Diagnostics.AddError("Unable to flatten traffic matching list", err.Error())
			return
		}

		ports := types.SetNull(types.StringType)
		ipv4Addresses := types.SetNull(types.StringType)
		ipv6Addresses := types.SetNull(types.StringType)

		var diagnostics diag.Diagnostics
		switch list.Type {
		case "PORTS":
			ports, diagnostics = stringSetValue(ctx, values)
		case "IPV4_ADDRESSES":
			ipv4Addresses, diagnostics = stringSetValue(ctx, values)
		case "IPV6_ADDRESSES":
			ipv6Addresses, diagnostics = stringSetValue(ctx, values)
		default:
			response.Diagnostics.AddError("Unsupported traffic matching list type", fmt.Sprintf("Unsupported traffic matching list type %q returned by the API.", list.Type))
			return
		}
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, trafficMatchingListItemModel{
			ID:            types.StringValue(list.ID),
			Type:          types.StringValue(list.Type),
			Name:          types.StringValue(list.Name),
			Ports:         ports,
			IPv4Addresses: ipv4Addresses,
			IPv6Addresses: ipv6Addresses,
		})
	}

	state.TrafficMatchingLists = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
