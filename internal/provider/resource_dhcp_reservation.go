package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkpath "github.com/hashicorp/terraform-plugin-framework/path"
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
	_ resource.Resource                = (*dhcpReservationResource)(nil)
	_ resource.ResourceWithConfigure   = (*dhcpReservationResource)(nil)
	_ resource.ResourceWithIdentity    = (*dhcpReservationResource)(nil)
	_ resource.ResourceWithImportState = (*dhcpReservationResource)(nil)
)

type dhcpReservationResource struct {
	providerData *providerData
}

type dhcpReservationResourceModel struct {
	ID         types.String `tfsdk:"id"`
	SiteID     types.String `tfsdk:"site_id"`
	MACAddress types.String `tfsdk:"mac_address"`
	FixedIP    types.String `tfsdk:"fixed_ip"`
	Enabled    types.Bool   `tfsdk:"enabled"`
}

func NewDHCPReservationResource() resource.Resource {
	return &dhcpReservationResource{}
}

func (r *dhcpReservationResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dhcp_reservation"
}

func (r *dhcpReservationResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi DHCP reservation for a client MAC address. This resource uses the legacy Network client database path because the current integration API snapshot does not expose DHCP reservation writes. For adopted UniFi infrastructure devices, the provider creates the missing configured-client record first when the controller has not already populated one.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				MarkdownDescription: "Composite identifier in the form `<site_id>/<mac_address>`.",
			},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the reservation. Changing the site replaces the reservation.",
			},
			"mac_address": schema.StringAttribute{
				Required: true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplaceIf(
					macAddressChanged,
					"Changing the MAC address (other than its letter case) replaces the reservation.",
					"Changing the MAC address (other than its letter case) replaces the reservation.",
				)},
				Validators:          []validator.String{caseInsensitiveMACValidator{}},
				MarkdownDescription: "Client MAC address used to locate the reservation target in the controller client database. If the MAC belongs to an adopted UniFi device, the provider can bootstrap the missing configured-client record before updating the reservation. Changing it (other than its letter case) replaces the reservation: the old one is deleted before the new one is created, because the controller refuses a second client holding the same fixed IP (`api.err.DuplicateFixedIP`).",
			},
			"fixed_ip": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{ipv4AddressValidator{}},
				MarkdownDescription: "Reserved IPv4 address to assign when the reservation is enabled.",
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether the reservation is active on the controller.",
			},
		},
	}
}

func (r *dhcpReservationResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = dhcpReservationIdentitySchema()
}

func (r *dhcpReservationResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *dhcpReservationResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan dhcpReservationResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	reservation, err := r.providerData.client.UpsertDHCPReservation(
		ctx,
		plan.SiteID.ValueString(),
		plan.MACAddress.ValueString(),
		plan.FixedIP.ValueString(),
		plan.Enabled.ValueBool(),
	)
	if err != nil {
		response.Diagnostics.AddError("Unable to create DHCP reservation", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, plan.MACAddress, plan.FixedIP, reservation)
	setDHCPReservationIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), reservation.MACAddress)
}

func (r *dhcpReservationResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state dhcpReservationResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	reservation, err := r.providerData.client.GetDHCPReservation(ctx, state.SiteID.ValueString(), state.MACAddress.ValueString())
	if err != nil {
		if client.IsMissingClient(err) {
			response.State.RemoveResource(ctx)
			setDHCPReservationIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), state.MACAddress.ValueString())
			return
		}

		response.Diagnostics.AddError("Unable to read DHCP reservation", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, state.MACAddress, state.FixedIP, reservation)
	setDHCPReservationIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), reservation.MACAddress)
}

func (r *dhcpReservationResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan dhcpReservationResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	reservation, err := r.providerData.client.UpsertDHCPReservation(
		ctx,
		plan.SiteID.ValueString(),
		plan.MACAddress.ValueString(),
		plan.FixedIP.ValueString(),
		plan.Enabled.ValueBool(),
	)
	if err != nil {
		response.Diagnostics.AddError("Unable to update DHCP reservation", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, plan.MACAddress, plan.FixedIP, reservation)
	setDHCPReservationIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), reservation.MACAddress)
}

func (r *dhcpReservationResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state dhcpReservationResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteDHCPReservation(ctx, state.SiteID.ValueString(), state.MACAddress.ValueString())
	if err != nil && !client.IsMissingClient(err) {
		response.Diagnostics.AddError("Unable to delete DHCP reservation", err.Error())
	}
}

func (r *dhcpReservationResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var siteID, macAddress string

	switch {
	case request.ID != "":
		var err error
		siteID, macAddress, err = parseCompositeImportID(request.ID)
		if err != nil {
			response.Diagnostics.AddError("Invalid import identifier", err.Error())
			return
		}
	case request.Identity != nil:
		var identity dhcpReservationIdentityModel
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
		siteID = strings.TrimSpace(identity.SiteID.ValueString())
		macAddress = strings.TrimSpace(identity.MACAddress.ValueString())
		if siteID == "" || macAddress == "" {
			response.Diagnostics.AddError("Invalid import identity", "Both `site_id` and `mac_address` must be non-empty in the import identity.")
			return
		}
	default:
		response.Diagnostics.AddError("Invalid import identifier", "expected import ID in the form <site_id>/<mac_address>")
		return
	}

	normalizedMAC := normalizeMACAddress(macAddress)
	normalizedID := dhcpReservationResourceID(siteID, normalizedMAC)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, frameworkpath.Root("site_id"), siteID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, frameworkpath.Root("mac_address"), normalizedMAC)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, frameworkpath.Root("id"), normalizedID)...)
	setDHCPReservationIdentity(ctx, response.Identity, &response.Diagnostics, siteID, normalizedMAC)
}

func (r *dhcpReservationResource) writeState(
	ctx context.Context,
	state *tfsdk.State,
	diags *diag.Diagnostics,
	siteID types.String,
	fallbackMACAddress types.String,
	fallbackFixedIP types.String,
	reservation *client.DHCPReservation,
) {
	fixedIP := nullableString(reservation.FixedIP)
	if reservation.FixedIP == nil && !fallbackFixedIP.IsNull() && !fallbackFixedIP.IsUnknown() {
		fixedIP = fallbackFixedIP
	}

	macAddress := reservation.MACAddress
	if !fallbackMACAddress.IsNull() && !fallbackMACAddress.IsUnknown() && strings.EqualFold(fallbackMACAddress.ValueString(), reservation.MACAddress) {
		macAddress = fallbackMACAddress.ValueString()
	}

	model := dhcpReservationResourceModel{
		ID:         types.StringValue(dhcpReservationResourceID(siteID.ValueString(), macAddress)),
		SiteID:     siteID,
		MACAddress: types.StringValue(macAddress),
		FixedIP:    fixedIP,
		Enabled:    types.BoolValue(reservation.Enabled),
	}

	setStateIfNoError(ctx, state, diags, &model)
}

func dhcpReservationResourceID(siteID, macAddress string) string {
	return fmt.Sprintf("%s/%s", siteID, normalizeMACAddress(macAddress))
}

// macAddressChanged makes a MAC change a replacement instead of an in-place update. Update upserts
// the reservation on the client with the new MAC and leaves the old client holding the fixed IP,
// which the controller refuses with api.err.DuplicateFixedIP; delete-then-create frees the IP first.
// A difference only in letter case or surrounding space is the same client and changes nothing.
func macAddressChanged(_ context.Context, request planmodifier.StringRequest, response *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	if request.StateValue.IsNull() || request.StateValue.IsUnknown() || request.PlanValue.IsUnknown() {
		return
	}
	response.RequiresReplace = normalizeMACAddress(request.StateValue.ValueString()) != normalizeMACAddress(request.PlanValue.ValueString())
}

func normalizeMACAddress(macAddress string) string {
	return strings.ToLower(strings.TrimSpace(macAddress))
}
