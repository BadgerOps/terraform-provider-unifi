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
	_ datasource.DataSource              = (*wanSLAsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*wanSLAsDataSource)(nil)
)

type wanSLAsDataSource struct {
	clientProvider *providerData
}

type wanSLAsDataSourceModel struct {
	SiteID            types.String      `tfsdk:"site_id"`
	NameRegex         types.String      `tfsdk:"name_regex"`
	MonitorHealthType types.String      `tfsdk:"monitor_health_type"`
	WANSLAs           []wanSLAItemModel `tfsdk:"wan_slas"`
}

type wanSLAItemModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	MonitorHealthType types.String `tfsdk:"monitor_health_type"`
	Monitors          types.List   `tfsdk:"monitors"`
}

func NewWANSLAsDataSource() datasource.DataSource {
	return &wanSLAsDataSource{}
}

func (d *wanSLAsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_wan_slas"
}

func (d *wanSLAsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi WAN SLAs within a site using the Network v2 API. Optionally filter by `name_regex` or `monitor_health_type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Integration site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter WAN SLAs by `name`.",
			},
			"monitor_health_type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{wanSLAHealthTypes},
				MarkdownDescription: "Optional case-sensitive monitor health type filter. Valid values: `ALL`, `ANY`, `MAJORITY`, `CUSTOM`.",
			},
			"wan_slas": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched WAN SLAs sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                  schema.StringAttribute{Computed: true},
						"name":                schema.StringAttribute{Computed: true},
						"monitor_health_type": schema.StringAttribute{Computed: true},
						"monitors": schema.ListNestedAttribute{
							Computed: true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"type":              schema.StringAttribute{Computed: true},
									"target":            schema.StringAttribute{Computed: true},
									"domain":            schema.StringAttribute{Computed: true},
									"interval":          schema.Int64Attribute{Computed: true},
									"time_period":       schema.Int64Attribute{Computed: true},
									"loss_threshold":    schema.Int64Attribute{Computed: true},
									"latency_threshold": schema.Int64Attribute{Computed: true},
									"jitter_threshold":  schema.Int64Attribute{Computed: true},
									"threshold_policy":  schema.StringAttribute{Computed: true},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *wanSLAsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *wanSLAsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state wanSLAsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	slas, err := d.clientProvider.client.ListWANSLAs(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list WAN SLAs", err.Error())
		return
	}

	sort.Slice(slas, func(i, j int) bool {
		return slas[i].ID < slas[j].ID
	})

	items := make([]wanSLAItemModel, 0, len(slas))
	for i := range slas {
		sla := &slas[i]
		if !matchesOptionalRegex(nameRegex, sla.Name) {
			continue
		}
		if !matchesOptionalString(state.MonitorHealthType, sla.MonitorHealthType) {
			continue
		}

		flat := flattenWANSLA(state.SiteID, sla, &response.Diagnostics)
		if response.Diagnostics.HasError() {
			return
		}
		items = append(items, wanSLAItemModel{
			ID:                flat.ID,
			Name:              flat.Name,
			MonitorHealthType: flat.MonitorHealthType,
			Monitors:          flat.Monitors,
		})
	}

	state.WANSLAs = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
