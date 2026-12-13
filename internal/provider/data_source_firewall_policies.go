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
	_ datasource.DataSource              = (*firewallPoliciesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*firewallPoliciesDataSource)(nil)
)

type firewallPoliciesDataSource struct {
	clientProvider *providerData
}

type firewallPoliciesDataSourceModel struct {
	SiteID           types.String              `tfsdk:"site_id"`
	NameRegex        types.String              `tfsdk:"name_regex"`
	Enabled          types.Bool                `tfsdk:"enabled"`
	Action           types.String              `tfsdk:"action"`
	FirewallPolicies []firewallPolicyItemModel `tfsdk:"firewall_policies"`
}

type firewallPolicyItemModel struct {
	ID                    types.String `tfsdk:"id"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	Action                types.String `tfsdk:"action"`
	AllowReturnTraffic    types.Bool   `tfsdk:"allow_return_traffic"`
	SourceZoneID          types.String `tfsdk:"source_zone_id"`
	SourceFilter          types.Object `tfsdk:"source_filter"`
	DestinationZoneID     types.String `tfsdk:"destination_zone_id"`
	DestinationFilter     types.Object `tfsdk:"destination_filter"`
	IPVersion             types.String `tfsdk:"ip_version"`
	ProtocolFilter        types.Object `tfsdk:"protocol_filter"`
	ConnectionStateFilter types.Set    `tfsdk:"connection_state_filter"`
	IPSecFilter           types.String `tfsdk:"ipsec_filter"`
	LoggingEnabled        types.Bool   `tfsdk:"logging_enabled"`
	Schedule              types.Object `tfsdk:"schedule"`
	Index                 types.Int64  `tfsdk:"index"`
}

func NewFirewallPoliciesDataSource() datasource.DataSource {
	return &firewallPoliciesDataSource{}
}

func (d *firewallPoliciesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_firewall_policies"
}

func (d *firewallPoliciesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	resourceSchema := &resourceFirewallPolicySchemaHolder{}
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi firewall policies within a site. Optionally filter by `name_regex`, `enabled`, or `action`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter firewall policies by `name`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether the firewall policy is enabled.",
			},
			"action": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{firewallPolicyActions},
				MarkdownDescription: "Optional case-sensitive firewall policy action filter. Valid values: `ALLOW`, `BLOCK`, `REJECT`.",
			},
			"firewall_policies": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched firewall policies sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                      schema.StringAttribute{Computed: true},
						"enabled":                 resourceSchema.enabled(),
						"name":                    schema.StringAttribute{Computed: true},
						"description":             resourceSchema.description(),
						"action":                  resourceSchema.action(),
						"allow_return_traffic":    resourceSchema.allowReturnTraffic(),
						"source_zone_id":          resourceSchema.sourceZoneID(),
						"source_filter":           resourceSchema.sourceFilter(),
						"destination_zone_id":     resourceSchema.destinationZoneID(),
						"destination_filter":      resourceSchema.destinationFilter(),
						"ip_version":              resourceSchema.ipVersion(),
						"protocol_filter":         resourceSchema.protocolFilter(),
						"connection_state_filter": resourceSchema.connectionStateFilter(),
						"ipsec_filter":            resourceSchema.ipsecFilter(),
						"logging_enabled":         resourceSchema.loggingEnabled(),
						"schedule":                resourceSchema.schedule(),
						"index":                   resourceSchema.index(),
					},
				},
			},
		},
	}
}

func (d *firewallPoliciesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *firewallPoliciesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state firewallPoliciesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	policies, err := d.clientProvider.client.ListFirewallPolicies(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list firewall policies", err.Error())
		return
	}

	sort.Slice(policies, func(i, j int) bool {
		return policies[i].ID < policies[j].ID
	})

	items := make([]firewallPolicyItemModel, 0, len(policies))
	for i := range policies {
		policy := &policies[i]
		if !matchesOptionalRegex(nameRegex, policy.Name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, policy.Enabled) {
			continue
		}
		actionType := ""
		if policy.Action != nil {
			actionType = policy.Action.Type
		}
		if !matchesOptionalString(state.Action, actionType) {
			continue
		}

		model, diagnostics := buildFirewallPolicyStateModel(ctx, state.SiteID, policy)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, firewallPolicyItemModel{
			ID:                    model.ID,
			Enabled:               model.Enabled,
			Name:                  model.Name,
			Description:           model.Description,
			Action:                model.Action,
			AllowReturnTraffic:    model.AllowReturnTraffic,
			SourceZoneID:          model.SourceZoneID,
			SourceFilter:          model.SourceFilter,
			DestinationZoneID:     model.DestinationZoneID,
			DestinationFilter:     model.DestinationFilter,
			IPVersion:             model.IPVersion,
			ProtocolFilter:        model.ProtocolFilter,
			ConnectionStateFilter: model.ConnectionStateFilter,
			IPSecFilter:           model.IPsecFilter,
			LoggingEnabled:        model.LoggingEnabled,
			Schedule:              model.Schedule,
			Index:                 model.Index,
		})
	}

	state.FirewallPolicies = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
