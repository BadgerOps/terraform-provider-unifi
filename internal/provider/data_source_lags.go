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
	_ datasource.DataSource              = (*lagsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*lagsDataSource)(nil)
)

type lagsDataSource struct {
	clientProvider *providerData
}

type lagsDataSourceModel struct {
	SiteID types.String   `tfsdk:"site_id"`
	Type   types.String   `tfsdk:"type"`
	Lags   []lagItemModel `tfsdk:"lags"`
}

type lagItemModel struct {
	ID              types.String `tfsdk:"id"`
	Type            types.String `tfsdk:"type"`
	SwitchStackID   types.String `tfsdk:"switch_stack_id"`
	McLagDomainID   types.String `tfsdk:"mc_lag_domain_id"`
	MemberDeviceIDs types.Set    `tfsdk:"member_device_ids"`
}

func NewLagsDataSource() datasource.DataSource {
	return &lagsDataSource{}
}

func (d *lagsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_lags"
}

func (d *lagsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi LAGs within a site. Optionally filter by `type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{lagTypes},
				MarkdownDescription: "Optional case-sensitive LAG type filter. Valid values: `LOCAL`, `SWITCH_STACK`, `MULTI_CHASSIS`.",
			},
			"lags": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched LAGs sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                schema.StringAttribute{Computed: true},
						"type":              schema.StringAttribute{Computed: true},
						"switch_stack_id":   schema.StringAttribute{Computed: true},
						"mc_lag_domain_id":  schema.StringAttribute{Computed: true},
						"member_device_ids": schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *lagsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *lagsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state lagsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	lags, err := d.clientProvider.client.ListLags(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi LAGs", err.Error())
		return
	}

	sort.Slice(lags, func(i, j int) bool {
		return lags[i].ID < lags[j].ID
	})

	items := make([]lagItemModel, 0, len(lags))
	for _, lag := range lags {
		if !matchesOptionalString(state.Type, lag.Type) {
			continue
		}

		memberDeviceIDs, unitMacAddresses := flattenLagMemberDeviceIDs(lag.Members)
		if len(unitMacAddresses) > 0 {
			resolvedDeviceIDs, err := d.clientProvider.client.ResolveDeviceIDsByMAC(ctx, state.SiteID.ValueString(), unitMacAddresses)
			if err != nil {
				response.Diagnostics.AddError("Unable to resolve UniFi LAG members", err.Error())
				return
			}
			memberDeviceIDs = append(memberDeviceIDs, resolvedDeviceIDs...)
		}

		memberSet, diagnostics := stringSetValue(ctx, memberDeviceIDs)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, lagItemModel{
			ID:              types.StringValue(lag.ID),
			Type:            types.StringValue(lag.Type),
			SwitchStackID:   nullableString(lag.SwitchStackID),
			McLagDomainID:   nullableString(lag.McLagDomainID),
			MemberDeviceIDs: memberSet,
		})
	}

	state.Lags = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
