package provider

import (
	"context"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = (*devicesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*devicesDataSource)(nil)
)

type devicesDataSource struct {
	clientProvider *providerData
}

type devicesDataSourceModel struct {
	SiteID          types.String      `tfsdk:"site_id"`
	NameRegex       types.String      `tfsdk:"name_regex"`
	RequiredFeature types.String      `tfsdk:"required_feature"`
	State           types.String      `tfsdk:"state"`
	Devices         []deviceItemModel `tfsdk:"devices"`
}

type deviceItemModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	MacAddress        types.String `tfsdk:"mac_address"`
	Model             types.String `tfsdk:"model"`
	IPAddress         types.String `tfsdk:"ip_address"`
	State             types.String `tfsdk:"state"`
	Supported         types.Bool   `tfsdk:"supported"`
	FirmwareUpdatable types.Bool   `tfsdk:"firmware_updatable"`
	FirmwareVersion   types.String `tfsdk:"firmware_version"`
	Features          types.Set    `tfsdk:"features"`
	Interfaces        types.Set    `tfsdk:"interfaces"`
}

func NewDevicesDataSource() datasource.DataSource {
	return &devicesDataSource{}
}

func (d *devicesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_devices"
}

func (d *devicesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List adopted UniFi devices within a site. Optionally filter by `name_regex`, `required_feature`, or `state`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter devices by `name`.",
			},
			"required_feature": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{deviceFeatures},
				MarkdownDescription: "Optional case-sensitive device feature that must be present on matched devices. Valid values: `switching`, `accessPoint`, `gateway`.",
			},
			"state": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{deviceStates},
				MarkdownDescription: "Optional case-sensitive device state filter. Valid values: `ONLINE`, `OFFLINE`, `PENDING_ADOPTION`, `UPDATING`, `GETTING_READY`, `ADOPTING`, `DELETING`, `CONNECTION_INTERRUPTED`, `ISOLATED`, `U5G_INCORRECT_TOPOLOGY`.",
			},
			"devices": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched devices sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                 schema.StringAttribute{Computed: true},
						"name":               schema.StringAttribute{Computed: true},
						"mac_address":        schema.StringAttribute{Computed: true},
						"model":              schema.StringAttribute{Computed: true},
						"ip_address":         schema.StringAttribute{Computed: true},
						"state":              schema.StringAttribute{Computed: true},
						"supported":          schema.BoolAttribute{Computed: true},
						"firmware_updatable": schema.BoolAttribute{Computed: true},
						"firmware_version":   schema.StringAttribute{Computed: true},
						"features":           schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"interfaces":         schema.SetAttribute{Computed: true, ElementType: types.StringType},
					},
				},
			},
		},
	}
}

func (d *devicesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *devicesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state devicesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	devices, err := d.clientProvider.client.ListDevices(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list UniFi devices", err.Error())
		return
	}

	sort.Slice(devices, func(i, j int) bool {
		return devices[i].ID < devices[j].ID
	})

	requiredFeature := ""
	if !state.RequiredFeature.IsNull() && !state.RequiredFeature.IsUnknown() {
		requiredFeature = strings.TrimSpace(state.RequiredFeature.ValueString())
	}

	items := make([]deviceItemModel, 0, len(devices))
	for _, device := range devices {
		if !matchesOptionalRegex(nameRegex, device.Name) {
			continue
		}
		if requiredFeature != "" && !deviceHasFeature(device, requiredFeature) {
			continue
		}
		if !matchesOptionalString(state.State, device.State) {
			continue
		}

		var diagnostics diag.Diagnostics
		features, diagnostics := stringSetValue(ctx, device.Features)
		response.Diagnostics.Append(diagnostics...)
		interfaces, diagnostics := stringSetValue(ctx, device.Interfaces)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, deviceItemModel{
			ID:                types.StringValue(device.ID),
			Name:              types.StringValue(device.Name),
			MacAddress:        types.StringValue(device.MacAddress),
			Model:             types.StringValue(device.Model),
			IPAddress:         types.StringValue(device.IPAddress),
			State:             types.StringValue(device.State),
			Supported:         types.BoolValue(device.Supported),
			FirmwareUpdatable: types.BoolValue(device.FirmwareUpdatable),
			FirmwareVersion:   nullableString(device.FirmwareVersion),
			Features:          features,
			Interfaces:        interfaces,
		})
	}

	state.Devices = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
