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
	_ datasource.DataSource              = (*aclRulesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*aclRulesDataSource)(nil)
)

type aclRulesDataSource struct {
	clientProvider *providerData
}

type aclRulesDataSourceModel struct {
	SiteID    types.String       `tfsdk:"site_id"`
	NameRegex types.String       `tfsdk:"name_regex"`
	Enabled   types.Bool         `tfsdk:"enabled"`
	Type      types.String       `tfsdk:"type"`
	Action    types.String       `tfsdk:"action"`
	ACLRules  []aclRuleItemModel `tfsdk:"acl_rules"`
}

type aclRuleItemModel struct {
	ID                   types.String `tfsdk:"id"`
	Type                 types.String `tfsdk:"type"`
	Enabled              types.Bool   `tfsdk:"enabled"`
	Name                 types.String `tfsdk:"name"`
	Description          types.String `tfsdk:"description"`
	Action               types.String `tfsdk:"action"`
	EnforcingDeviceIDs   types.Set    `tfsdk:"enforcing_device_ids"`
	ProtocolFilter       types.Set    `tfsdk:"protocol_filter"`
	NetworkIDFilter      types.String `tfsdk:"network_id_filter"`
	SourceIPFilter       types.Object `tfsdk:"source_ip_filter"`
	DestinationIPFilter  types.Object `tfsdk:"destination_ip_filter"`
	SourceMACFilter      types.Object `tfsdk:"source_mac_filter"`
	DestinationMACFilter types.Object `tfsdk:"destination_mac_filter"`
	Index                types.Int64  `tfsdk:"index"`
}

func NewACLRulesDataSource() datasource.DataSource {
	return &aclRulesDataSource{}
}

func (d *aclRulesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_acl_rules"
}

func (d *aclRulesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	ipFilterAttrs := map[string]schema.Attribute{
		"type":                    schema.StringAttribute{Computed: true},
		"ip_addresses_or_subnets": schema.SetAttribute{Computed: true, ElementType: types.StringType},
		"network_ids":             schema.SetAttribute{Computed: true, ElementType: types.StringType},
		"ports":                   schema.SetAttribute{Computed: true, ElementType: types.Int64Type},
	}
	macFilterAttrs := map[string]schema.Attribute{
		"type":          schema.StringAttribute{Computed: true},
		"mac_addresses": schema.SetAttribute{Computed: true, ElementType: types.StringType},
		"prefix_length": schema.Int64Attribute{Computed: true},
	}

	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi ACL rules within a site. Optionally filter by `name_regex`, `enabled`, `type`, or `action`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"name_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter ACL rules by `name`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether the ACL rule is enabled.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{aclRuleTypes},
				MarkdownDescription: "Optional case-sensitive ACL rule type filter. Valid values: `IPV4`, `MAC`.",
			},
			"action": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{aclRuleActions},
				MarkdownDescription: "Optional case-sensitive ACL rule action filter. Valid values: `ALLOW`, `BLOCK`.",
			},
			"acl_rules": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched ACL rules sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                     schema.StringAttribute{Computed: true},
						"type":                   schema.StringAttribute{Computed: true},
						"enabled":                schema.BoolAttribute{Computed: true},
						"name":                   schema.StringAttribute{Computed: true},
						"description":            schema.StringAttribute{Computed: true},
						"action":                 schema.StringAttribute{Computed: true},
						"enforcing_device_ids":   schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"protocol_filter":        schema.SetAttribute{Computed: true, ElementType: types.StringType},
						"network_id_filter":      schema.StringAttribute{Computed: true},
						"source_ip_filter":       schema.SingleNestedAttribute{Computed: true, Attributes: ipFilterAttrs},
						"destination_ip_filter":  schema.SingleNestedAttribute{Computed: true, Attributes: ipFilterAttrs},
						"source_mac_filter":      schema.SingleNestedAttribute{Computed: true, Attributes: macFilterAttrs},
						"destination_mac_filter": schema.SingleNestedAttribute{Computed: true, Attributes: macFilterAttrs},
						"index":                  schema.Int64Attribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *aclRulesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *aclRulesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state aclRulesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	nameRegex := compileOptionalRegex(state.NameRegex, "name_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	rules, err := d.clientProvider.client.ListACLRules(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list ACL rules", err.Error())
		return
	}

	sort.Slice(rules, func(i, j int) bool {
		return rules[i].ID < rules[j].ID
	})

	items := make([]aclRuleItemModel, 0, len(rules))
	for i := range rules {
		rule := &rules[i]
		if !matchesOptionalRegex(nameRegex, rule.Name) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, rule.Enabled) {
			continue
		}
		if !matchesOptionalString(state.Type, rule.Type) {
			continue
		}
		if !matchesOptionalString(state.Action, rule.Action) {
			continue
		}

		model, diagnostics := buildACLRuleStateModel(ctx, state.SiteID, rule)
		response.Diagnostics.Append(diagnostics...)
		if response.Diagnostics.HasError() {
			return
		}

		items = append(items, aclRuleItemModel{
			ID:                   model.ID,
			Type:                 model.Type,
			Enabled:              model.Enabled,
			Name:                 model.Name,
			Description:          model.Description,
			Action:               model.Action,
			EnforcingDeviceIDs:   model.EnforcingDeviceIDs,
			ProtocolFilter:       model.ProtocolFilter,
			NetworkIDFilter:      model.NetworkIDFilter,
			SourceIPFilter:       model.SourceIPFilter,
			DestinationIPFilter:  model.DestinationIPFilter,
			SourceMACFilter:      model.SourceMACFilter,
			DestinationMACFilter: model.DestinationMACFilter,
			Index:                model.Index,
		})
	}

	state.ACLRules = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
