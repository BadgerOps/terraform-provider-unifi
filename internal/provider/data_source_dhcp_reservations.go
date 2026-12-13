package provider

import (
	"context"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func hasDHCPReservationFixedIP(reservation client.DHCPReservation) bool {
	return reservation.FixedIP != nil && strings.TrimSpace(*reservation.FixedIP) != ""
}

var (
	_ datasource.DataSource              = (*dhcpReservationsDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*dhcpReservationsDataSource)(nil)
)

type dhcpReservationsDataSource struct {
	clientProvider *providerData
}

type dhcpReservationsDataSourceModel struct {
	SiteID           types.String               `tfsdk:"site_id"`
	NameRegex        types.String               `tfsdk:"name_regex"`
	Enabled          types.Bool                 `tfsdk:"enabled"`
	DHCPReservations []dhcpReservationItemModel `tfsdk:"dhcp_reservations"`
}

type dhcpReservationItemModel struct {
	ID                        types.String `tfsdk:"id"`
	MACAddress                types.String `tfsdk:"mac_address"`
	FixedIP                   types.String `tfsdk:"fixed_ip"`
	Enabled                   types.Bool   `tfsdk:"enabled"`
	Name                      types.String `tfsdk:"name"`
	Hostname                  types.String `tfsdk:"hostname"`
	LastIP                    types.String `tfsdk:"last_ip"`
	LastConnectionNetworkName types.String `tfsdk:"last_connection_network_name"`
}

func NewDHCPReservationsDataSource() datasource.DataSource {
	return &dhcpReservationsDataSource{}
}

func (d *dhcpReservationsDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dhcp_reservations"
}

func (d *dhcpReservationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi client DHCP reservation records within a site using the legacy local Network API. Ordinary client records without a `fixed_ip` are omitted, while disabled reservations that still have a `fixed_ip` remain listed. Optionally filter by `name_regex` or `enabled`. Results are sorted deterministically by normalized `mac_address`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Integration site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter records by `name`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether a fixed IP reservation is enabled.",
			},
			"dhcp_reservations": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched DHCP reservation records sorted by normalized `mac_address`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                           schema.StringAttribute{Computed: true, MarkdownDescription: "Composite identifier in the form `<site_id>/<mac_address>`."},
						"mac_address":                  schema.StringAttribute{Computed: true},
						"fixed_ip":                     schema.StringAttribute{Computed: true},
						"enabled":                      schema.BoolAttribute{Computed: true},
						"name":                         schema.StringAttribute{Computed: true},
						"hostname":                     schema.StringAttribute{Computed: true},
						"last_ip":                      schema.StringAttribute{Computed: true},
						"last_connection_network_name": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *dhcpReservationsDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *dhcpReservationsDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state dhcpReservationsDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	reservations, err := d.clientProvider.client.ListDHCPReservations(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list DHCP reservations", err.Error())
		return
	}

	sort.Slice(reservations, func(i, j int) bool {
		return normalizeMACAddress(reservations[i].MACAddress) < normalizeMACAddress(reservations[j].MACAddress)
	})

	items := make([]dhcpReservationItemModel, 0, len(reservations))
	for _, reservation := range reservations {
		if !hasDHCPReservationFixedIP(reservation) {
			continue
		}
		name := ""
		if reservation.Name != nil {
			name = *reservation.Name
		}
		if !matchesOptionalRegex(nameRegex, name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, reservation.Enabled) {
			continue
		}

		mac := normalizeMACAddress(reservation.MACAddress)
		items = append(items, dhcpReservationItemModel{
			ID:                        types.StringValue(dhcpReservationResourceID(state.SiteID.ValueString(), mac)),
			MACAddress:                types.StringValue(mac),
			FixedIP:                   nullableString(reservation.FixedIP),
			Enabled:                   types.BoolValue(reservation.Enabled),
			Name:                      nullableString(reservation.Name),
			Hostname:                  nullableString(reservation.Hostname),
			LastIP:                    nullableString(reservation.LastIP),
			LastConnectionNetworkName: nullableString(reservation.LastConnectionNetworkName),
		})
	}

	state.DHCPReservations = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
