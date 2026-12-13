package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	deviceFeatures = stringOneOf{"switching", "accessPoint", "gateway"}
	deviceStates   = stringOneOf{
		"ONLINE",
		"OFFLINE",
		"PENDING_ADOPTION",
		"UPDATING",
		"GETTING_READY",
		"ADOPTING",
		"DELETING",
		"CONNECTION_INTERRUPTED",
		"ISOLATED",
		"U5G_INCORRECT_TOPOLOGY",
	}
	portForwardProtocols     = stringOneOf{"tcp", "udp", "tcp_udp"}
	vpnServerTypes           = stringOneOf{"OPENVPN", "WIREGUARD", "L2TP", "PPTP", "UID"}
	siteToSiteVPNTunnelTypes = stringOneOf{"OPENVPN", "IPSEC", "WIREGUARD"}
	lagTypes                 = stringOneOf{"LOCAL", "SWITCH_STACK", "MULTI_CHASSIS"}
)

func configureDataSource(request datasource.ConfigureRequest, response *datasource.ConfigureResponse) *providerData {
	if request.ProviderData == nil {
		return nil
	}

	data, ok := request.ProviderData.(*providerData)
	if !ok {
		response.Diagnostics.AddError("Unexpected provider data type", fmt.Sprintf("Expected *providerData, got %T.", request.ProviderData))
		return nil
	}

	return data
}

// validRegexValidator validates that a known string attribute is a valid Go regular expression.
type validRegexValidator struct{}

func (validRegexValidator) Description(context.Context) string {
	return "Must be a valid regular expression"
}

func (v validRegexValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v validRegexValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if !isKnownValue(req.ConfigValue) || req.ConfigValue.ValueString() == "" {
		return
	}
	if _, err := regexp.Compile(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid regular expression", fmt.Sprintf("Unable to compile regular expression %q: %s", req.ConfigValue.ValueString(), err.Error()))
	}
}

func compileOptionalRegex(value types.String, attrName string, diags *diag.Diagnostics) *regexp.Regexp {
	if value.IsNull() || value.IsUnknown() || value.ValueString() == "" {
		return nil
	}
	re, err := regexp.Compile(value.ValueString())
	if err != nil {
		diags.AddError(fmt.Sprintf("Invalid %s", attrName), fmt.Sprintf("Unable to compile regular expression %q: %s", value.ValueString(), err.Error()))
		return nil
	}
	return re
}

func matchesOptionalRegex(re *regexp.Regexp, value string) bool {
	if re == nil {
		return true
	}
	return re.MatchString(value)
}

func matchesOptionalBool(filter types.Bool, value bool) bool {
	if filter.IsNull() || filter.IsUnknown() {
		return true
	}
	return filter.ValueBool() == value
}

func matchesOptionalString(filter types.String, value string) bool {
	if filter.IsNull() || filter.IsUnknown() || filter.ValueString() == "" {
		return true
	}
	return filter.ValueString() == value
}
