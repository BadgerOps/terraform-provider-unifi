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
	_ datasource.DataSource              = (*dnsPoliciesDataSource)(nil)
	_ datasource.DataSourceWithConfigure = (*dnsPoliciesDataSource)(nil)
)

type dnsPoliciesDataSource struct {
	clientProvider *providerData
}

type dnsPoliciesDataSourceModel struct {
	SiteID      types.String         `tfsdk:"site_id"`
	DomainRegex types.String         `tfsdk:"domain_regex"`
	Enabled     types.Bool           `tfsdk:"enabled"`
	Type        types.String         `tfsdk:"type"`
	DNSPolicies []dnsPolicyItemModel `tfsdk:"dns_policies"`
}

type dnsPolicyItemModel struct {
	ID               types.String `tfsdk:"id"`
	Type             types.String `tfsdk:"type"`
	Enabled          types.Bool   `tfsdk:"enabled"`
	Domain           types.String `tfsdk:"domain"`
	IPv4Address      types.String `tfsdk:"ipv4_address"`
	IPv6Address      types.String `tfsdk:"ipv6_address"`
	TargetDomain     types.String `tfsdk:"target_domain"`
	MailServerDomain types.String `tfsdk:"mail_server_domain"`
	Priority         types.Int64  `tfsdk:"priority"`
	Text             types.String `tfsdk:"text"`
	ServerDomain     types.String `tfsdk:"server_domain"`
	Service          types.String `tfsdk:"service"`
	Protocol         types.String `tfsdk:"protocol"`
	Port             types.Int64  `tfsdk:"port"`
	Weight           types.Int64  `tfsdk:"weight"`
	IPAddress        types.String `tfsdk:"ip_address"`
	TTLSeconds       types.Int64  `tfsdk:"ttl_seconds"`
}

func NewDNSPoliciesDataSource() datasource.DataSource {
	return &dnsPoliciesDataSource{}
}

func (d *dnsPoliciesDataSource) Metadata(_ context.Context, request datasource.MetadataRequest, response *datasource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dns_policies"
}

func (d *dnsPoliciesDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, response *datasource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "List UniFi DNS policies within a site. Optionally filter by `domain_regex`, `enabled`, or `type`. Results are sorted deterministically by `id`.",
		Attributes: map[string]schema.Attribute{
			"site_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Site UUID.",
			},
			"domain_regex": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{validRegexValidator{}},
				MarkdownDescription: "Optional regular expression to filter DNS policies by `domain`.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Optional filter for whether the DNS policy is enabled.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{dnsPolicyTypes},
				MarkdownDescription: "Optional case-sensitive DNS policy type filter. Valid values: `A_RECORD`, `AAAA_RECORD`, `CNAME_RECORD`, `MX_RECORD`, `TXT_RECORD`, `SRV_RECORD`, `FORWARD_DOMAIN`.",
			},
			"dns_policies": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matched DNS policies sorted by `id`.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                 schema.StringAttribute{Computed: true},
						"type":               schema.StringAttribute{Computed: true},
						"enabled":            schema.BoolAttribute{Computed: true},
						"domain":             schema.StringAttribute{Computed: true},
						"ipv4_address":       schema.StringAttribute{Computed: true},
						"ipv6_address":       schema.StringAttribute{Computed: true},
						"target_domain":      schema.StringAttribute{Computed: true},
						"mail_server_domain": schema.StringAttribute{Computed: true},
						"priority":           schema.Int64Attribute{Computed: true},
						"text":               schema.StringAttribute{Computed: true},
						"server_domain":      schema.StringAttribute{Computed: true},
						"service":            schema.StringAttribute{Computed: true},
						"protocol":           schema.StringAttribute{Computed: true},
						"port":               schema.Int64Attribute{Computed: true},
						"weight":             schema.Int64Attribute{Computed: true},
						"ip_address":         schema.StringAttribute{Computed: true},
						"ttl_seconds":        schema.Int64Attribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *dnsPoliciesDataSource) Configure(_ context.Context, request datasource.ConfigureRequest, response *datasource.ConfigureResponse) {
	d.clientProvider = configureDataSource(request, response)
}

func (d *dnsPoliciesDataSource) Read(ctx context.Context, request datasource.ReadRequest, response *datasource.ReadResponse) {
	var state dnsPoliciesDataSourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	domainRegex := compileOptionalRegex(state.DomainRegex, "domain_regex", &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	policies, err := d.clientProvider.client.ListDNSPolicies(ctx, state.SiteID.ValueString())
	if err != nil {
		response.Diagnostics.AddError("Unable to list DNS policies", err.Error())
		return
	}

	sort.Slice(policies, func(i, j int) bool {
		return policies[i].ID < policies[j].ID
	})

	items := make([]dnsPolicyItemModel, 0, len(policies))
	for _, policy := range policies {
		domain := ""
		if policy.Domain != nil {
			domain = *policy.Domain
		}
		if !matchesOptionalRegex(domainRegex, domain) {
			continue
		}
		if !matchesOptionalBool(state.Enabled, policy.Enabled) {
			continue
		}
		if !matchesOptionalString(state.Type, policy.Type) {
			continue
		}

		items = append(items, dnsPolicyItemModel{
			ID:               types.StringValue(policy.ID),
			Type:             types.StringValue(policy.Type),
			Enabled:          types.BoolValue(policy.Enabled),
			Domain:           nullableString(policy.Domain),
			IPv4Address:      nullableString(policy.IPv4Address),
			IPv6Address:      nullableString(policy.IPv6Address),
			TargetDomain:     nullableString(policy.TargetDomain),
			MailServerDomain: nullableString(policy.MailServerDomain),
			Priority:         nullableInt64(policy.Priority),
			Text:             nullableString(policy.Text),
			ServerDomain:     nullableString(policy.ServerDomain),
			Service:          nullableString(policy.Service),
			Protocol:         nullableString(policy.Protocol),
			Port:             nullableInt64(policy.Port),
			Weight:           nullableInt64(policy.Weight),
			IPAddress:        nullableString(policy.IPAddress),
			TTLSeconds:       nullableInt64(policy.TTLSeconds),
		})
	}

	state.DNSPolicies = items
	setStateIfNoError(ctx, &response.State, &response.Diagnostics, &state)
}
