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
	_ datasource.DataSource              = (*sitesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*sitesDataSource)(nil)
)

type sitesDataSource struct {
	clientProvider *providerData
}

type sitesDataSourceModel struct {
	NameRegex types.String    `tfsdk:"name_regex"`
	Sites     []siteItemModel `tfsdk:"sites"`
}

type siteItemModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	InternalReference types.String `tfsdk:"internal_reference"`
}

func NewSitesDataSource() datasource.DataSource {
	return &sitesDataSource{}
}

func (d *sitesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_sites"
}

func (d *sitesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi sites on the controller. Optionally filter by `name_regex`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter sites by `name`.",
			},
			"sites": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched sites sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Site UUID.",
						},
						"name": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Human-readable site name.",
						},
						"internal_reference": schema.StringAttribute{
							Computed:            true,
							MarkdownDescription: "Legacy internal site reference used by older APIs.",
						},
					},
				},
			},
		},
	}
}

func (d *sitesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *sitesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state sitesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	sites, err := d.clientProvider.client.ListSites(ctx)
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi sites", err.Error())
		return
	}

	sort.Slice(sites, func(i, j int) bool {
		return sites[i].ID < sites[j].ID
	})

	items := make([]siteItemModel, 0, len(sites))
	for _, site := range sites {
		if !matchesOptionalRegex(nameRegex, site.Name) {
			continue
		}
		items = append(items, siteItemModel{
			ID:                types.StringValue(site.ID),
			Name:              types.StringValue(site.Name),
			InternalReference: types.StringValue(site.InternalReference),
		})
	}

	state.Sites = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
