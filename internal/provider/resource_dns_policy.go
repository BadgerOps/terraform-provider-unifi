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
	_ resource.Resource                   = (*dnsPolicyResource)(nil)
	_ resource.ResourceWithConfigure      = (*dnsPolicyResource)(nil)
	_ resource.ResourceWithIdentity       = (*dnsPolicyResource)(nil)
	_ resource.ResourceWithImportState    = (*dnsPolicyResource)(nil)
	_ resource.ResourceWithValidateConfig = (*dnsPolicyResource)(nil)
)

var dnsPolicyTypes = stringOneOf{
	"A_RECORD",
	"AAAA_RECORD",
	"CNAME_RECORD",
	"MX_RECORD",
	"TXT_RECORD",
	"SRV_RECORD",
	"FORWARD_DOMAIN",
}

type dnsPolicyResource struct {
	providerData *providerData
}

type dnsPolicyResourceModel struct {
	ID               types.String `tfsdk:"id"`
	SiteID           types.String `tfsdk:"site_id"`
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

func NewDNSPolicyResource() resource.Resource {
	return &dnsPolicyResource{}
}

func (r *dnsPolicyResource) Metadata(_ context.Context, request resource.MetadataRequest, response *resource.MetadataResponse) {
	response.TypeName = request.ProviderTypeName + "_dns_policy"
}

func (r *dnsPolicyResource) Schema(_ context.Context, _ resource.SchemaRequest, response *resource.SchemaResponse) {
	response.Schema = schema.Schema{
		MarkdownDescription: "Manage a UniFi DNS policy. The active type-specific attributes depend on `type`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"site_id": schema.StringAttribute{
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringNotEmpty{}},
				MarkdownDescription: "Site UUID that owns the DNS policy. Changing the site replaces the DNS policy.",
			},
			"type": schema.StringAttribute{
				Required:            true,
				Validators:          []validator.String{dnsPolicyTypes},
				MarkdownDescription: "DNS policy type. Supported values: `A_RECORD`, `AAAA_RECORD`, `CNAME_RECORD`, `MX_RECORD`, `TXT_RECORD`, `SRV_RECORD`, `FORWARD_DOMAIN`.",
			},
			"enabled": schema.BoolAttribute{
				Required: true,
			},
			"domain": schema.StringAttribute{
				Required:   true,
				Validators: []validator.String{stringNotEmpty{}},
			},
			"ipv4_address": schema.StringAttribute{
				Optional:   true,
				Validators: []validator.String{ipv4AddressValidator{allowEmpty: true}},
			},
			"ipv6_address": schema.StringAttribute{
				Optional:   true,
				Validators: []validator.String{ipv6AddressValidator{allowEmpty: true}},
			},
			"target_domain": schema.StringAttribute{
				Optional: true,
			},
			"mail_server_domain": schema.StringAttribute{
				Optional: true,
			},
			"priority": schema.Int64Attribute{
				Optional: true,
			},
			"text": schema.StringAttribute{
				Optional: true,
			},
			"server_domain": schema.StringAttribute{
				Optional: true,
			},
			"service": schema.StringAttribute{
				Optional: true,
			},
			"protocol": schema.StringAttribute{
				Optional: true,
			},
			"port": schema.Int64Attribute{
				Optional: true,
			},
			"weight": schema.Int64Attribute{
				Optional: true,
			},
			"ip_address": schema.StringAttribute{
				Optional:   true,
				Validators: []validator.String{ipAddressValidator{allowEmpty: true}},
			},
			"ttl_seconds": schema.Int64Attribute{
				Optional: true,
			},
		},
	}
}

func (r *dnsPolicyResource) Configure(_ context.Context, request resource.ConfigureRequest, response *resource.ConfigureResponse) {
	r.providerData = configureResource(request, response)
}

func (r *dnsPolicyResource) ValidateConfig(ctx context.Context, request resource.ValidateConfigRequest, response *resource.ValidateConfigResponse) {
	var config dnsPolicyResourceModel
	response.Diagnostics.Append(request.Config.Get(ctx, &config)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateDNSPolicyModel(config, &response.Diagnostics)
}

func (r *dnsPolicyResource) IdentitySchema(_ context.Context, _ resource.IdentitySchemaRequest, response *resource.IdentitySchemaResponse) {
	response.IdentitySchema = siteObjectIdentitySchema("DNS policy UUID.")
}

func (r *dnsPolicyResource) Create(ctx context.Context, request resource.CreateRequest, response *resource.CreateResponse) {
	var plan dnsPolicyResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateDNSPolicyModel(plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiPolicy := expandDNSPolicy(plan)

	created, err := r.providerData.client.CreateDNSPolicy(ctx, plan.SiteID.ValueString(), apiPolicy)
	if err != nil {
		response.Diagnostics.AddError("Unable to create DNS policy", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, created)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), created.ID)
}

func (r *dnsPolicyResource) Read(ctx context.Context, request resource.ReadRequest, response *resource.ReadResponse) {
	var state dnsPolicyResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	dnsPolicy, err := r.providerData.client.GetDNSPolicy(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil {
		if client.IsNotFound(err) {
			response.State.RemoveResource(ctx)
			setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), state.ID.ValueString())
			return
		}
		response.Diagnostics.AddError("Unable to read DNS policy", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, state.SiteID, dnsPolicy)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, state.SiteID.ValueString(), dnsPolicy.ID)
}

func (r *dnsPolicyResource) Update(ctx context.Context, request resource.UpdateRequest, response *resource.UpdateResponse) {
	var plan dnsPolicyResourceModel
	response.Diagnostics.Append(request.Plan.Get(ctx, &plan)...)
	var state dnsPolicyResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	validateDNSPolicyModel(plan, &response.Diagnostics)
	if response.Diagnostics.HasError() {
		return
	}

	apiPolicy := expandDNSPolicy(plan)

	updated, err := r.providerData.client.UpdateDNSPolicy(ctx, plan.SiteID.ValueString(), state.ID.ValueString(), apiPolicy)
	if err != nil {
		response.Diagnostics.AddError("Unable to update DNS policy", err.Error())
		return
	}

	r.writeState(ctx, &response.State, &response.Diagnostics, plan.SiteID, updated)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, plan.SiteID.ValueString(), updated.ID)
}

func (r *dnsPolicyResource) Delete(ctx context.Context, request resource.DeleteRequest, response *resource.DeleteResponse) {
	var state dnsPolicyResourceModel
	response.Diagnostics.Append(request.State.Get(ctx, &state)...)
	if response.Diagnostics.HasError() {
		return
	}

	err := r.providerData.client.DeleteDNSPolicy(ctx, state.SiteID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		response.Diagnostics.AddError("Unable to delete DNS policy", err.Error())
	}
}

func (r *dnsPolicyResource) ImportState(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	importCompositeID(ctx, request, response)
}

func expandDNSPolicy(model dnsPolicyResourceModel) client.DNSPolicy {
	return client.DNSPolicy{
		Type:             model.Type.ValueString(),
		Enabled:          model.Enabled.ValueBool(),
		Domain:           stringPointerValue(model.Domain),
		IPv4Address:      stringPointerValue(model.IPv4Address),
		IPv6Address:      stringPointerValue(model.IPv6Address),
		TargetDomain:     stringPointerValue(model.TargetDomain),
		MailServerDomain: stringPointerValue(model.MailServerDomain),
		Priority:         int64PointerValue(model.Priority),
		Text:             stringPointerValue(model.Text),
		ServerDomain:     stringPointerValue(model.ServerDomain),
		Service:          stringPointerValue(model.Service),
		Protocol:         stringPointerValue(model.Protocol),
		Port:             int64PointerValue(model.Port),
		Weight:           int64PointerValue(model.Weight),
		IPAddress:        stringPointerValue(model.IPAddress),
		TTLSeconds:       int64PointerValue(model.TTLSeconds),
	}
}

var dnsPolicyRequiredFields = map[string][]string{
	"A_RECORD":       {"ipv4_address", "ttl_seconds"},
	"AAAA_RECORD":    {"ipv6_address", "ttl_seconds"},
	"CNAME_RECORD":   {"target_domain", "ttl_seconds"},
	"MX_RECORD":      {"mail_server_domain", "priority"},
	"TXT_RECORD":     {"text"},
	"SRV_RECORD":     {"server_domain", "service", "protocol", "port", "priority", "weight"},
	"FORWARD_DOMAIN": {"ip_address"},
}

type dnsFieldStatus struct {
	name          string
	isNull        bool
	isUnknown     bool
	isEmptyString bool
}

func dnsStringField(name string, value types.String) dnsFieldStatus {
	return dnsFieldStatus{
		name:          name,
		isNull:        value.IsNull(),
		isUnknown:     value.IsUnknown(),
		isEmptyString: isKnownValue(value) && value.ValueString() == "",
	}
}

func dnsInt64Field(name string, value types.Int64) dnsFieldStatus {
	return dnsFieldStatus{
		name:      name,
		isNull:    value.IsNull(),
		isUnknown: value.IsUnknown(),
	}
}

func validateDNSPolicyModel(model dnsPolicyResourceModel, diags *diag.Diagnostics) {
	if !isKnownValue(model.Type) {
		return
	}

	typeValue := model.Type.ValueString()
	required, ok := dnsPolicyRequiredFields[typeValue]
	if !ok {
		return
	}

	validateDNSRecordFields(model, typeValue, required, diags)
}

func validateDNSRecordFields(model dnsPolicyResourceModel, typeValue string, required []string, diags *diag.Diagnostics) {
	fields := []dnsFieldStatus{
		dnsStringField("ipv4_address", model.IPv4Address),
		dnsStringField("ipv6_address", model.IPv6Address),
		dnsStringField("target_domain", model.TargetDomain),
		dnsStringField("mail_server_domain", model.MailServerDomain),
		dnsInt64Field("priority", model.Priority),
		dnsStringField("text", model.Text),
		dnsStringField("server_domain", model.ServerDomain),
		dnsStringField("service", model.Service),
		dnsStringField("protocol", model.Protocol),
		dnsInt64Field("port", model.Port),
		dnsInt64Field("weight", model.Weight),
		dnsStringField("ip_address", model.IPAddress),
		dnsInt64Field("ttl_seconds", model.TTLSeconds),
	}

	allowed := make(map[string]bool, len(required))
	for _, field := range required {
		allowed[field] = true
	}

	for _, field := range fields {
		if field.isUnknown {
			continue
		}
		if allowed[field.name] {
			if field.isNull || field.isEmptyString {
				diags.AddAttributeError(
					path.Root(field.name),
					"Missing required attribute",
					fmt.Sprintf("%s is required when type is %s", field.name, typeValue),
				)
			}
			continue
		}
		if !field.isNull && !field.isEmptyString {
			diags.AddAttributeError(
				path.Root(field.name),
				"Invalid attribute for DNS policy type",
				fmt.Sprintf("%s is not valid when type is %s", field.name, typeValue),
			)
		}
	}
}

func (r *dnsPolicyResource) writeState(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, siteID types.String, dnsPolicy *client.DNSPolicy) {
	model := buildDNSPolicyStateModel(siteID, dnsPolicy)
	setStateIfNoError(ctx, state, diags, &model)
}

func buildDNSPolicyStateModel(siteID types.String, dnsPolicy *client.DNSPolicy) dnsPolicyResourceModel {
	return dnsPolicyResourceModel{
		ID:               types.StringValue(dnsPolicy.ID),
		SiteID:           siteID,
		Type:             types.StringValue(dnsPolicy.Type),
		Enabled:          types.BoolValue(dnsPolicy.Enabled),
		Domain:           nullableString(dnsPolicy.Domain),
		IPv4Address:      nullableString(dnsPolicy.IPv4Address),
		IPv6Address:      nullableString(dnsPolicy.IPv6Address),
		TargetDomain:     nullableString(dnsPolicy.TargetDomain),
		MailServerDomain: nullableString(dnsPolicy.MailServerDomain),
		Priority:         nullableInt64(dnsPolicy.Priority),
		Text:             nullableString(dnsPolicy.Text),
		ServerDomain:     nullableString(dnsPolicy.ServerDomain),
		Service:          nullableString(dnsPolicy.Service),
		Protocol:         nullableString(dnsPolicy.Protocol),
		Port:             nullableInt64(dnsPolicy.Port),
		Weight:           nullableInt64(dnsPolicy.Weight),
		IPAddress:        nullableString(dnsPolicy.IPAddress),
		TTLSeconds:       nullableInt64(dnsPolicy.TTLSeconds),
	}
}
