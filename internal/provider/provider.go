package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ provider.Provider                  = (*unifiProvider)(nil)
	_ provider.ProviderWithListResources = (*unifiProvider)(nil)
)

type unifiProvider struct {
	version string
}

type providerModel struct {
	APIURL                types.String `tfsdk:"api_url"`
	APIKey                types.String `tfsdk:"api_key"`
	AllowInsecure         types.Bool   `tfsdk:"allow_insecure"`
	RequestTimeoutSeconds types.Int64  `tfsdk:"request_timeout_seconds"`
	TLSCertSHA256         types.String `tfsdk:"tls_certificate_sha256"`
}

type providerData struct {
	client *client.Client
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &unifiProvider{version: version}
	}
}

func (p *unifiProvider) Metadata(_ context.Context, _ provider.MetadataRequest, response *provider.MetadataResponse) {
	response.TypeName = "unifi"
	response.Version = p.version
}

func (p *unifiProvider) Schema(_ context.Context, _ provider.SchemaRequest, response *provider.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage UniFi Network site configuration (networks, WiFi, firewall, DNS, ACLs, DHCP reservations, port forwards) through the official Integration API with API-key auth.",
		Attributes: map[string]schema.Attribute{
			"api_url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Base URL for the UniFi Network API. The provider appends `/integration` when it is not already present.",
			},
			"api_key": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "API key created in the UniFi Network integrations UI.",
			},
			"allow_insecure": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Disable TLS certificate verification. Only use this against trusted development systems.",
			},
			"request_timeout_seconds": schema.Int64Attribute{
				Optional:            true,
				MarkdownDescription: "Timeout applied to each HTTP request to the controller, in seconds. Defaults to `30`. Raise it when the controller reprovisions devices mid-apply: a UniFi Network application can stop answering its API for minutes after a WiFi change, and the default leaves a plan or apply failing with `context deadline exceeded` partway through.",
			},
			"tls_certificate_sha256": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Pin the console's TLS certificate: the SHA-256 fingerprint of its DER encoding, 64 hex digits, colons optional (`openssl x509 -noout -fingerprint -sha256`). Only that exact certificate is accepted; CA and host name verification are not used. Meant for a console's self-signed certificate (issued for `unifi.local`) reached by its LAN address. Requires an HTTPS API URL and rejects redirects to HTTP. Can't be combined with `allow_insecure`; renewing the certificate means updating the pin.",
			},
		},
	}
}

func (p *unifiProvider) Configure(ctx context.Context, request provider.ConfigureRequest, response *provider.ConfigureResponse) {
	var data providerModel
	response.Diagnostics.Append(request.Config.Get(ctx, &data)...)
	if response.Diagnostics.HasError() {
		return
	}

	unknownAttributes := []struct {
		name    string
		unknown bool
	}{
		{name: "api_url", unknown: data.APIURL.IsUnknown()},
		{name: "api_key", unknown: data.APIKey.IsUnknown()},
		{name: "allow_insecure", unknown: data.AllowInsecure.IsUnknown()},
		{name: "request_timeout_seconds", unknown: data.RequestTimeoutSeconds.IsUnknown()},
		{name: "tls_certificate_sha256", unknown: data.TLSCertSHA256.IsUnknown()},
	}
	for _, attr := range unknownAttributes {
		if attr.unknown {
			response.Diagnostics.AddAttributeError(
				path.Root(attr.name),
				fmt.Sprintf("Unknown %s value", attr.name),
				fmt.Sprintf("The provider cannot be configured because %q is unknown. Terraform must know this value before configuring the provider.", attr.name),
			)
		}
	}
	if response.Diagnostics.HasError() {
		return
	}

	var requestTimeout time.Duration
	if !data.RequestTimeoutSeconds.IsNull() {
		seconds := data.RequestTimeoutSeconds.ValueInt64()
		if seconds < 1 {
			response.Diagnostics.AddError(
				"Invalid request_timeout_seconds",
				fmt.Sprintf("request_timeout_seconds must be at least 1 second, got %d.", seconds),
			)
			return
		}
		requestTimeout = time.Duration(seconds) * time.Second
	}

	apiClient, err := client.New(client.Config{
		BaseURL:              data.APIURL.ValueString(),
		APIKey:               data.APIKey.ValueString(),
		AllowInsecure:        data.AllowInsecure.ValueBool(),
		TLSCertificateSHA256: data.TLSCertSHA256.ValueString(),
		UserAgent:            fmt.Sprintf("terraform-provider-unifi/%s", p.version),
		RequestTimeout:       requestTimeout,
	})
	if err != nil {
		response.Diagnostics.AddError("Unable to configure UniFi client", err.Error())
		return
	}

	providerData := &providerData{client: apiClient}
	response.DataSourceData = providerData
	response.ResourceData = providerData
	response.ListResourceData = providerData
}

func (p *unifiProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewSiteDataSource,
		NewSitesDataSource,
		NewPortForwardDataSource,
		NewPortForwardsDataSource,
		NewDeviceDataSource,
		NewDevicesDataSource,
		NewNetworkDataSource,
		NewNetworksDataSource,
		NewWifiBroadcastDataSource,
		NewWifiBroadcastsDataSource,
		NewFirewallZoneDataSource,
		NewFirewallZonesDataSource,
		NewFirewallPolicyDataSource,
		NewFirewallPoliciesDataSource,
		NewTrafficMatchingListDataSource,
		NewTrafficMatchingListsDataSource,
		NewDNSPolicyDataSource,
		NewDNSPoliciesDataSource,
		NewACLRuleDataSource,
		NewACLRulesDataSource,
		NewDHCPReservationsDataSource,
		NewWANSLAsDataSource,
		NewVPNServerDataSource,
		NewVPNServersDataSource,
		NewSiteToSiteVPNTunnelDataSource,
		NewSiteToSiteVPNTunnelsDataSource,
		NewDPIApplicationDataSource,
		NewDPIApplicationsDataSource,
		NewDPIApplicationCategoryDataSource,
		NewDPIApplicationCategoriesDataSource,
		NewCountryDataSource,
		NewCountriesDataSource,
		NewRadiusProfileDataSource,
		NewRadiusProfilesDataSource,
		NewDeviceTagDataSource,
		NewDeviceTagsDataSource,
		NewWANDataSource,
		NewWANsDataSource,
		NewSwitchStackDataSource,
		NewSwitchStacksDataSource,
		NewMcLagDomainDataSource,
		NewMcLagDomainsDataSource,
		NewLagDataSource,
		NewLagsDataSource,
	}
}

func (p *unifiProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewNetworkResource,
		NewWifiBroadcastResource,
		NewFirewallZoneResource,
		NewFirewallPolicyResource,
		NewFirewallPolicyOrderingResource,
		NewDHCPReservationResource,
		NewPortForwardResource,
		NewIPSSuppressionResource,
		NewRemoteSyslogResource,
		NewNTPResource,
		NewWANSLAResource,
		NewSNMPResource,
		NewDeviceManagementResource,
		NewDevicePortOverrideResource,
		NewDeviceManagementNetworkResource,
		NewTrafficMatchingListResource,
		NewDNSPolicyResource,
		NewACLRuleResource,
		NewACLRuleOrderingResource,
	}
}

func (p *unifiProvider) ListResources(_ context.Context) []func() list.ListResource {
	return []func() list.ListResource{
		NewNetworkListResource,
		NewWifiBroadcastListResource,
		NewFirewallZoneListResource,
		NewFirewallPolicyListResource,
		NewTrafficMatchingListListResource,
		NewDNSPolicyListResource,
		NewACLRuleListResource,
		NewDHCPReservationListResource,
		NewPortForwardListResource,
		NewWANSLAListResource,
	}
}
