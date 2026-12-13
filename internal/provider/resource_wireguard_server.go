package provider

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ resource.Resource                   = (*wireGuardServerResource)(nil)
	_ resource.ResourceWithConfigure      = (*wireGuardServerResource)(nil)
	_ resource.ResourceWithIdentity       = (*wireGuardServerResource)(nil)
	_ resource.ResourceWithImportState    = (*wireGuardServerResource)(nil)
	_ resource.ResourceWithValidateConfig = (*wireGuardServerResource)(nil)
)

const (
	wireGuardDefaultPort         = 51820
	wireGuardDefaultWANInterface = "wan"
	wireGuardMaxDNSServers       = 4
)

var wireGuardWANInterfacePattern = regexp.MustCompile(`^wan[0-9]*$`)

type wireGuardServerResource struct{ providerData *providerData }

type wireGuardServerModel struct {
	ID            types.String `tfsdk:"id"`
	NetworkconfID types.String `tfsdk:"networkconf_id"`
	SiteID        types.String `tfsdk:"site_id"`
	Name          types.String `tfsdk:"name"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	Subnet        types.String `tfsdk:"subnet"`
	Port          types.Int64  `tfsdk:"port"`
	WANInterface  types.String `tfsdk:"wan_interface"`
	DNSServers    types.List   `tfsdk:"dns_servers"`
	PublicKey     types.String `tfsdk:"public_key"`
}

func NewWireGuardServerResource() resource.Resource { return &wireGuardServerResource{} }

func (r *wireGuardServerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_wireguard_server"
}

func (r *wireGuardServerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := "Keeps the controller's value when not set; a new server defaults to %s."
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage a WireGuard remote-access VPN server using the legacy local Network API (`rest/networkconf`). " +
			"Clients (peers) are not managed by this resource.\n\n" +
			"The controller does not generate a server key, so the provider generates an X25519 key pair on create and sends the private key to the controller once. " +
			"The private key is never stored in Terraform state; updates keep the controller's key. To rotate the key, replace the resource.\n\n" +
			"Import with `<site_id>/<id>`, where `id` is the Integration API VPN server ID (the same ID the `unifi_vpn_server` data source returns). " +
			"Attributes that are not configured keep the controller's values, so adopting an existing server changes only what you declare. " +
			"Updates preserve controller fields that this resource does not expose.",
		Attributes: map[string]schema.Attribute{
			"id":             schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, MarkdownDescription: "Integration API VPN server ID (the networkconf `external_id`). Use it wherever a VPN server ID is expected, for example in firewall policies."},
			"networkconf_id": schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, MarkdownDescription: "Legacy networkconf `_id` of the server."},
			"site_id":        schema.StringAttribute{Required: true, PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()}, MarkdownDescription: "Integration site UUID. Changing the site replaces the server."},
			"name":           schema.StringAttribute{Required: true, Validators: []validator.String{stringNotEmpty{}}, MarkdownDescription: "Server name."},
			"enabled":        schema.BoolAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()}, MarkdownDescription: fmt.Sprintf(keep, "`true`")},
			"subnet":         schema.StringAttribute{Required: true, MarkdownDescription: "Server address and prefix length of the client subnet, for example `192.168.4.1/24`. Clients get addresses from this subnet."},
			"port":           schema.Int64Attribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}, MarkdownDescription: "UDP port the server listens on, 1 to 65535. " + fmt.Sprintf(keep, fmt.Sprintf("`%d`", wireGuardDefaultPort))},
			"wan_interface":  schema.StringAttribute{Optional: true, Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, MarkdownDescription: "WAN the server listens on, for example `wan` or `wan2`. " + fmt.Sprintf(keep, "`wan`")},
			"dns_servers":    schema.ListAttribute{Optional: true, Computed: true, ElementType: types.StringType, PlanModifiers: []planmodifier.List{listplanmodifier.UseStateForUnknown()}, MarkdownDescription: "Up to four IPv4 DNS servers handed to clients, in order. An empty list hands out none. " + fmt.Sprintf(keep, "none")},
			"public_key":     schema.StringAttribute{Computed: true, PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()}, MarkdownDescription: "Server public key (base64), for client configurations."},
		},
	}
}

func (r *wireGuardServerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config wireGuardServerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if isKnownValue(config.Subnet) && !isGatewayPrefix(config.Subnet.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("subnet"), "Invalid subnet", fmt.Sprintf("Must be the server's IPv4 gateway address with a prefix length, for example 192.168.4.1/24 (not the network address); got %q.", config.Subnet.ValueString()))
	}
	if isKnownValue(config.Port) && (config.Port.ValueInt64() < 1 || config.Port.ValueInt64() > 65535) {
		resp.Diagnostics.AddAttributeError(path.Root("port"), "Invalid port", fmt.Sprintf("Must be between 1 and 65535; got %d.", config.Port.ValueInt64()))
	}
	if isKnownValue(config.WANInterface) && !wireGuardWANInterfacePattern.MatchString(config.WANInterface.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("wan_interface"), "Invalid wan_interface", fmt.Sprintf("Must name a WAN such as wan or wan2; got %q.", config.WANInterface.ValueString()))
	}
	if isKnownValue(config.DNSServers) {
		var servers []types.String
		resp.Diagnostics.Append(config.DNSServers.ElementsAs(ctx, &servers, false)...)
		if len(servers) > wireGuardMaxDNSServers {
			resp.Diagnostics.AddAttributeError(path.Root("dns_servers"), "Too many DNS servers", fmt.Sprintf("The controller hands out at most 4 DNS servers; got %d.", len(servers)))
		}
		for i, server := range servers {
			if isKnownValue(server) && !isIPv4Address(server.ValueString()) {
				resp.Diagnostics.AddAttributeError(path.Root("dns_servers").AtListIndex(i), "Invalid DNS server", fmt.Sprintf("Must be an IPv4 address; got %q.", server.ValueString()))
			}
		}
	}
}

// isGatewayPrefix accepts an IPv4 host address with its prefix length, the form
// the controller stores in ip_subnet.
func isGatewayPrefix(value string) bool {
	prefix, err := netip.ParsePrefix(value)
	if err != nil || !prefix.Addr().Is4() || prefix.Bits() > 30 {
		return false
	}
	return prefix.Addr() != prefix.Masked().Addr()
}

func (r *wireGuardServerResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = siteObjectIdentitySchema("Integration API VPN server ID.")
}

func (r *wireGuardServerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.providerData = configureResource(req, resp)
}

func (r *wireGuardServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan wireGuardServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// Defaults apply on create only, so an adopted server keeps its values.
	if !isKnownValue(plan.Enabled) {
		plan.Enabled = types.BoolValue(true)
	}
	if !isKnownValue(plan.Port) {
		plan.Port = types.Int64Value(wireGuardDefaultPort)
	}
	if !isKnownValue(plan.WANInterface) {
		plan.WANInterface = types.StringValue(wireGuardDefaultWANInterface)
	}
	if !isKnownValue(plan.DNSServers) {
		plan.DNSServers = types.ListValueMust(types.StringType, nil)
	}
	server, diags := expandWireGuardServer(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.providerData.client.CreateWireGuardServer(ctx, plan.SiteID.ValueString(), server)
	if err != nil {
		resp.Diagnostics.AddError("Unable to create WireGuard server", err.Error())
		return
	}
	writeWireGuardServerState(ctx, &resp.State, &resp.Diagnostics, plan.SiteID, created)
	setSiteObjectIdentity(ctx, resp.Identity, &resp.Diagnostics, plan.SiteID.ValueString(), created.ExternalID)
}

func (r *wireGuardServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state wireGuardServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	server, err := r.providerData.client.GetWireGuardServer(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Unable to read WireGuard server", err.Error())
		return
	}
	writeWireGuardServerState(ctx, &resp.State, &resp.Diagnostics, state.SiteID, server)
	setSiteObjectIdentity(ctx, resp.Identity, &resp.Diagnostics, state.SiteID.ValueString(), server.ExternalID)
}

func (r *wireGuardServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state wireGuardServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	server, diags := expandWireGuardServer(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	updated, err := r.providerData.client.UpdateWireGuardServer(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), server)
	if err != nil {
		resp.Diagnostics.AddError("Unable to update WireGuard server", err.Error())
		return
	}
	writeWireGuardServerState(ctx, &resp.State, &resp.Diagnostics, plan.SiteID, updated)
	setSiteObjectIdentity(ctx, resp.Identity, &resp.Diagnostics, plan.SiteID.ValueString(), updated.ExternalID)
}

func (r *wireGuardServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state wireGuardServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.providerData.client.DeleteWireGuardServer(ctx, state.SiteID.ValueString(), state.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Unable to delete WireGuard server", err.Error())
	}
}

func (r *wireGuardServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importCompositeID(ctx, req, resp)
}

func expandWireGuardServer(ctx context.Context, model wireGuardServerModel) (client.WireGuardServer, diag.Diagnostics) {
	server := client.WireGuardServer{
		Name: model.Name.ValueString(), Enabled: model.Enabled.ValueBool(), Subnet: model.Subnet.ValueString(),
		Port: model.Port.ValueInt64(), WANInterface: model.WANInterface.ValueString(),
	}
	var dnsServers []string
	diags := model.DNSServers.ElementsAs(ctx, &dnsServers, false)
	server.SetDNSServers(dnsServers)
	return server, diags
}

func writeWireGuardServerState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, server *client.WireGuardServer) {
	dnsServers, d := types.ListValueFrom(ctx, types.StringType, server.DNSServers())
	diags.Append(d...)
	model := wireGuardServerModel{
		ID: types.StringValue(server.ExternalID), NetworkconfID: types.StringValue(server.ID), SiteID: siteID,
		Name: types.StringValue(server.Name), Enabled: types.BoolValue(server.Enabled), Subnet: types.StringValue(server.Subnet),
		Port: types.Int64Value(server.Port), WANInterface: types.StringValue(server.WANInterface),
		DNSServers: dnsServers, PublicKey: types.StringValue(server.PublicKey),
	}
	setStateIfNoError(ctx, state, diags, &model)
}
