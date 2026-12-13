package provider

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	frameworkpath "github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func configureResource(request resource.ConfigureRequest, response *resource.ConfigureResponse) *providerData {
	if request.ProviderData == nil {
		return nil
	}

	providerData, ok := request.ProviderData.(*providerData)
	if !ok {
		response.Diagnostics.AddError("Unexpected provider data type", "The provider data could not be converted to the expected client configuration.")
		return nil
	}

	return providerData
}

// setStateIfNoError writes model to Terraform state only when diagnostics
// contain no errors, preventing partial or invalid flattened models from
// overwriting prior state.
func setStateIfNoError(ctx context.Context, state *tfsdk.State, diags *diag.Diagnostics, model any) {
	if diags.HasError() {
		return
	}
	diags.Append(state.Set(ctx, model)...)
}

func parseCompositeImportID(raw string) (string, string, error) {
	parts := strings.Split(strings.TrimSpace(raw), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("expected import ID in the form <site_id>/<resource_id>")
	}

	return parts[0], parts[1], nil
}

func validateIDOrNameLookup(id, name types.String) error {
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

func validateInt64OrNameLookup(id types.Int64, name types.String) error {
	lookupCount := 0
	if !id.IsNull() {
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

func validateCodeOrNameLookup(code, name types.String) error {
	lookupCount := 0
	if !code.IsNull() && code.ValueString() != "" {
		lookupCount++
	}
	if !name.IsNull() && name.ValueString() != "" {
		lookupCount++
	}
	if lookupCount != 1 {
		return fmt.Errorf("exactly one of `code` or `name` must be set")
	}

	return nil
}

type siteObjectIdentityModel struct {
	SiteID types.String `tfsdk:"site_id"`
	ID     types.String `tfsdk:"id"`
}

type dhcpReservationIdentityModel struct {
	SiteID     types.String `tfsdk:"site_id"`
	MACAddress types.String `tfsdk:"mac_address"`
}

func siteObjectIdentitySchema(idDescription string) identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"site_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Site UUID that owns the resource.",
			},
			"id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       idDescription,
			},
		},
	}
}

func dhcpReservationIdentitySchema() identityschema.Schema {
	return identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"site_id": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Site UUID that owns the DHCP reservation.",
			},
			"mac_address": identityschema.StringAttribute{
				RequiredForImport: true,
				Description:       "Client MAC address for the DHCP reservation.",
			},
		},
	}
}

func setSiteObjectIdentity(ctx context.Context, identity *tfsdk.ResourceIdentity, diags *diag.Diagnostics, siteID, id string) {
	if identity == nil {
		return
	}
	diags.Append(identity.Set(ctx, &siteObjectIdentityModel{
		SiteID: types.StringValue(siteID),
		ID:     types.StringValue(id),
	})...)
}

func setDHCPReservationIdentity(ctx context.Context, identity *tfsdk.ResourceIdentity, diags *diag.Diagnostics, siteID, macAddress string) {
	if identity == nil {
		return
	}
	diags.Append(identity.Set(ctx, &dhcpReservationIdentityModel{
		SiteID:     types.StringValue(siteID),
		MACAddress: types.StringValue(normalizeMACAddress(macAddress)),
	})...)
}

func importCompositeID(ctx context.Context, request resource.ImportStateRequest, response *resource.ImportStateResponse) {
	var siteID, resourceID string

	switch {
	case request.ID != "":
		var err error
		siteID, resourceID, err = parseCompositeImportID(request.ID)
		if err != nil {
			response.Diagnostics.AddError("Invalid import identifier", err.Error())
			return
		}
	case request.Identity != nil:
		var identity siteObjectIdentityModel
		response.Diagnostics.Append(request.Identity.Get(ctx, &identity)...)
		if response.Diagnostics.HasError() {
			return
		}
		siteID = strings.TrimSpace(identity.SiteID.ValueString())
		resourceID = strings.TrimSpace(identity.ID.ValueString())
		if siteID == "" || resourceID == "" {
			response.Diagnostics.AddError("Invalid import identity", "Both `site_id` and `id` must be non-empty in the import identity.")
			return
		}
	default:
		response.Diagnostics.AddError("Invalid import identifier", "expected import ID in the form <site_id>/<resource_id>")
		return
	}

	response.Diagnostics.Append(response.State.SetAttribute(ctx, frameworkpath.Root("site_id"), siteID)...)
	response.Diagnostics.Append(response.State.SetAttribute(ctx, frameworkpath.Root("id"), resourceID)...)
	setSiteObjectIdentity(ctx, response.Identity, &response.Diagnostics, siteID, resourceID)
}

func stringSetValue(ctx context.Context, values []string) (types.Set, diag.Diagnostics) {
	if len(values) == 0 {
		return types.SetNull(types.StringType), nil
	}

	return types.SetValueFrom(ctx, types.StringType, values)
}

func stringListValue(ctx context.Context, values []string) (types.List, diag.Diagnostics) {
	if values == nil {
		values = []string{}
	}
	return types.ListValueFrom(ctx, types.StringType, values)
}

func float64SetValue(ctx context.Context, values []float64) (types.Set, diag.Diagnostics) {
	if len(values) == 0 {
		return types.SetNull(types.Float64Type), nil
	}

	return types.SetValueFrom(ctx, types.Float64Type, values)
}

func int64SetValue(ctx context.Context, values []int64) (types.Set, diag.Diagnostics) {
	if len(values) == 0 {
		return types.SetNull(types.Int64Type), nil
	}

	return types.SetValueFrom(ctx, types.Int64Type, values)
}

func setToStrings(ctx context.Context, value types.Set, path string, diags *diag.Diagnostics) []string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var values []string
	diags.Append(value.ElementsAs(ctx, &values, false)...)
	if diags.HasError() {
		diags.AddError("Invalid set value", fmt.Sprintf("Unable to decode `%s` into a string slice.", path))
	}

	return values
}

func listToStrings(ctx context.Context, value types.List, path string, diags *diag.Diagnostics) []string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var values []string
	diags.Append(value.ElementsAs(ctx, &values, false)...)
	if diags.HasError() {
		diags.AddError("Invalid list value", fmt.Sprintf("Unable to decode `%s` into a string slice.", path))
	}

	return values
}

func setToFloat64s(ctx context.Context, value types.Set, path string, diags *diag.Diagnostics) []float64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var values []float64
	diags.Append(value.ElementsAs(ctx, &values, false)...)
	if diags.HasError() {
		diags.AddError("Invalid set value", fmt.Sprintf("Unable to decode `%s` into a float set.", path))
	}

	return values
}

func setToInt64s(ctx context.Context, value types.Set, path string, diags *diag.Diagnostics) []int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	var values []int64
	diags.Append(value.ElementsAs(ctx, &values, false)...)
	if diags.HasError() {
		diags.AddError("Invalid set value", fmt.Sprintf("Unable to decode `%s` into an integer set.", path))
	}

	return values
}

func stringPointerValue(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	contents := value.ValueString()
	return &contents
}

func boolPointerValue(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	contents := value.ValueBool()
	return &contents
}

func int64PointerValue(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	contents := value.ValueInt64()
	return &contents
}

func boolValueOrFalse(value types.Bool) bool {
	return !value.IsNull() && !value.IsUnknown() && value.ValueBool()
}

func nullableString(value *string) types.String {
	if value == nil {
		return types.StringNull()
	}
	return types.StringValue(*value)
}

func nullableBool(value *bool) types.Bool {
	if value == nil {
		return types.BoolNull()
	}
	return types.BoolValue(*value)
}

func nullableInt64(value *int64) types.Int64 {
	if value == nil {
		return types.Int64Null()
	}
	return types.Int64Value(*value)
}

// isKnownValue reports whether a configuration value is set and known. Plan-time
// validation skips forbidden-value and enum checks on unknown values; the same
// rules run again at apply, when every value is known.
func isKnownValue(value attr.Value) bool {
	return !value.IsNull() && !value.IsUnknown()
}

// stringOneOf validates a fixed set of accepted string values.
type stringOneOf []string

func (v stringOneOf) Description(context.Context) string {
	return "Must be one of: " + strings.Join(v, ", ")
}
func (v stringOneOf) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }
func (v stringOneOf) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, value := range v {
		if req.ConfigValue.ValueString() == value {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid string value", fmt.Sprintf("%s; got %q.", v.Description(ctx), req.ConfigValue.ValueString()))
}

// stringNotEmpty validates that a known string value is not empty or whitespace-only.
type stringNotEmpty struct{}

func (stringNotEmpty) Description(context.Context) string {
	return "Must not be empty"
}
func (v stringNotEmpty) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }
func (v stringNotEmpty) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !isKnownValue(req.ConfigValue) {
		return
	}
	if strings.TrimSpace(req.ConfigValue.ValueString()) == "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Empty string value", "Value must not be empty.")
	}
}

// int64Between validates that a known integer value falls within [min, max].
type int64Between struct {
	min int64
	max int64
}

func (v int64Between) Description(context.Context) string {
	return fmt.Sprintf("Must be between %d and %d", v.min, v.max)
}
func (v int64Between) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }
func (v int64Between) ValidateInt64(ctx context.Context, req validator.Int64Request, resp *validator.Int64Response) {
	if !isKnownValue(req.ConfigValue) {
		return
	}
	value := req.ConfigValue.ValueInt64()
	if value < v.min || value > v.max {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid integer value", fmt.Sprintf("%s; got %d.", v.Description(ctx), value))
	}
}

// stringSetOneOf validates that every known string element in a set is in the allowed list.
type stringSetOneOf []string

func (v stringSetOneOf) Description(context.Context) string {
	return "Each element must be one of: " + strings.Join(v, ", ")
}
func (v stringSetOneOf) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }
func (v stringSetOneOf) ValidateSet(ctx context.Context, req validator.SetRequest, resp *validator.SetResponse) {
	if !isKnownValue(req.ConfigValue) {
		return
	}
	for _, element := range req.ConfigValue.Elements() {
		strVal, ok := element.(types.String)
		if !ok || !isKnownValue(strVal) {
			continue
		}
		if !stringSliceContains(v, strVal.ValueString()) {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid set element", fmt.Sprintf("%s; got %q.", v.Description(ctx), strVal.ValueString()))
		}
	}
}

func stringSliceContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

// knownStringSetValues returns the known string elements of a set without
// failing when individual elements are unknown at plan time.
func knownStringSetValues(value types.Set) []string {
	if !isKnownValue(value) {
		return nil
	}
	elements := value.Elements()
	values := make([]string, 0, len(elements))
	for _, element := range elements {
		strVal, ok := element.(types.String)
		if ok && isKnownValue(strVal) {
			values = append(values, strVal.ValueString())
		}
	}
	return values
}

// isIPAddress reports whether value is a single IPv4 or IPv6 address. An
// IPv4-mapped IPv6 address is refused, as the controller refuses it.
func isIPAddress(value string) bool {
	address, err := netip.ParseAddr(value)
	return err == nil && !address.Is4In6()
}

// isIPPrefix reports whether value is an IPv4 or IPv6 CIDR prefix with no host
// bits set. The controller rejects IPv4 host bits and stores IPv6 prefixes as
// sent, so one spelling per subnet keeps configuration and state identical.
func isIPPrefix(value string) bool {
	prefix, err := netip.ParsePrefix(value)
	return err == nil && !prefix.Addr().Is4In6() && prefix == prefix.Masked()
}

// isIPv4Address reports whether value is a single IPv4 address.
func isIPv4Address(value string) bool {
	address, err := netip.ParseAddr(value)
	return err == nil && address.Is4()
}

// isIPv6Address reports whether value is a single IPv6 address (excluding IPv4-mapped IPv6).
func isIPv6Address(value string) bool {
	address, err := netip.ParseAddr(value)
	return err == nil && address.Is6() && !address.Is4In6()
}

// isIPv4Prefix reports whether value is an IPv4 CIDR prefix with no host bits
// set, the form the controller stores; an unmasked prefix would come back
// normalised and show as a perpetual diff.
func isIPv4Prefix(value string) bool {
	prefix, err := netip.ParsePrefix(value)
	return err == nil && prefix.Addr().Is4() && prefix == prefix.Masked()
}

// ipv4AddressValidator accepts a single IPv4 address with no prefix or zone.
type ipv4AddressValidator struct {
	allowEmpty bool
}

func (ipv4AddressValidator) Description(context.Context) string {
	return "Must be an IPv4 address."
}
func (v ipv4AddressValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v ipv4AddressValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if v.allowEmpty && value == "" {
		return
	}
	if !isIPv4Address(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid "+req.Path.String(), fmt.Sprintf("%s; got %q.", v.Description(ctx), value))
	}
}

// ipv6AddressValidator accepts a single IPv6 address with no prefix or zone.
type ipv6AddressValidator struct {
	allowEmpty bool
}

func (ipv6AddressValidator) Description(context.Context) string {
	return "Must be an IPv6 address."
}
func (v ipv6AddressValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v ipv6AddressValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if v.allowEmpty && value == "" {
		return
	}
	if !isIPv6Address(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid "+req.Path.String(), fmt.Sprintf("%s; got %q.", v.Description(ctx), value))
	}
}

// ipAddressValidator accepts a single IPv4 or IPv6 address with no prefix or zone.
type ipAddressValidator struct {
	allowEmpty bool
}

func (ipAddressValidator) Description(context.Context) string {
	return "Must be an IPv4 or IPv6 address."
}
func (v ipAddressValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v ipAddressValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if v.allowEmpty && value == "" {
		return
	}
	if !isIPAddress(value) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid "+req.Path.String(), fmt.Sprintf("%s; got %q.", v.Description(ctx), value))
	}
}

var (
	lowerCaseMAC       = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)
	caseInsensitiveMAC = regexp.MustCompile(`^[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){5}$`)
)

// lowerCaseMACValidator accepts a MAC address in lower case with colons, the
// form the controller and an import use, so a configuration can't differ from
// imported state only by case (which would force a replacement).
type lowerCaseMACValidator struct{}

func (lowerCaseMACValidator) Description(context.Context) string {
	return "Must be a MAC address in lower case with colons, for example 0c:ea:14:00:00:01"
}
func (v lowerCaseMACValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v lowerCaseMACValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || lowerCaseMAC.MatchString(req.ConfigValue.ValueString()) {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid MAC address", fmt.Sprintf("%s; got %q.", v.Description(ctx), req.ConfigValue.ValueString()))
}

// caseInsensitiveMACValidator accepts a colon-separated MAC address in any
// letter case, preserving compatibility for resources whose identity comparison
// is case-insensitive.
type caseInsensitiveMACValidator struct{}

func (caseInsensitiveMACValidator) Description(context.Context) string {
	return "Must be a MAC address with colons, for example 0c:ea:14:00:00:01"
}
func (v caseInsensitiveMACValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}
func (v caseInsensitiveMACValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || caseInsensitiveMAC.MatchString(req.ConfigValue.ValueString()) {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid MAC address", fmt.Sprintf("%s; got %q.", v.Description(ctx), req.ConfigValue.ValueString()))
}

// exactlyOneOfDataSourceConfigValidator enforces that exactly one of the
// specified root attributes is configured on a data source while deferring
// checks when any candidate selector is unknown at plan time.
type exactlyOneOfDataSourceConfigValidator struct {
	paths []frameworkpath.Path
}

func exactlyOneOfDataSourceConfig(attrNames ...string) datasource.ConfigValidator {
	paths := make([]frameworkpath.Path, 0, len(attrNames))
	for _, name := range attrNames {
		paths = append(paths, frameworkpath.Root(name))
	}
	return exactlyOneOfDataSourceConfigValidator{paths: paths}
}

func (v exactlyOneOfDataSourceConfigValidator) Description(context.Context) string {
	names := make([]string, 0, len(v.paths))
	for _, p := range v.paths {
		names = append(names, fmt.Sprintf("`%s`", p.String()))
	}
	if len(names) == 2 {
		return fmt.Sprintf("Exactly one of %s or %s must be set.", names[0], names[1])
	}
	if len(names) > 2 {
		return fmt.Sprintf("Exactly one of %s, or %s must be set.", strings.Join(names[:len(names)-1], ", "), names[len(names)-1])
	}
	return fmt.Sprintf("Attribute %s must be set.", strings.Join(names, ", "))
}

func (v exactlyOneOfDataSourceConfigValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v exactlyOneOfDataSourceConfigValidator) ValidateDataSource(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var setCount, unknownCount int
	for _, p := range v.paths {
		var val attr.Value
		diags := req.Config.GetAttribute(ctx, p, &val)
		resp.Diagnostics.Append(diags...)
		if diags.HasError() {
			return
		}
		if val == nil || val.IsNull() {
			continue
		}
		if val.IsUnknown() {
			unknownCount++
			continue
		}
		if strVal, ok := val.(types.String); ok && strVal.ValueString() == "" {
			continue
		}
		setCount++
	}

	if setCount > 1 {
		resp.Diagnostics.AddError("Conflicting lookup selectors", v.Description(ctx))
		return
	}
	if setCount == 0 && unknownCount == 0 {
		resp.Diagnostics.AddError("Missing lookup selector", v.Description(ctx))
	}
}
