package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ list.ListResource              = (*networkListResource)(nil)
	_ list.ListResourceWithConfigure = (*networkListResource)(nil)
	_ list.ListResource              = (*wifiBroadcastListResource)(nil)
	_ list.ListResourceWithConfigure = (*wifiBroadcastListResource)(nil)
	_ list.ListResource              = (*firewallZoneListResource)(nil)
	_ list.ListResourceWithConfigure = (*firewallZoneListResource)(nil)
	_ list.ListResource              = (*firewallPolicyListResource)(nil)
	_ list.ListResourceWithConfigure = (*firewallPolicyListResource)(nil)
	_ list.ListResource              = (*trafficMatchingListListResource)(nil)
	_ list.ListResourceWithConfigure = (*trafficMatchingListListResource)(nil)
	_ list.ListResource              = (*dnsPolicyListResource)(nil)
	_ list.ListResourceWithConfigure = (*dnsPolicyListResource)(nil)
	_ list.ListResource              = (*aclRuleListResource)(nil)
	_ list.ListResourceWithConfigure = (*aclRuleListResource)(nil)
	_ list.ListResource              = (*dhcpReservationListResource)(nil)
	_ list.ListResourceWithConfigure = (*dhcpReservationListResource)(nil)
	_ list.ListResource              = (*portForwardListResource)(nil)
	_ list.ListResourceWithConfigure = (*portForwardListResource)(nil)
	_ list.ListResource              = (*wanSLAListResource)(nil)
	_ list.ListResourceWithConfigure = (*wanSLAListResource)(nil)
)

type siteScopedListConfigModel struct {
	SiteID types.String `tfsdk:"site_id"`
}

func siteScopedListConfigSchema(markdownDescription string) listschema.Schema {
	return listschema.Schema{
		MarkdownDescription: markdownDescription,
		Attributes: map[string]listschema.Attribute{
			"site_id": listschema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "UniFi site UUID.",
			},
		},
	}
}

func decodeSiteScopedListConfig(ctx context.Context, request list.ListRequest) (string, diag.Diagnostics) {
	var config siteScopedListConfigModel
	diags := request.Config.Get(ctx, &config)
	if diags.HasError() {
		return "", diags
	}
	return config.SiteID.ValueString(), diags
}

func listDisplayName(primary, fallback string) string {
	trimmed := strings.TrimSpace(primary)
	if trimmed != "" {
		return trimmed
	}
	return fallback
}

func streamSiteObjectList[T any](
	ctx context.Context,
	request list.ListRequest,
	stream *list.ListResultsStream,
	siteID string,
	items []T,
	getID func(T) string,
	getDisplayName func(T) string,
	buildResource func(context.Context, types.String, T) (any, diag.Diagnostics),
) {
	sort.Slice(items, func(i, j int) bool {
		return getID(items[i]) < getID(items[j])
	})

	siteIDValue := types.StringValue(siteID)
	stream.Results = func(push func(list.ListResult) bool) {
		var emitted int64
		for _, item := range items {
			if request.Limit > 0 && emitted >= request.Limit {
				return
			}

			result := request.NewListResult(ctx)
			itemID := getID(item)
			result.DisplayName = listDisplayName(getDisplayName(item), itemID)

			setSiteObjectIdentity(ctx, result.Identity, &result.Diagnostics, siteID, itemID)
			if request.IncludeResource && !result.Diagnostics.HasError() {
				model, diags := buildResource(ctx, siteIDValue, item)
				result.Diagnostics.Append(diags...)
				if !result.Diagnostics.HasError() {
					result.Diagnostics.Append(result.Resource.Set(ctx, model)...)
				}
			}

			emitted++
			if !push(result) {
				return
			}
		}
	}
}

// --- unifi_network ---

type networkListResource struct {
	providerData *providerData
}

func NewNetworkListResource() list.ListResource {
	return &networkListResource{}
}

func (r *networkListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_network"
}

func (r *networkListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi networks in a site for Terraform discovery and import (`terraform query`).")
}

func (r *networkListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *networkListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListNetworks(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi networks", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.Network) string { return item.ID },
		func(item client.Network) string { return item.Name },
		func(ctx context.Context, siteID types.String, item client.Network) (any, diag.Diagnostics) {
			model, d := buildNetworkStateModel(ctx, siteID, &item)
			return &model, d
		},
	)
}

// --- unifi_wifi_broadcast ---

type wifiBroadcastListResource struct {
	providerData *providerData
}

func NewWifiBroadcastListResource() list.ListResource {
	return &wifiBroadcastListResource{}
}

func (r *wifiBroadcastListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_wifi_broadcast"
}

func (r *wifiBroadcastListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi WiFi broadcasts in a site for Terraform discovery and import (`terraform query`).")
}

func (r *wifiBroadcastListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *wifiBroadcastListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListWifiBroadcasts(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi WiFi broadcasts", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.WifiBroadcast) string { return item.ID },
		func(item client.WifiBroadcast) string { return item.Name },
		func(ctx context.Context, siteID types.String, item client.WifiBroadcast) (any, diag.Diagnostics) {
			model, d := buildWifiBroadcastStateModel(ctx, siteID, &item)
			return &model, d
		},
	)
}

// --- unifi_firewall_zone ---

type firewallZoneListResource struct {
	providerData *providerData
}

func NewFirewallZoneListResource() list.ListResource {
	return &firewallZoneListResource{}
}

func (r *firewallZoneListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_firewall_zone"
}

func (r *firewallZoneListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi firewall zones in a site for Terraform discovery and import (`terraform query`).")
}

func (r *firewallZoneListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *firewallZoneListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListFirewallZones(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi firewall zones", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.FirewallZone) string { return item.ID },
		func(item client.FirewallZone) string { return item.Name },
		func(ctx context.Context, siteID types.String, item client.FirewallZone) (any, diag.Diagnostics) {
			model, d := buildFirewallZoneStateModel(ctx, siteID, &item)
			return &model, d
		},
	)
}

// --- unifi_firewall_policy ---

type firewallPolicyListResource struct {
	providerData *providerData
}

func NewFirewallPolicyListResource() list.ListResource {
	return &firewallPolicyListResource{}
}

func (r *firewallPolicyListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_firewall_policy"
}

func (r *firewallPolicyListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi firewall policies in a site for Terraform discovery and import (`terraform query`).")
}

func (r *firewallPolicyListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *firewallPolicyListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListFirewallPolicies(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi firewall policies", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.FirewallPolicy) string { return item.ID },
		func(item client.FirewallPolicy) string { return item.Name },
		func(ctx context.Context, siteID types.String, item client.FirewallPolicy) (any, diag.Diagnostics) {
			model, d := buildFirewallPolicyStateModel(ctx, siteID, &item)
			return &model, d
		},
	)
}

// --- unifi_traffic_matching_list ---

type trafficMatchingListListResource struct {
	providerData *providerData
}

func NewTrafficMatchingListListResource() list.ListResource {
	return &trafficMatchingListListResource{}
}

func (r *trafficMatchingListListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_traffic_matching_list"
}

func (r *trafficMatchingListListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi traffic matching lists in a site for Terraform discovery and import (`terraform query`).")
}

func (r *trafficMatchingListListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *trafficMatchingListListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListTrafficMatchingLists(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi traffic matching lists", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.TrafficMatchingList) string { return item.ID },
		func(item client.TrafficMatchingList) string { return item.Name },
		func(ctx context.Context, siteID types.String, item client.TrafficMatchingList) (any, diag.Diagnostics) {
			model, d := buildTrafficMatchingListStateModel(ctx, siteID, &item)
			return &model, d
		},
	)
}

// --- unifi_dns_policy ---

type dnsPolicyListResource struct {
	providerData *providerData
}

func NewDNSPolicyListResource() list.ListResource {
	return &dnsPolicyListResource{}
}

func (r *dnsPolicyListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dns_policy"
}

func (r *dnsPolicyListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi DNS policies in a site for Terraform discovery and import (`terraform query`).")
}

func (r *dnsPolicyListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *dnsPolicyListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListDNSPolicies(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi DNS policies", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.DNSPolicy) string { return item.ID },
		func(item client.DNSPolicy) string {
			domain := ""
			if item.Domain != nil {
				domain = *item.Domain
			}
			if domain != "" && item.Type != "" {
				return fmt.Sprintf("%s (%s)", domain, item.Type)
			}
			return domain
		},
		func(_ context.Context, siteID types.String, item client.DNSPolicy) (any, diag.Diagnostics) {
			model := buildDNSPolicyStateModel(siteID, &item)
			return &model, nil
		},
	)
}

// --- unifi_acl_rule ---

type aclRuleListResource struct {
	providerData *providerData
}

func NewACLRuleListResource() list.ListResource {
	return &aclRuleListResource{}
}

func (r *aclRuleListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_acl_rule"
}

func (r *aclRuleListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi ACL rules in a site for Terraform discovery and import (`terraform query`).")
}

func (r *aclRuleListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *aclRuleListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListACLRules(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi ACL rules", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.ACLRule) string { return item.ID },
		func(item client.ACLRule) string { return item.Name },
		func(ctx context.Context, siteID types.String, item client.ACLRule) (any, diag.Diagnostics) {
			model, d := buildACLRuleStateModel(ctx, siteID, &item)
			return &model, d
		},
	)
}

// --- unifi_dhcp_reservation ---

type dhcpReservationListResource struct {
	providerData *providerData
}

func NewDHCPReservationListResource() list.ListResource {
	return &dhcpReservationListResource{}
}

func (r *dhcpReservationListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dhcp_reservation"
}

func (r *dhcpReservationListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi DHCP reservations in a site for Terraform discovery and import (`terraform query`).")
}

func (r *dhcpReservationListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *dhcpReservationListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListDHCPReservations(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi DHCP reservations", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	sort.Slice(items, func(i, j int) bool {
		return normalizeMACAddress(items[i].MACAddress) < normalizeMACAddress(items[j].MACAddress)
	})

	siteIDValue := types.StringValue(siteID)
	stream.Results = func(push func(list.ListResult) bool) {
		var emitted int64
		for _, item := range items {
			if request.Limit > 0 && emitted >= request.Limit {
				return
			}

			result := request.NewListResult(ctx)
			normalizedMAC := normalizeMACAddress(item.MACAddress)
			if item.FixedIP != nil && strings.TrimSpace(*item.FixedIP) != "" {
				result.DisplayName = fmt.Sprintf("%s (%s)", normalizedMAC, strings.TrimSpace(*item.FixedIP))
			} else {
				result.DisplayName = normalizedMAC
			}

			setDHCPReservationIdentity(ctx, result.Identity, &result.Diagnostics, siteID, normalizedMAC)
			if request.IncludeResource && !result.Diagnostics.HasError() {
				model := dhcpReservationResourceModel{
					ID:         types.StringValue(dhcpReservationResourceID(siteID, normalizedMAC)),
					SiteID:     siteIDValue,
					MACAddress: types.StringValue(normalizedMAC),
					FixedIP:    nullableString(item.FixedIP),
					Enabled:    types.BoolValue(item.Enabled),
				}
				result.Diagnostics.Append(result.Resource.Set(ctx, &model)...)
			}

			emitted++
			if !push(result) {
				return
			}
		}
	}
}

// --- unifi_port_forward ---

type portForwardListResource struct {
	providerData *providerData
}

func NewPortForwardListResource() list.ListResource {
	return &portForwardListResource{}
}

func (r *portForwardListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_port_forward"
}

func (r *portForwardListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi port forwarding rules in a site for Terraform discovery and import (`terraform query`).")
}

func (r *portForwardListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *portForwardListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListPortForwards(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi port forwards", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.PortForward) string { return item.ID },
		func(item client.PortForward) string { return item.Name },
		func(_ context.Context, siteID types.String, item client.PortForward) (any, diag.Diagnostics) {
			model := flattenPortForward(siteID, &item)
			return &model, nil
		},
	)
}

// --- unifi_wan_sla ---

type wanSLAListResource struct {
	providerData *providerData
}

func NewWANSLAListResource() list.ListResource {
	return &wanSLAListResource{}
}

func (r *wanSLAListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_wan_sla"
}

func (r *wanSLAListResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, response *list.ListResourceSchemaResponse) {
	response.Schema = siteScopedListConfigSchema("Lists UniFi WAN SLA monitor groups in a site for Terraform discovery and import (`terraform query`).")
}

func (r *wanSLAListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *wanSLAListResource) List(ctx context.Context, request list.ListRequest, stream *list.ListResultsStream) {
	siteID, diags := decodeSiteScopedListConfig(ctx, request)
	if diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	items, err := r.providerData.client.ListWANSLAs(ctx, siteID)
	if err != nil {
		diags.AddError("Unable to list UniFi WAN SLAs", err.Error())
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	streamSiteObjectList(
		ctx, request, stream, siteID, items,
		func(item client.WANSLA) string { return item.ID },
		func(item client.WANSLA) string { return item.Name },
		func(_ context.Context, siteID types.String, item client.WANSLA) (any, diag.Diagnostics) {
			var d diag.Diagnostics
			model := flattenWANSLA(siteID, &item, &d)
			return &model, d
		},
	)
}
