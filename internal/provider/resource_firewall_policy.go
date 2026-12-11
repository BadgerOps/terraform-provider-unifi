package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ resource.Resource                   = (*firewallPolicyResource)(nil)
	_ resource.ResourceWithConfigure      = (*firewallPolicyResource)(nil)
	_ resource.ResourceWithImportState    = (*firewallPolicyResource)(nil)
	_ resource.ResourceWithValidateConfig = (*firewallPolicyResource)(nil)
)

var (
	firewallPolicyActions          = stringOneOf{"ALLOW", "BLOCK", "REJECT"}
	firewallPolicyIPVersions       = stringOneOf{"IPV4", "IPV6", "IPV4_AND_IPV6"}
	firewallPolicyProtocolTypes    = stringOneOf{"NAMED_PROTOCOL", "PROTOCOL_NUMBER", "PRESET"}
	firewallPolicyConnectionStates = stringSetOneOf{"NEW", "INVALID", "ESTABLISHED", "RELATED"}
	firewallPolicyIPsecFilters     = stringOneOf{"MATCH_ENCRYPTED", "MATCH_NOT_ENCRYPTED"}
	firewallPolicyScheduleModes    = stringOneOf{"EVERY_DAY", "EVERY_WEEK", "ONE_TIME_ONLY", "CUSTOM"}
	firewallPolicyPortFilterTypes  = stringOneOf{"PORTS", "TRAFFIC_MATCHING_LIST"}
	firewallPolicySourceTypes      = stringOneOf{"PORT", "NETWORK", "MAC_ADDRESS", "IP_ADDRESS", "IPV6_IID", "REGION", "VPN_SERVER", "SITE_TO_SITE_VPN_TUNNEL"}
	firewallPolicyDestinationTypes = stringOneOf{"PORT", "NETWORK", "IP_ADDRESS", "IPV6_IID", "REGION", "VPN_SERVER", "SITE_TO_SITE_VPN_TUNNEL", "DOMAIN", "APPLICATION", "APPLICATION_CATEGORY"}
)

type firewallPolicyResource struct {
	providerData *providerData
}

func NewFirewallPolicyResource() resource.Resource {
	return &firewallPolicyResource{}
}

func (r *firewallPolicyResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_firewall_policy"
}

func (r *firewallPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi firewall policy.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the firewall policy. Changing the site replaces the firewall policy.",
			},
			"enabled":     schema.BoolAttribute{Required: true},
			"name":        schema.StringAttribute{Required: true, Validators: []validator.String{stringNotEmpty{}}},
			"description": schema.StringAttribute{Optional: true},
			"action": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{firewallPolicyActions},
				MarkdownDescription: "Policy action. Supported values: `ALLOW`, `BLOCK`, `REJECT`.",
			},
			"allow_return_traffic": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Required when `action` is `ALLOW`. Creates the derived reverse policy to allow return traffic. Set this explicitly to `true` or `false` because current UniFi controller builds may reject `ALLOW` rules when the field is omitted.",
			},
			"source_zone_id":      schema.StringAttribute{Required: true, Validators: []validator.String{stringNotEmpty{}}},
			"source_filter":       firewallPolicyEndpointFilterSchema("source"),
			"destination_zone_id": schema.StringAttribute{Required: true, Validators: []validator.String{stringNotEmpty{}}},
			"destination_filter":  firewallPolicyEndpointFilterSchema("destination"),
			"ip_version": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{firewallPolicyIPVersions},
				MarkdownDescription: "IP version scope. Supported values: `IPV4`, `IPV6`, `IPV4_AND_IPV6`.",
			},
			"protocol_filter": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Optional protocol filter nested under `ip_version`.",
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						Validators:          []validator.String{firewallPolicyProtocolTypes},
						MarkdownDescription: "Supported values: `NAMED_PROTOCOL`, `PROTOCOL_NUMBER`, `PRESET`.",
					},
					"named_protocol": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Named protocol when `type` is `NAMED_PROTOCOL`. Current UniFi controller builds reliably accept `ICMP` here. For TCP/UDP service rules, prefer `type = PRESET` with `preset_name = \"TCP_UDP\"` plus a nested destination `port_filter`.",
					},
					"match_opposite": schema.BoolAttribute{
						Optional:            true,
						MarkdownDescription: "When true, match all protocols except the selected one. Used by `NAMED_PROTOCOL` and `PROTOCOL_NUMBER`.",
					},
					"protocol_number": schema.Int64Attribute{
						Optional:            true,
						Validators:          []validator.Int64{int64Between{min: 0, max: 255}},
						MarkdownDescription: "IANA protocol number when `type` is `PROTOCOL_NUMBER`.",
					},
					"preset_name": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Preset name when `type` is `PRESET`. Current controller preset is `TCP_UDP`.",
					},
				},
			},
			"connection_state_filter": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				Validators:          []validator.Set{firewallPolicyConnectionStates},
				MarkdownDescription: "Optional connection state filter values: `NEW`, `INVALID`, `ESTABLISHED`, `RELATED`.",
			},
			"ipsec_filter": schema.StringAttribute{
				Optional:            true,
				Validators:          []validator.String{firewallPolicyIPsecFilters},
				MarkdownDescription: "Optional IPsec traffic filter. Supported values: `MATCH_ENCRYPTED`, `MATCH_NOT_ENCRYPTED`.",
			},
			"logging_enabled": schema.BoolAttribute{Required: true},
			"schedule": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Optional schedule configuration.",
				Attributes: map[string]schema.Attribute{
					"mode": schema.StringAttribute{
						Required:            true,
						Validators:          []validator.String{firewallPolicyScheduleModes},
						MarkdownDescription: "Supported values: `EVERY_DAY`, `EVERY_WEEK`, `ONE_TIME_ONLY`, `CUSTOM`.",
					},
					"start_time": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Start time in `HH:MM` format.",
					},
					"stop_time": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Stop time in `HH:MM` format.",
					},
					"repeat_on_days": schema.SetAttribute{
						Optional:            true,
						ElementType:         types.StringType,
						MarkdownDescription: "Days used by `EVERY_WEEK` and `CUSTOM` modes.",
					},
					"date": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Date in `YYYY-MM-DD` format for `ONE_TIME_ONLY` mode.",
					},
					"start_date": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Start date in `YYYY-MM-DD` format for `CUSTOM` mode.",
					},
					"stop_date": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: "Stop date in `YYYY-MM-DD` format for `CUSTOM` mode.",
					},
				},
			},
			"index": schema.Int64Attribute{
				Computed:            true,
				MarkdownDescription: "Controller-assigned firewall policy ordering index: the policy's position within its zone pair. Unknown in the plan of any change, because the controller renumbers a zone pair when one of its policies is created, deleted or moved.",
			},
		},
	}
}

func firewallPolicyEndpointFilterSchema(side string) schema.Attribute {
	endpointTypes := firewallPolicyDestinationTypes
	if side == "source" {
		endpointTypes = firewallPolicySourceTypes
	}
	return schema.SingleNestedAttribute{
		Optional:            true,
		MarkdownDescription: fmt.Sprintf("Optional %s traffic filter.", side),
		Attributes: map[string]schema.Attribute{
			"type": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{endpointTypes},
				MarkdownDescription: firewallPolicyEndpointTypeDescription(side),
			},
			"network_ids": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
			},
			"network_match_opposite": schema.BoolAttribute{
				Optional: true,
			},
			"mac_address": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Additional source MAC address selector. Only valid for source `NETWORK`, `IP_ADDRESS`, and `IPV6_IID` filters.",
			},
			"mac_addresses": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "MAC address set for `MAC_ADDRESS` source filters.",
			},
			"ip_addresses": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "IP addresses, CIDR subnets, or address ranges for `IP_ADDRESS` filters.",
			},
			"ip_address_match_opposite": schema.BoolAttribute{
				Optional: true,
			},
			"ip_address_traffic_matching_list_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Traffic matching list UUID for `IP_ADDRESS` filters.",
			},
			"ipv6_iid": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "IPv6 IID filter value for `IPV6_IID` filters.",
			},
			"ipv6_iid_match_opposite": schema.BoolAttribute{
				Optional: true,
			},
			"region_codes": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "ISO 3166-1 alpha-2 country codes for `REGION` filters.",
			},
			"vpn_server_ids": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "VPN server UUIDs for `VPN_SERVER` filters.",
			},
			"vpn_server_match_opposite": schema.BoolAttribute{
				Optional: true,
			},
			"site_to_site_vpn_tunnel_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Site-to-site VPN tunnel UUID for `SITE_TO_SITE_VPN_TUNNEL` filters.",
			},
			"domains": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Domain list for destination `DOMAIN` filters.",
			},
			"application_ids": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.Int64Type,
				MarkdownDescription: "DPI application IDs for destination `APPLICATION` filters.",
			},
			"application_category_ids": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.Int64Type,
				MarkdownDescription: "DPI category IDs for destination `APPLICATION_CATEGORY` filters.",
			},
			"port_filter": schema.SingleNestedAttribute{
				Optional:            true,
				MarkdownDescription: "Optional nested port filter. `PORT` endpoint filters require this block.",
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						Validators:          []validator.String{firewallPolicyPortFilterTypes},
						MarkdownDescription: "Supported values: `PORTS`, `TRAFFIC_MATCHING_LIST`.",
					},
					"match_opposite": schema.BoolAttribute{
						Optional: true,
						Computed: true,
						Default:  booldefault.StaticBool(false),
					},
					"ports": schema.SetAttribute{
						Optional:    true,
						ElementType: types.StringType,
					},
					"traffic_matching_list_id": schema.StringAttribute{
						Optional: true,
					},
				},
			},
		},
	}
}

func firewallPolicyEndpointFilterComputedSchema(side string) schema.Attribute {
	return schema.SingleNestedAttribute{
		Computed:            true,
		MarkdownDescription: fmt.Sprintf("Resolved %s traffic filter.", side),
		Attributes: map[string]schema.Attribute{
			"type":                                schema.StringAttribute{Computed: true},
			"network_ids":                         schema.SetAttribute{Computed: true, ElementType: types.StringType},
			"network_match_opposite":              schema.BoolAttribute{Computed: true},
			"mac_address":                         schema.StringAttribute{Computed: true},
			"mac_addresses":                       schema.SetAttribute{Computed: true, ElementType: types.StringType},
			"ip_addresses":                        schema.SetAttribute{Computed: true, ElementType: types.StringType},
			"ip_address_match_opposite":           schema.BoolAttribute{Computed: true},
			"ip_address_traffic_matching_list_id": schema.StringAttribute{Computed: true},
			"ipv6_iid":                            schema.StringAttribute{Computed: true},
			"ipv6_iid_match_opposite":             schema.BoolAttribute{Computed: true},
			"region_codes":                        schema.SetAttribute{Computed: true, ElementType: types.StringType},
			"vpn_server_ids":                      schema.SetAttribute{Computed: true, ElementType: types.StringType},
			"vpn_server_match_opposite":           schema.BoolAttribute{Computed: true},
			"site_to_site_vpn_tunnel_id":          schema.StringAttribute{Computed: true},
			"domains":                             schema.SetAttribute{Computed: true, ElementType: types.StringType},
			"application_ids":                     schema.SetAttribute{Computed: true, ElementType: types.Int64Type},
			"application_category_ids":            schema.SetAttribute{Computed: true, ElementType: types.Int64Type},
			"port_filter": schema.SingleNestedAttribute{
				Computed: true,
				Attributes: map[string]schema.Attribute{
					"type":                     schema.StringAttribute{Computed: true},
					"match_opposite":           schema.BoolAttribute{Computed: true},
					"ports":                    schema.SetAttribute{Computed: true, ElementType: types.StringType},
					"traffic_matching_list_id": schema.StringAttribute{Computed: true},
				},
			},
		},
	}
}

func firewallPolicyEndpointTypeDescription(side string) string {
	if side == "source" {
		return "Supported values: `PORT`, `NETWORK`, `MAC_ADDRESS`, `IP_ADDRESS`, `IPV6_IID`, `REGION`, `VPN_SERVER`, `SITE_TO_SITE_VPN_TUNNEL`."
	}
	return "Supported values: `PORT`, `NETWORK`, `IP_ADDRESS`, `IPV6_IID`, `REGION`, `VPN_SERVER`, `SITE_TO_SITE_VPN_TUNNEL`, `DOMAIN`, `APPLICATION`, `APPLICATION_CATEGORY`."
}

func (r *firewallPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *firewallPolicyResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config firewallPolicyModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateFirewallPolicyModel(ctx, config, &response.Diagnostics)
}

func (r *firewallPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan firewallPolicyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateFirewallPolicyModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiPolicy := expandFirewallPolicy(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	created, err := r.providerData.client.CreateFirewallPolicy(ctx, plan.SiteID.ValueString(), apiPolicy)
	if err != nil {
		response.Diagnostics.AddError("Unable to create firewall policy", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, created)
}

func (r *firewallPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state firewallPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	firewallPolicy, err := r.providerData.client.GetFirewallPolicy(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			response.State.RemoveResource(ctx)
			return
		}
		response.Diagnostics.AddError("Unable to read firewall policy", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, firewallPolicy)
}

func (r *firewallPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan firewallPolicyModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	var state firewallPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateFirewallPolicyModel(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiPolicy := expandFirewallPolicy(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	updated, err := r.providerData.client.UpdateFirewallPolicy(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), apiPolicy)
	if err != nil {
		response.Diagnostics.AddError("Unable to update firewall policy", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, updated)
}

func (r *firewallPolicyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state firewallPolicyModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteFirewallPolicy(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		response.Diagnostics.AddError("Unable to delete firewall policy", err.Error())
	}
}

func (r *firewallPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	importCompositeID(ctx, request, response)
}

func validateFirewallPolicyModel(ctx context.Context, plan firewallPolicyModel, diags *diag.Diagnostics) {
	validateFirewallPolicyBase(plan, diags)
	validateFirewallPolicyEndpointFilter(ctx, "source", plan.SourceFilter, path.Root("source_filter"), diags)
	validateFirewallPolicyEndpointFilter(ctx, "destination", plan.DestinationFilter, path.Root("destination_filter"), diags)
	validateFirewallPolicyProtocolFilter(ctx, plan.ProtocolFilter, path.Root("protocol_filter"), diags)
	validateFirewallPolicySchedule(ctx, plan.Schedule, path.Root("schedule"), diags)
}

func validateFirewallPolicyBase(plan firewallPolicyModel, diags *diag.Diagnostics) {
	if isKnownValue(plan.Action) {
		action := plan.Action.ValueString()
		switch action {
		case "ALLOW", "BLOCK", "REJECT":
			if action != "ALLOW" && isKnownValue(plan.AllowReturnTraffic) {
				diags.AddAttributeError(path.Root("allow_return_traffic"), "Invalid firewall policy configuration", "allow_return_traffic is only valid when action is ALLOW")
			}
			if action == "ALLOW" && plan.AllowReturnTraffic.IsNull() {
				diags.AddAttributeError(path.Root("allow_return_traffic"), "Invalid firewall policy configuration", "allow_return_traffic must be set explicitly when action is ALLOW")
			}
		default:
			diags.AddAttributeError(path.Root("action"), "Invalid firewall policy action", "action must be one of ALLOW, BLOCK, or REJECT")
		}
	}

	if isKnownValue(plan.IPVersion) {
		switch plan.IPVersion.ValueString() {
		case "IPV4", "IPV6", "IPV4_AND_IPV6":
		default:
			diags.AddAttributeError(path.Root("ip_version"), "Invalid IP version", "ip_version must be one of IPV4, IPV6, or IPV4_AND_IPV6")
		}
	}

	if isKnownValue(plan.IPsecFilter) {
		switch plan.IPsecFilter.ValueString() {
		case "MATCH_ENCRYPTED", "MATCH_NOT_ENCRYPTED":
		default:
			diags.AddAttributeError(path.Root("ipsec_filter"), "Invalid IPsec filter", "ipsec_filter must be one of MATCH_ENCRYPTED or MATCH_NOT_ENCRYPTED")
		}
	}
}

func validateFirewallPolicyEndpointFilter(ctx context.Context, side string, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	model, err := decodeFirewallPolicyEndpointFilter(ctx, value, at.String())
	if err != nil {
		diags.AddAttributeError(at, "Invalid firewall policy filter", err.Error())
		return
	}

	validateFirewallPolicyPortFilter(ctx, model.PortFilter, at.AtName("port_filter"), diags)

	if !isKnownValue(model.Type) {
		return
	}

	switch model.Type.ValueString() {
	case "PORT":
		if model.PortFilter.IsNull() {
			diags.AddAttributeError(at.AtName("port_filter"), "Missing required attribute", fmt.Sprintf("%s.port_filter is required when %s.type is PORT", at.String(), at.String()))
		}
	case "NETWORK":
		validateFirewallPolicyRequiredSet(model.NetworkIDs, at.AtName("network_ids"), "NETWORK", diags)
	case "MAC_ADDRESS":
		if side != "source" {
			diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy filter", "destination_filter.type cannot be MAC_ADDRESS")
		}
		validateFirewallPolicyRequiredSet(model.MACAddresses, at.AtName("mac_addresses"), "MAC_ADDRESS", diags)
	case "IP_ADDRESS":
		validateFirewallPolicyIPAddressFilter(model, at, diags)
	case "IPV6_IID":
		validateFirewallPolicyRequiredString(model.IPv6IID, at.AtName("ipv6_iid"), "IPV6_IID", diags)
	case "REGION":
		validateFirewallPolicyRequiredSet(model.RegionCodes, at.AtName("region_codes"), "REGION", diags)
	case "VPN_SERVER":
		validateFirewallPolicyRequiredSet(model.VPNServerIDs, at.AtName("vpn_server_ids"), "VPN_SERVER", diags)
	case "SITE_TO_SITE_VPN_TUNNEL":
		validateFirewallPolicyRequiredString(model.SiteToSiteVPNTunnelID, at.AtName("site_to_site_vpn_tunnel_id"), "SITE_TO_SITE_VPN_TUNNEL", diags)
	default:
		validateFirewallPolicyDestinationEndpointFilter(side, model, at, diags)
	}
}

func validateFirewallPolicyDestinationEndpointFilter(side string, model firewallPolicyEndpointFilterModel, at path.Path, diags *diag.Diagnostics) {
	filterType := model.Type.ValueString()
	switch filterType {
	case "DOMAIN":
		if side != "destination" {
			diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy filter", "source_filter.type cannot be DOMAIN")
		}
		validateFirewallPolicyRequiredSet(model.Domains, at.AtName("domains"), filterType, diags)
	case "APPLICATION":
		if side != "destination" {
			diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy filter", "source_filter.type cannot be APPLICATION")
		}
		validateFirewallPolicyRequiredSet(model.ApplicationIDs, at.AtName("application_ids"), filterType, diags)
	case "APPLICATION_CATEGORY":
		if side != "destination" {
			diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy filter", "source_filter.type cannot be APPLICATION_CATEGORY")
		}
		validateFirewallPolicyRequiredSet(model.ApplicationCategoryIDs, at.AtName("application_category_ids"), filterType, diags)
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy filter", fmt.Sprintf("%s.type %q is not supported", at.String(), filterType))
	}
}

func validateFirewallPolicyRequiredSet(value types.Set, at path.Path, filterType string, diags *diag.Diagnostics) {
	if value.IsUnknown() {
		return
	}
	if value.IsNull() || len(value.Elements()) == 0 {
		diags.AddAttributeError(at, "Missing required attribute", fmt.Sprintf("%s must contain at least one value when type is %s", at.String(), filterType))
	}
}

func validateFirewallPolicyRequiredString(value types.String, at path.Path, filterType string, diags *diag.Diagnostics) {
	if value.IsUnknown() {
		return
	}
	if value.IsNull() || value.ValueString() == "" {
		diags.AddAttributeError(at, "Missing required attribute", fmt.Sprintf("%s is required when type is %s", at.String(), filterType))
	}
}

func validateFirewallPolicyIPAddressFilter(model firewallPolicyEndpointFilterModel, at path.Path, diags *diag.Diagnostics) {
	if model.IPAddresses.IsUnknown() || model.IPAddressTrafficMatchingListID.IsUnknown() {
		return
	}

	hasIPs := !model.IPAddresses.IsNull() && len(model.IPAddresses.Elements()) > 0
	hasList := !model.IPAddressTrafficMatchingListID.IsNull() && model.IPAddressTrafficMatchingListID.ValueString() != ""

	if !hasIPs && !hasList {
		diags.AddAttributeError(at, "Invalid firewall policy filter", fmt.Sprintf("%s.ip_addresses or %s.ip_address_traffic_matching_list_id must be set when type is IP_ADDRESS", at.String(), at.String()))
		return
	}
	if hasIPs && hasList {
		diags.AddAttributeError(at, "Invalid firewall policy filter", fmt.Sprintf("%s.ip_addresses and %s.ip_address_traffic_matching_list_id cannot both be set", at.String(), at.String()))
		return
	}
	if hasIPs {
		knownIPs := knownStringSetValues(model.IPAddresses)
		if len(knownIPs) > 0 {
			if _, err := expandGenericIPMatches(knownIPs); err != nil {
				diags.AddAttributeError(at.AtName("ip_addresses"), "Invalid firewall policy filter", err.Error())
			}
		}
	}
}

func validateFirewallPolicyPortFilter(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	model, err := decodeFirewallPolicyPortFilter(ctx, value, at.String())
	if err != nil {
		diags.AddAttributeError(at, "Invalid firewall policy port filter", err.Error())
		return
	}
	if !isKnownValue(model.Type) {
		return
	}

	switch model.Type.ValueString() {
	case "PORTS":
		if !model.Ports.IsUnknown() {
			knownPorts := knownStringSetValues(model.Ports)
			if len(knownPorts) > 0 {
				if _, err := expandPortMatches(knownPorts); err != nil {
					diags.AddAttributeError(at.AtName("ports"), "Invalid firewall policy port filter", err.Error())
				}
			}
		}
	case "TRAFFIC_MATCHING_LIST":
		if !model.TrafficMatchingListID.IsUnknown() && (model.TrafficMatchingListID.IsNull() || model.TrafficMatchingListID.ValueString() == "") {
			diags.AddAttributeError(at.AtName("traffic_matching_list_id"), "Invalid firewall policy port filter", fmt.Sprintf("%s.traffic_matching_list_id is required when type is TRAFFIC_MATCHING_LIST", at.String()))
		}
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy port filter", fmt.Sprintf("%s.type must be one of PORTS or TRAFFIC_MATCHING_LIST", at.String()))
	}
}

func validateFirewallPolicyProtocolFilter(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	model, err := decodeFirewallPolicyProtocolFilter(ctx, value, at.String())
	if err != nil {
		diags.AddAttributeError(at, "Invalid firewall policy protocol filter", err.Error())
		return
	}
	if !isKnownValue(model.Type) {
		return
	}

	switch model.Type.ValueString() {
	case "NAMED_PROTOCOL":
		validateFirewallPolicyNamedProtocol(model.NamedProtocol, at.AtName("named_protocol"), diags)
	case "PROTOCOL_NUMBER":
		validateFirewallPolicyProtocolNumber(model.ProtocolNumber, at.AtName("protocol_number"), diags)
	case "PRESET":
		validateFirewallPolicyRequiredString(model.PresetName, at.AtName("preset_name"), "PRESET", diags)
	default:
		diags.AddAttributeError(at.AtName("type"), "Invalid firewall policy protocol filter", "protocol_filter.type must be one of NAMED_PROTOCOL, PROTOCOL_NUMBER, or PRESET")
	}
}

func validateFirewallPolicyNamedProtocol(value types.String, at path.Path, diags *diag.Diagnostics) {
	if value.IsUnknown() {
		return
	}
	if value.IsNull() || value.ValueString() == "" {
		diags.AddAttributeError(at, "Invalid firewall policy protocol filter", "protocol_filter.named_protocol is required when protocol_filter.type is NAMED_PROTOCOL")
		return
	}
	if strings.ToUpper(strings.TrimSpace(value.ValueString())) != "ICMP" {
		diags.AddAttributeError(at, "Invalid firewall policy protocol filter", "protocol_filter.named_protocol currently supports only ICMP on live UniFi controller builds; use protocol_filter = { type = \"PRESET\", preset_name = \"TCP_UDP\" } for TCP/UDP service rules")
	}
}

func validateFirewallPolicyProtocolNumber(value types.Int64, at path.Path, diags *diag.Diagnostics) {
	if value.IsUnknown() {
		return
	}
	if value.IsNull() {
		diags.AddAttributeError(at, "Invalid firewall policy protocol filter", "protocol_filter.protocol_number is required when protocol_filter.type is PROTOCOL_NUMBER")
		return
	}
	if n := value.ValueInt64(); n < 0 || n > 255 {
		diags.AddAttributeError(at, "Invalid firewall policy protocol filter", "protocol_filter.protocol_number must be between 0 and 255")
	}
}

func validateFirewallPolicySchedule(ctx context.Context, value types.Object, at path.Path, diags *diag.Diagnostics) {
	if !isKnownValue(value) {
		return
	}

	model, err := decodeFirewallPolicySchedule(ctx, value, at.String())
	if err != nil {
		diags.AddAttributeError(at, "Invalid firewall policy schedule", err.Error())
		return
	}

	timeKnown := !model.StartTime.IsUnknown() && !model.StopTime.IsUnknown()
	hasStart := !model.StartTime.IsNull() && model.StartTime.ValueString() != ""
	hasStop := !model.StopTime.IsNull() && model.StopTime.ValueString() != ""
	if timeKnown && hasStart != hasStop {
		diags.AddAttributeError(at, "Invalid firewall policy schedule", "schedule.start_time and schedule.stop_time must be set together")
	}

	if !isKnownValue(model.Mode) {
		return
	}
	validateFirewallPolicyScheduleMode(model, timeKnown, hasStart && hasStop, at, diags)
}

func validateFirewallPolicyScheduleMode(model firewallPolicyScheduleModel, timeKnown, hasTimeRange bool, at path.Path, diags *diag.Diagnostics) {
	switch model.Mode.ValueString() {
	case "EVERY_DAY":
		if timeKnown && !hasTimeRange {
			diags.AddAttributeError(at.AtName("start_time"), "Invalid firewall policy schedule", "schedule.start_time and schedule.stop_time are required when schedule.mode is EVERY_DAY")
		}
	case "EVERY_WEEK":
		validateFirewallPolicyRequiredSet(model.RepeatOnDays, at.AtName("repeat_on_days"), "EVERY_WEEK", diags)
	case "ONE_TIME_ONLY":
		validateFirewallPolicyRequiredString(model.Date, at.AtName("date"), "ONE_TIME_ONLY", diags)
		if timeKnown && !hasTimeRange {
			diags.AddAttributeError(at.AtName("start_time"), "Invalid firewall policy schedule", "schedule.start_time and schedule.stop_time are required when schedule.mode is ONE_TIME_ONLY")
		}
	case "CUSTOM":
		validateFirewallPolicyRequiredSet(model.RepeatOnDays, at.AtName("repeat_on_days"), "CUSTOM", diags)
		validateFirewallPolicyRequiredString(model.StartDate, at.AtName("start_date"), "CUSTOM", diags)
		validateFirewallPolicyRequiredString(model.StopDate, at.AtName("stop_date"), "CUSTOM", diags)
	default:
		diags.AddAttributeError(at.AtName("mode"), "Invalid firewall policy schedule", "schedule.mode must be one of EVERY_DAY, EVERY_WEEK, ONE_TIME_ONLY, or CUSTOM")
	}
}

func expandFirewallPolicy(ctx context.Context, plan firewallPolicyModel, diags *diag.Diagnostics) client.FirewallPolicy {
	policy := client.FirewallPolicy{
		Enabled:               plan.Enabled.ValueBool(),
		Name:                  plan.Name.ValueString(),
		Description:           stringPointerValue(plan.Description),
		LoggingEnabled:        plan.LoggingEnabled.ValueBool(),
		ConnectionStateFilter: nil,
		Action: &client.FirewallPolicyAction{
			Type:               plan.Action.ValueString(),
			AllowReturnTraffic: boolPointerValue(plan.AllowReturnTraffic),
		},
		Source: &client.FirewallPolicyEndpoint{
			ZoneID: plan.SourceZoneID.ValueString(),
		},
		Destination: &client.FirewallPolicyEndpoint{
			ZoneID: plan.DestinationZoneID.ValueString(),
		},
		IPProtocolScope: &client.FirewallPolicyIPProtocolScope{
			IPVersion: plan.IPVersion.ValueString(),
		},
		IPsecFilter: stringPointerValue(plan.IPsecFilter),
	}

	if !plan.ConnectionStateFilter.IsNull() {
		policy.ConnectionStateFilter = setToStrings(ctx, plan.ConnectionStateFilter, "connection_state_filter", diags)
	}

	policy.Source.TrafficFilter = expandFirewallPolicyEndpointFilter(ctx, "source", plan.SourceFilter, diags)
	policy.Destination.TrafficFilter = expandFirewallPolicyEndpointFilter(ctx, "destination", plan.DestinationFilter, diags)
	policy.IPProtocolScope.ProtocolFilter = expandFirewallPolicyProtocolFilter(ctx, plan.ProtocolFilter, diags)
	policy.Schedule = expandFirewallPolicySchedule(ctx, plan.Schedule, diags)

	return policy
}

func expandFirewallPolicyEndpointFilter(ctx context.Context, side string, value types.Object, diags *diag.Diagnostics) *client.FirewallPolicyTrafficFilter {
	if !isKnownValue(value) {
		return nil
	}

	model, err := decodeFirewallPolicyEndpointFilter(ctx, value, side+"_filter")
	if err != nil {
		diags.AddAttributeError(path.Root(side+"_filter"), "Invalid firewall policy filter", err.Error())
		return nil
	}

	filter := &client.FirewallPolicyTrafficFilter{
		Type:       model.Type.ValueString(),
		PortFilter: expandFirewallPolicyPortFilter(ctx, model.PortFilter, side+"_filter.port_filter", diags),
	}
	if diags.HasError() {
		return nil
	}

	switch filter.Type {
	case "PORT":
		return filter
	case "NETWORK":
		filter.NetworkFilter = &client.FirewallPolicyNetworkFilter{
			NetworkIDs:    setToStrings(ctx, model.NetworkIDs, side+"_filter.network_ids", diags),
			MatchOpposite: boolValueOrFalse(model.NetworkMatchOpposite),
		}
		if side == "source" {
			filter.MACAddress = stringPointerValue(model.MACAddress)
		}
	case "MAC_ADDRESS":
		filter.MACAddressFilter = &client.FirewallPolicyMACAddressListFilter{
			MacAddresses: setToStrings(ctx, model.MACAddresses, side+"_filter.mac_addresses", diags),
		}
	case "IP_ADDRESS":
		filter.IPAddressFilter = expandFirewallPolicyIPAddressFilter(ctx, model, side, diags)
		if side == "source" {
			filter.MACAddress = stringPointerValue(model.MACAddress)
		}
	case "IPV6_IID":
		filter.IPv6IIDFilter = &client.FirewallPolicyIPv6IIDFilter{
			IPv6IID:       model.IPv6IID.ValueString(),
			MatchOpposite: boolValueOrFalse(model.IPv6IIDMatchOpposite),
		}
		if side == "source" {
			filter.MACAddress = stringPointerValue(model.MACAddress)
		}
	case "REGION":
		filter.RegionFilter = &client.FirewallPolicyRegionFilter{
			Regions: setToStrings(ctx, model.RegionCodes, side+"_filter.region_codes", diags),
		}
	case "VPN_SERVER":
		filter.VPNServerFilter = &client.FirewallPolicyVPNServerFilter{
			VPNServerIDs:  setToStrings(ctx, model.VPNServerIDs, side+"_filter.vpn_server_ids", diags),
			MatchOpposite: boolValueOrFalse(model.VPNServerMatchOpposite),
		}
	case "SITE_TO_SITE_VPN_TUNNEL":
		filter.SiteToSiteVPNTunnelFilter = &client.FirewallPolicySiteToSiteVPNTunnelFilter{
			SiteToSiteVPNTunnelID: model.SiteToSiteVPNTunnelID.ValueString(),
		}
	default:
		expandFirewallPolicyDestinationEndpointFilter(ctx, side, model, filter, diags)
	}

	return filter
}

func expandFirewallPolicyDestinationEndpointFilter(ctx context.Context, side string, model firewallPolicyEndpointFilterModel, filter *client.FirewallPolicyTrafficFilter, diags *diag.Diagnostics) {
	switch filter.Type {
	case "DOMAIN":
		filter.DomainFilter = &client.FirewallPolicyDomainFilter{
			Type:    "DOMAINS",
			Domains: setToStrings(ctx, model.Domains, side+"_filter.domains", diags),
		}
	case "APPLICATION":
		filter.ApplicationFilter = &client.FirewallPolicyApplicationFilter{
			ApplicationIDs: setToInt64s(ctx, model.ApplicationIDs, side+"_filter.application_ids", diags),
		}
	case "APPLICATION_CATEGORY":
		filter.ApplicationCategoryFilter = &client.FirewallPolicyApplicationCategoryFilter{
			ApplicationCategoryIDs: setToInt64s(ctx, model.ApplicationCategoryIDs, side+"_filter.application_category_ids", diags),
		}
	}
}

func expandFirewallPolicyIPAddressFilter(ctx context.Context, model firewallPolicyEndpointFilterModel, side string, diags *diag.Diagnostics) *client.FirewallPolicyIPAddressFilter {
	ipAddresses := setToStrings(ctx, model.IPAddresses, side+"_filter.ip_addresses", diags)
	trafficMatchingListID := stringPointerValue(model.IPAddressTrafficMatchingListID)

	filter := &client.FirewallPolicyIPAddressFilter{
		MatchOpposite: boolValueOrFalse(model.IPAddressMatchOpposite),
	}

	if len(ipAddresses) > 0 {
		items, err := expandGenericIPMatches(ipAddresses)
		if err != nil {
			diags.AddAttributeError(path.Root(side+"_filter").AtName("ip_addresses"), "Invalid firewall policy filter", err.Error())
			return nil
		}
		filter.Type = "IP_ADDRESSES"
		filter.Items = items
		return filter
	}

	filter.Type = "TRAFFIC_MATCHING_LIST"
	filter.TrafficMatchingListID = trafficMatchingListID
	return filter
}

func expandFirewallPolicyProtocolFilter(ctx context.Context, value types.Object, diags *diag.Diagnostics) *client.FirewallPolicyProtocolFilter {
	if !isKnownValue(value) {
		return nil
	}

	var validationDiags diag.Diagnostics
	validateFirewallPolicyProtocolFilter(ctx, value, path.Root("protocol_filter"), &validationDiags)
	diags.Append(validationDiags...)
	if validationDiags.HasError() {
		return nil
	}

	model, err := decodeFirewallPolicyProtocolFilter(ctx, value, "protocol_filter")
	if err != nil {
		diags.AddAttributeError(path.Root("protocol_filter"), "Invalid firewall policy protocol filter", err.Error())
		return nil
	}

	filter := &client.FirewallPolicyProtocolFilter{Type: model.Type.ValueString()}

	switch filter.Type {
	case "NAMED_PROTOCOL":
		normalizedProtocol := strings.ToUpper(strings.TrimSpace(model.NamedProtocol.ValueString()))
		filter.Protocol = &client.FirewallPolicyNamedProtocol{Name: normalizedProtocol}
		matchOpposite := boolValueOrFalse(model.MatchOpposite)
		filter.MatchOpposite = &matchOpposite
	case "PROTOCOL_NUMBER":
		filter.ProtocolNumber = int64PointerValue(model.ProtocolNumber)
		matchOpposite := boolValueOrFalse(model.MatchOpposite)
		filter.MatchOpposite = &matchOpposite
	case "PRESET":
		filter.Preset = &client.FirewallPolicyProtocolPreset{Name: model.PresetName.ValueString()}
	}

	return filter
}

func expandFirewallPolicySchedule(ctx context.Context, value types.Object, diags *diag.Diagnostics) *client.FirewallSchedule {
	if !isKnownValue(value) {
		return nil
	}

	model, err := decodeFirewallPolicySchedule(ctx, value, "schedule")
	if err != nil {
		diags.AddAttributeError(path.Root("schedule"), "Invalid firewall policy schedule", err.Error())
		return nil
	}

	schedule := &client.FirewallSchedule{
		Mode:         model.Mode.ValueString(),
		Date:         stringPointerValue(model.Date),
		StartDate:    stringPointerValue(model.StartDate),
		StopDate:     stringPointerValue(model.StopDate),
		RepeatOnDays: setToStrings(ctx, model.RepeatOnDays, "schedule.repeat_on_days", diags),
	}
	if diags.HasError() {
		return nil
	}

	if isKnownValue(model.StartTime) && model.StartTime.ValueString() != "" && isKnownValue(model.StopTime) && model.StopTime.ValueString() != "" {
		schedule.TimeFilter = &client.FirewallScheduleTime{
			StartTime: model.StartTime.ValueString(),
			StopTime:  model.StopTime.ValueString(),
		}
	}

	return schedule
}

func (r *firewallPolicyResource) writeState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, firewallPolicy *client.FirewallPolicy) {
	model, diagnostics := buildFirewallPolicyStateModel(ctx, siteID, firewallPolicy)
	diags.Append(diagnostics...)
	if diags.HasError() {
		return
	}

	diags.Append(state.Set(ctx, &model)...)
}
