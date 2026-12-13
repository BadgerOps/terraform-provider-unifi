package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

var (
	_ resource.Resource                   = (*trafficMatchingListResource)(nil)
	_ resource.ResourceWithConfigure      = (*trafficMatchingListResource)(nil)
	_ resource.ResourceWithIdentity       = (*trafficMatchingListResource)(nil)
	_ resource.ResourceWithImportState    = (*trafficMatchingListResource)(nil)
	_ resource.ResourceWithValidateConfig = (*trafficMatchingListResource)(nil)
)

var trafficMatchingListTypes = stringOneOf{"PORTS", "IPV4_ADDRESSES", "IPV6_ADDRESSES"}

type trafficMatchingListResource struct {
	providerData *providerData
}

type trafficMatchingListResourceModel struct {
	ID            types.String `tfsdk:"id"`
	SiteID        types.String `tfsdk:"site_id"`
	Type          types.String `tfsdk:"type"`
	Name          types.String `tfsdk:"name"`
	Ports         types.Set    `tfsdk:"ports"`
	IPv4Addresses types.Set    `tfsdk:"ipv4_addresses"`
	IPv6Addresses types.Set    `tfsdk:"ipv6_addresses"`
}

func NewTrafficMatchingListResource() resource.Resource {
	return &trafficMatchingListResource{}
}

func (r *trafficMatchingListResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_traffic_matching_list"
}

func (r *trafficMatchingListResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi traffic matching list.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the traffic matching list. Changing the site replaces the traffic matching list.",
			},
			"type": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{trafficMatchingListTypes},
				MarkdownDescription: "Traffic matching list type. Supported values: `PORTS`, `IPV4_ADDRESSES`, `IPV6_ADDRESSES`.",
			},
			"name": schema.StringAttribute{
				Required:   true,
				Validators: []validator.String{stringNotEmpty{}},
			},
			"ports": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "Port numbers or ranges such as `80`, `443`, or `10000-20000`. Required when `type` is `PORTS`.",
			},
			"ipv4_addresses": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "IPv4 addresses, CIDR subnets, or ranges such as `192.168.1.10`, `192.168.1.0/24`, or `192.168.1.10-192.168.1.20`. Required when `type` is `IPV4_ADDRESSES`.",
			},
			"ipv6_addresses": schema.SetAttribute{
				Optional:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "IPv6 addresses or CIDR subnets such as `2001:db8::10` or `2001:db8::/64`. Required when `type` is `IPV6_ADDRESSES`.",
			},
		},
	}
}

func (r *trafficMatchingListResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *trafficMatchingListResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config trafficMatchingListResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateTrafficMatchingListModel(config, &response.Diagnostics)
}

func (r *trafficMatchingListResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = siteObjectIdentitySchema("Traffic matching list UUID.")
}

func (r *trafficMatchingListResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan trafficMatchingListResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateTrafficMatchingListModel(plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiList := expandTrafficMatchingList(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	created, err := r.providerData.client.CreateTrafficMatchingList(ctx, plan.SiteID.ValueString(), apiList)
	if err != nil {
		response.Diagnostics.AddError("Unable to create traffic matching list", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, created)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), created.ID)
}

func (r *trafficMatchingListResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state trafficMatchingListResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	list, err := r.providerData.client.GetTrafficMatchingList(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			response.State.RemoveResource(ctx)
			setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), state.ID.ValueString())
			return
		}
		response.Diagnostics.AddError("Unable to read traffic matching list", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, list)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), list.ID)
}

func (r *trafficMatchingListResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan trafficMatchingListResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	var state trafficMatchingListResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateTrafficMatchingListModel(plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiList := expandTrafficMatchingList(ctx, plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	updated, err := r.providerData.client.UpdateTrafficMatchingList(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), apiList)
	if err != nil {
		response.Diagnostics.AddError("Unable to update traffic matching list", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, updated)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), updated.ID)
}

func (r *trafficMatchingListResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state trafficMatchingListResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteTrafficMatchingList(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		response.Diagnostics.AddError("Unable to delete traffic matching list", err.Error())
	}
}

func (r *trafficMatchingListResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	importCompositeID(ctx, request, response)
}

type trafficMatchingListField struct {
	listType string
	attrName string
	value    types.Set
}

func trafficMatchingListFields(model trafficMatchingListResourceModel) []trafficMatchingListField {
	return []trafficMatchingListField{
		{listType: "PORTS", attrName: "ports", value: model.Ports},
		{listType: "IPV4_ADDRESSES", attrName: "ipv4_addresses", value: model.IPv4Addresses},
		{listType: "IPV6_ADDRESSES", attrName: "ipv6_addresses", value: model.IPv6Addresses},
	}
}

func validateTrafficMatchingListModel(model trafficMatchingListResourceModel, diags *diag.Diagnostics) {
	if !isKnownValue(model.Type) {
		return
	}

	listType := model.Type.ValueString()
	var target *trafficMatchingListField
	fields := trafficMatchingListFields(model)
	for i := range fields {
		if fields[i].listType == listType {
			target = &fields[i]
			break
		}
	}
	if target == nil {
		return
	}

	for _, field := range fields {
		if field.listType != listType && isKnownValue(field.value) && len(field.value.Elements()) > 0 {
			diags.AddAttributeError(
				path.Root(field.attrName),
				"Invalid traffic matching list configuration",
				fmt.Sprintf("`%s` is not valid when `type` is `%s`.", field.attrName, listType),
			)
		}
	}

	validateTrafficMatchingListTargetSet(listType, target.attrName, target.value, diags)
}

func validateTrafficMatchingListTargetSet(listType, attrName string, value types.Set, diags *diag.Diagnostics) {
	if value.IsUnknown() {
		return
	}
	if value.IsNull() || len(value.Elements()) == 0 {
		diags.AddAttributeError(
			path.Root(attrName),
			"Missing traffic matching list items",
			fmt.Sprintf("`%s` must contain at least one entry when `type` is `%s`.", attrName, listType),
		)
		return
	}

	knownValues := knownStringSetValues(value)
	if len(knownValues) == 0 {
		return
	}
	if _, err := expandTrafficMatchingListItems(listType, knownValues); err != nil {
		diags.AddAttributeError(path.Root(attrName), "Invalid traffic matching list items", err.Error())
	}
}

func expandTrafficMatchingList(ctx context.Context, model trafficMatchingListResourceModel, diags *diag.Diagnostics) client.TrafficMatchingList {
	result := client.TrafficMatchingList{
		Type: model.Type.ValueString(),
		Name: model.Name.ValueString(),
	}

	var targetSet types.Set
	var attrName string
	for _, field := range trafficMatchingListFields(model) {
		if field.listType == result.Type {
			targetSet = field.value
			attrName = field.attrName
			break
		}
	}

	values := setToStrings(ctx, targetSet, attrName, diags)
	if diags.HasError() {
		return result
	}

	items, err := expandTrafficMatchingListItems(result.Type, values)
	if err != nil {
		diags.AddAttributeError(path.Root(attrName), "Invalid traffic matching list items", err.Error())
		return result
	}
	result.Items = items

	return result
}

func (r *trafficMatchingListResource) writeState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, list *client.TrafficMatchingList) {
	model, diagnostics := buildTrafficMatchingListStateModel(ctx, siteID, list)
	diags.Append(diagnostics...)
	if diags.HasError() {
		return
	}

	setStateIfNoError(ctx, state, diags, &model)
}

func buildTrafficMatchingListStateModel(ctx context.Context, siteID types.String, list *client.TrafficMatchingList) (trafficMatchingListResourceModel, diag.Diagnostics) {
	var diags diag.Diagnostics
	values, err := flattenTrafficMatchingListItems(list.Type, list.Items)
	if err != nil {
		diags.AddError("Unable to flatten traffic matching list", err.Error())
		return trafficMatchingListResourceModel{}, diags
	}

	ports := types.SetNull(types.StringType)
	ipv4Addresses := types.SetNull(types.StringType)
	ipv6Addresses := types.SetNull(types.StringType)

	var diagnostics diag.Diagnostics
	switch list.Type {
	case "PORTS":
		ports, diagnostics = stringSetValue(ctx, values)
	case "IPV4_ADDRESSES":
		ipv4Addresses, diagnostics = stringSetValue(ctx, values)
	case "IPV6_ADDRESSES":
		ipv6Addresses, diagnostics = stringSetValue(ctx, values)
	default:
		diags.AddError("Unsupported traffic matching list type", fmt.Sprintf("Unable to persist unsupported traffic matching list type %q.", list.Type))
		return trafficMatchingListResourceModel{}, diags
	}
	diags.Append(diagnostics...)
	if diags.HasError() {
		return trafficMatchingListResourceModel{}, diags
	}

	return trafficMatchingListResourceModel{
		ID:            types.StringValue(list.ID),
		SiteID:        siteID,
		Type:          types.StringValue(list.Type),
		Name:          types.StringValue(list.Name),
		Ports:         ports,
		IPv4Addresses: ipv4Addresses,
		IPv6Addresses: ipv6Addresses,
	}, diags
}

func validateTrafficMatchingListLookup(id, name types.String) error {
	lookupCount := 0
	if !id.IsNull() && id.ValueString() != "" {
		lookupCount++
	}
	if !name.IsNull() && name.ValueString() != "" {
		lookupCount++
	}
	if lookupCount != 1 {
		return fmt.Errorf("exactly one of `id` or `name` must be set")
	}
	return nil
}
