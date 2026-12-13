package provider

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	rschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func runValidateConfig(t *testing.T, r resource.ResourceWithValidateConfig, model any) diag.Diagnostics {
	t.Helper()

	ctx := context.Background()
	var schemaResponse resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResponse)
	if schemaResponse.Diagnostics.HasError() {
		t.Fatalf("Schema() diagnostics = %v", schemaResponse.Diagnostics)
	}

	plan := tfsdk.Plan{
		Schema: schemaResponse.Schema,
		Raw:    tftypes.NewValue(schemaResponse.Schema.Type().TerraformType(ctx), nil),
	}
	if diagnostics := plan.Set(ctx, model); diagnostics.HasError() {
		t.Fatalf("plan.Set() diagnostics = %v", diagnostics)
	}

	var response resource.ValidateConfigResponse
	r.ValidateConfig(ctx, resource.ValidateConfigRequest{
		Config: tfsdk.Config{
			Schema: schemaResponse.Schema,
			Raw:    plan.Raw,
		},
	}, &response)
	return response.Diagnostics
}

func assertDiagPaths(t *testing.T, diagnostics diag.Diagnostics, wantPaths ...path.Path) {
	t.Helper()

	var gotPaths []path.Path
	for _, d := range diagnostics.Errors() {
		withPath, ok := d.(diag.DiagnosticWithPath)
		if !ok {
			t.Fatalf("error diagnostic %q has no attribute path", d.Detail())
		}
		gotPaths = append(gotPaths, withPath.Path())
	}

	for _, want := range wantPaths {
		found := false
		for _, got := range gotPaths {
			if got.Equal(want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected error diagnostic at path %s, got paths %v (all diagnostics: %v)", want, gotPaths, diagnostics)
		}
	}
}

func TestSharedSchemaValidators(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("stringOneOf", func(t *testing.T) {
		t.Parallel()
		v := stringOneOf{"ALPHA", "BETA"}
		attrPath := path.Root("mode")

		for _, val := range []types.String{types.StringNull(), types.StringUnknown(), types.StringValue("ALPHA"), types.StringValue("BETA")} {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{Path: attrPath, ConfigValue: val}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("stringOneOf(%v) unexpected diagnostics: %v", val, resp.Diagnostics)
			}
		}

		var resp validator.StringResponse
		v.ValidateString(ctx, validator.StringRequest{Path: attrPath, ConfigValue: types.StringValue("GAMMA")}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("stringOneOf(GAMMA) expected error, got none")
		}
		assertDiagPaths(t, resp.Diagnostics, attrPath)
	})

	t.Run("stringNotEmpty", func(t *testing.T) {
		t.Parallel()
		v := stringNotEmpty{}
		attrPath := path.Root("name")

		for _, val := range []types.String{types.StringNull(), types.StringUnknown(), types.StringValue("office")} {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{Path: attrPath, ConfigValue: val}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("stringNotEmpty(%v) unexpected diagnostics: %v", val, resp.Diagnostics)
			}
		}

		for _, val := range []string{"", "   "} {
			var resp validator.StringResponse
			v.ValidateString(ctx, validator.StringRequest{Path: attrPath, ConfigValue: types.StringValue(val)}, &resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("stringNotEmpty(%q) expected error, got none", val)
			}
			assertDiagPaths(t, resp.Diagnostics, attrPath)
		}
	})

	t.Run("int64Between", func(t *testing.T) {
		t.Parallel()
		v := int64Between{min: 0, max: 255}
		attrPath := path.Root("protocol_number")

		for _, val := range []types.Int64{types.Int64Null(), types.Int64Unknown(), types.Int64Value(0), types.Int64Value(47), types.Int64Value(255)} {
			var resp validator.Int64Response
			v.ValidateInt64(ctx, validator.Int64Request{Path: attrPath, ConfigValue: val}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("int64Between(%v) unexpected diagnostics: %v", val, resp.Diagnostics)
			}
		}

		for _, val := range []int64{-1, 256} {
			var resp validator.Int64Response
			v.ValidateInt64(ctx, validator.Int64Request{Path: attrPath, ConfigValue: types.Int64Value(val)}, &resp)
			if !resp.Diagnostics.HasError() {
				t.Fatalf("int64Between(%d) expected error, got none", val)
			}
			assertDiagPaths(t, resp.Diagnostics, attrPath)
		}
	})

	t.Run("stringSetOneOf", func(t *testing.T) {
		t.Parallel()
		v := stringSetOneOf{"TCP", "UDP"}
		attrPath := path.Root("protocol_filter")

		validSet := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("TCP")})
		unknownElemSet := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("TCP"), types.StringUnknown()})
		for _, val := range []types.Set{types.SetNull(types.StringType), types.SetUnknown(types.StringType), validSet, unknownElemSet} {
			var resp validator.SetResponse
			v.ValidateSet(ctx, validator.SetRequest{Path: attrPath, ConfigValue: val}, &resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("stringSetOneOf(%v) unexpected diagnostics: %v", val, resp.Diagnostics)
			}
		}

		invalidSet := types.SetValueMust(types.StringType, []attr.Value{types.StringValue("TCP"), types.StringValue("ICMP")})
		var resp validator.SetResponse
		v.ValidateSet(ctx, validator.SetRequest{Path: attrPath, ConfigValue: invalidSet}, &resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("stringSetOneOf(ICMP) expected error, got none")
		}
		assertDiagPaths(t, resp.Diagnostics, attrPath)
	})
}

func TestDNSPolicyResourceValidateConfig(t *testing.T) {
	t.Parallel()
	r := &dnsPolicyResource{}

	t.Run("rejects multiple invalid fields in single pass with attribute paths", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, dnsPolicyResourceModel{
			Type:        types.StringValue("A_RECORD"),
			Enabled:     types.BoolValue(true),
			Domain:      types.StringValue("app.example.com"),
			IPv4Address: types.StringNull(),
			IPv6Address: types.StringValue("2001:db8::1"),
			TTLSeconds:  types.Int64Null(),
		})
		if diags.ErrorsCount() < 3 {
			t.Fatalf("expected at least 3 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags,
			path.Root("ipv4_address"),
			path.Root("ipv6_address"),
			path.Root("ttl_seconds"),
		)
	})

	t.Run("treats empty string in disallowed field as absent", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, dnsPolicyResourceModel{
			Type:         types.StringValue("CNAME_RECORD"),
			Enabled:      types.BoolValue(true),
			Domain:       types.StringValue("alias.example"),
			TargetDomain: types.StringValue("a.example"),
			TTLSeconds:   types.Int64Value(60),
			IPv4Address:  types.StringValue(""),
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics when disallowed field is empty string: %v", diags)
		}
	})

	t.Run("skips unknown values safely", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, dnsPolicyResourceModel{
			Type:        types.StringValue("A_RECORD"),
			Enabled:     types.BoolValue(true),
			Domain:      types.StringUnknown(),
			IPv4Address: types.StringUnknown(),
			IPv6Address: types.StringUnknown(),
			TTLSeconds:  types.Int64Unknown(),
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics with unknown values: %v", diags)
		}
	})
}

func TestTrafficMatchingListResourceValidateConfig(t *testing.T) {
	t.Parallel()
	r := &trafficMatchingListResource{}

	t.Run("accumulates missing target set and forbidden set errors", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, trafficMatchingListResourceModel{
			Type:          types.StringValue("PORTS"),
			Name:          types.StringValue("web-ports"),
			Ports:         types.SetNull(types.StringType),
			IPv4Addresses: types.SetValueMust(types.StringType, []attr.Value{types.StringValue("192.0.2.1")}),
			IPv6Addresses: types.SetNull(types.StringType),
		})
		if diags.ErrorsCount() < 2 {
			t.Fatalf("expected at least 2 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags,
			path.Root("ports"),
			path.Root("ipv4_addresses"),
		)
	})

	t.Run("skips unknown type and sets safely", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, trafficMatchingListResourceModel{
			Type:          types.StringValue("IPV4_ADDRESSES"),
			Name:          types.StringValue("servers"),
			Ports:         types.SetUnknown(types.StringType),
			IPv4Addresses: types.SetUnknown(types.StringType),
			IPv6Addresses: types.SetNull(types.StringType),
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics with unknown values: %v", diags)
		}
	})
}

func TestNetworkResourceValidateConfig(t *testing.T) {
	t.Parallel()
	r := &networkResource{}

	t.Run("accumulates unmanaged network errors with exact paths", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, networkResourceModel{
			Management:            types.StringValue("UNMANAGED"),
			Name:                  types.StringValue("vlan-only"),
			Enabled:               types.BoolValue(true),
			VLANID:                types.Int64Value(20),
			ZoneID:                types.StringValue("zone-1"),
			DeviceID:              types.StringValue("dev-1"),
			InternetAccessEnabled: types.BoolValue(true),
			DHCPGuarding:          types.ObjectNull(networkDHCPGuardingAttrTypes()),
			IPv4Configuration:     types.ObjectNull(networkIPv4ConfigurationAttrTypes()),
		})
		if diags.ErrorsCount() < 3 {
			t.Fatalf("expected at least 3 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags,
			path.Root("zone_id"),
			path.Root("device_id"),
			path.Root("internet_access_enabled"),
		)
	})

	t.Run("accumulates nested dhcp errors with nested paths", func(t *testing.T) {
		t.Parallel()
		dhcpObj := objectWith(t, networkIPv4DHCPConfigurationAttrTypes(), map[string]attr.Value{
			"mode":             types.StringValue("RELAY"),
			"start_ip_address": types.StringValue("10.0.10.10"),
		})
		ipv4Obj := objectWith(t, networkIPv4ConfigurationAttrTypes(), map[string]attr.Value{
			"auto_scale_enabled": types.BoolValue(false),
			"host_ip_address":    types.StringValue("10.0.10.1"),
			"prefix_length":      types.Int64Value(24),
			"dhcp_configuration": dhcpObj,
		})
		diags := runValidateConfig(t, r, networkResourceModel{
			Management:            types.StringValue("GATEWAY"),
			Name:                  types.StringValue("corp"),
			Enabled:               types.BoolValue(true),
			VLANID:                types.Int64Value(10),
			IsolationEnabled:      types.BoolNull(),
			CellularBackupEnabled: types.BoolValue(false),
			InternetAccessEnabled: types.BoolValue(true),
			MDNSForwardingEnabled: types.BoolValue(false),
			DHCPGuarding:          types.ObjectNull(networkDHCPGuardingAttrTypes()),
			IPv4Configuration:     ipv4Obj,
		})
		if diags.ErrorsCount() < 2 {
			t.Fatalf("expected at least 2 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags,
			path.Root("isolation_enabled"),
			path.Root("ipv4_configuration").AtName("dhcp_configuration").AtName("dhcp_server_ip_addresses"),
		)
	})

	t.Run("skips unknown values safely", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, networkResourceModel{
			Management:            types.StringValue("GATEWAY"),
			Name:                  types.StringUnknown(),
			Enabled:               types.BoolUnknown(),
			VLANID:                types.Int64Unknown(),
			IsolationEnabled:      types.BoolUnknown(),
			CellularBackupEnabled: types.BoolUnknown(),
			InternetAccessEnabled: types.BoolUnknown(),
			MDNSForwardingEnabled: types.BoolUnknown(),
			DHCPGuarding:          types.ObjectUnknown(networkDHCPGuardingAttrTypes()),
			IPv4Configuration:     types.ObjectUnknown(networkIPv4ConfigurationAttrTypes()),
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics with unknown values: %v", diags)
		}
	})

	t.Run("optional dhcp ip fields allow empty string while required host_ip_address rejects it", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()
		var schemaResp resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Fatalf("Schema() diagnostics = %v", schemaResp.Diagnostics)
		}

		ipv4Attr, ok := schemaResp.Schema.Attributes["ipv4_configuration"].(rschema.SingleNestedAttribute)
		if !ok {
			t.Fatal("expected ipv4_configuration SingleNestedAttribute")
		}
		hostIPAttr, ok := ipv4Attr.Attributes["host_ip_address"].(rschema.StringAttribute)
		if !ok {
			t.Fatal("expected ipv4_configuration.host_ip_address StringAttribute")
		}
		for _, v := range hostIPAttr.Validators {
			runStringValidator(t, v,
				[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue("10.0.10.1")},
				[]types.String{types.StringValue(""), types.StringValue("not-an-ip"), types.StringValue("2001:db8::1")},
			)
		}

		dhcpAttr, ok := ipv4Attr.Attributes["dhcp_configuration"].(rschema.SingleNestedAttribute)
		if !ok {
			t.Fatal("expected ipv4_configuration.dhcp_configuration SingleNestedAttribute")
		}
		for _, field := range []string{"start_ip_address", "end_ip_address", "gateway_ip_address_override"} {
			strAttr, ok := dhcpAttr.Attributes[field].(rschema.StringAttribute)
			if !ok {
				t.Fatalf("expected dhcp_configuration.%s StringAttribute", field)
			}
			if len(strAttr.Validators) == 0 {
				t.Fatalf("expected validators on dhcp_configuration.%s", field)
			}
			for _, v := range strAttr.Validators {
				runStringValidator(t, v,
					[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue(""), types.StringValue("10.0.10.1")},
					[]types.String{types.StringValue("not-an-ip"), types.StringValue("2001:db8::1"), types.StringValue("::ffff:10.0.10.1")},
				)
			}
		}
	})
}

func TestACLRuleResourceValidateConfig(t *testing.T) {
	t.Parallel()
	r := &aclRuleResource{}

	t.Run("accumulates ipv4 rule and nested ip filter errors with exact paths", func(t *testing.T) {
		t.Parallel()
		srcIP := objectWith(t, aclIPFilterAttrTypes(), map[string]attr.Value{
			"type":        types.StringValue("IP_ADDRESSES_OR_SUBNETS"),
			"network_ids": types.SetValueMust(types.StringType, []attr.Value{types.StringValue("net-1")}),
		})
		srcMAC := objectWith(t, aclMACFilterAttrTypes(), map[string]attr.Value{
			"type":          types.StringValue("MAC_ADDRESSES"),
			"mac_addresses": types.SetValueMust(types.StringType, []attr.Value{types.StringValue("aa:bb:cc:dd:ee:ff")}),
		})
		diags := runValidateConfig(t, r, aclRuleResourceModel{
			Type:                 types.StringValue("IPV4"),
			Enabled:              types.BoolValue(true),
			Name:                 types.StringValue("block-iot"),
			Action:               types.StringValue("BLOCK"),
			EnforcingDeviceIDs:   types.SetNull(types.StringType),
			ProtocolFilter:       types.SetNull(types.StringType),
			SourceIPFilter:       srcIP,
			DestinationIPFilter:  types.ObjectNull(aclIPFilterAttrTypes()),
			SourceMACFilter:      srcMAC,
			DestinationMACFilter: types.ObjectNull(aclMACFilterAttrTypes()),
		})
		if diags.ErrorsCount() < 3 {
			t.Fatalf("expected at least 3 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags,
			path.Root("source_mac_filter"),
			path.Root("source_ip_filter").AtName("ip_addresses_or_subnets"),
			path.Root("source_ip_filter").AtName("network_ids"),
		)
	})

	t.Run("skips unknown nested filters safely", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, aclRuleResourceModel{
			Type:                 types.StringValue("IPV4"),
			Enabled:              types.BoolValue(true),
			Name:                 types.StringValue("dynamic-acl"),
			Action:               types.StringValue("ALLOW"),
			EnforcingDeviceIDs:   types.SetUnknown(types.StringType),
			ProtocolFilter:       types.SetUnknown(types.StringType),
			SourceIPFilter:       types.ObjectUnknown(aclIPFilterAttrTypes()),
			DestinationIPFilter:  types.ObjectNull(aclIPFilterAttrTypes()),
			SourceMACFilter:      types.ObjectNull(aclMACFilterAttrTypes()),
			DestinationMACFilter: types.ObjectNull(aclMACFilterAttrTypes()),
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics with unknown values: %v", diags)
		}
	})
}

func TestFirewallPolicyResourceValidateConfig(t *testing.T) {
	t.Parallel()
	r := &firewallPolicyResource{}

	t.Run("accumulates base, protocol, and schedule errors with exact paths", func(t *testing.T) {
		t.Parallel()
		protocolObj := objectWith(t, firewallPolicyProtocolFilterAttrTypes(), map[string]attr.Value{
			"type":           types.StringValue("NAMED_PROTOCOL"),
			"named_protocol": types.StringValue("tcp"),
		})
		scheduleObj := objectWith(t, firewallPolicyScheduleAttrTypes(), map[string]attr.Value{
			"mode": types.StringValue("ONE_TIME_ONLY"),
		})
		diags := runValidateConfig(t, r, firewallPolicyModel{
			Enabled:               types.BoolValue(true),
			Name:                  types.StringValue("allow-web"),
			Action:                types.StringValue("ALLOW"),
			AllowReturnTraffic:    types.BoolNull(),
			SourceZoneID:          types.StringValue("zone-src"),
			SourceFilter:          types.ObjectNull(firewallPolicyEndpointFilterAttrTypes()),
			DestinationZoneID:     types.StringValue("zone-dst"),
			DestinationFilter:     types.ObjectNull(firewallPolicyEndpointFilterAttrTypes()),
			IPVersion:             types.StringValue("IPV4"),
			ProtocolFilter:        protocolObj,
			ConnectionStateFilter: types.SetNull(types.StringType),
			Schedule:              scheduleObj,
		})
		if diags.ErrorsCount() < 3 {
			t.Fatalf("expected at least 3 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags,
			path.Root("allow_return_traffic"),
			path.Root("protocol_filter").AtName("named_protocol"),
			path.Root("schedule").AtName("date"),
			path.Root("schedule").AtName("start_time"),
		)
	})

	t.Run("skips unknown values safely", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, r, firewallPolicyModel{
			Enabled:               types.BoolValue(true),
			Name:                  types.StringValue("dynamic-policy"),
			Action:                types.StringUnknown(),
			AllowReturnTraffic:    types.BoolUnknown(),
			SourceZoneID:          types.StringUnknown(),
			SourceFilter:          types.ObjectUnknown(firewallPolicyEndpointFilterAttrTypes()),
			DestinationZoneID:     types.StringUnknown(),
			DestinationFilter:     types.ObjectUnknown(firewallPolicyEndpointFilterAttrTypes()),
			IPVersion:             types.StringUnknown(),
			ProtocolFilter:        types.ObjectUnknown(firewallPolicyProtocolFilterAttrTypes()),
			ConnectionStateFilter: types.SetUnknown(types.StringType),
			Schedule:              types.ObjectUnknown(firewallPolicyScheduleAttrTypes()),
		})
		if diags.HasError() {
			t.Fatalf("unexpected diagnostics with unknown values: %v", diags)
		}
	})
}

func TestWifiBroadcastResourceValidateConfigMultiErrorAndWarnings(t *testing.T) {
	t.Parallel()
	r := &wifiBroadcastResource{}

	security := objectWith(t, wifiSecurityConfigurationAttrTypes(), map[string]attr.Value{
		"type":     types.StringValue("OPEN"),
		"pmf_mode": types.StringValue("OPTIONAL"),
	})
	network := objectWith(t, wifiNetworkAttrTypes(), map[string]attr.Value{
		"type":       types.StringValue("NATIVE"),
		"network_id": types.StringValue("00000000-0000-0000-0000-000000000201"),
	})
	deviceFilter := objectWith(t, wifiBroadcastingDeviceFilterAttrTypes(), map[string]attr.Value{
		"type":           types.StringValue("DEVICE_TAGS"),
		"device_tag_ids": types.SetValueMust(types.StringType, []attr.Value{}),
	})
	model := wifiStandardPlan(network, security)
	model.BroadcastingDeviceFilter = deviceFilter
	model.DNSAssistanceConfiguration = types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes())

	diags := runValidateConfig(t, r, model)
	if diags.ErrorsCount() < 2 {
		t.Fatalf("expected at least 2 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
	}
	assertDiagPaths(t, diags,
		path.Root("network").AtName("network_id"),
		path.Root("broadcasting_device_filter").AtName("device_tag_ids"),
	)
	if diags.WarningsCount() != 1 {
		t.Fatalf("expected 1 deprecation warning alongside errors, got %d: %v", diags.WarningsCount(), diags)
	}
	if !strings.Contains(diags.Warnings()[0].Detail(), "pmf_mode") {
		t.Fatalf("unexpected warning detail: %q", diags.Warnings()[0].Detail())
	}
}

func TestWifiBroadcastResourceRegressions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := &wifiBroadcastResource{}

	t.Run("broadcasting_device_filter allows DEVICES", func(t *testing.T) {
		t.Parallel()
		var resp validator.StringResponse
		wifiDeviceFilterType.ValidateString(ctx, validator.StringRequest{
			Path:        path.Root("broadcasting_device_filter").AtName("type"),
			ConfigValue: types.StringValue("DEVICES"),
		}, &resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("wifiDeviceFilterType rejected DEVICES: %v", resp.Diagnostics)
		}

		model := wifiStandardPlan(wifiNativeNetwork(t), wifiSecurityWithField(t, "", nil))
		model.BroadcastingDeviceFilter = objectWith(t, wifiBroadcastingDeviceFilterAttrTypes(), map[string]attr.Value{
			"type": types.StringValue("DEVICES"),
		})
		model.DNSAssistanceConfiguration = types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes())
		if diags := runValidateConfig(t, r, model); diags.HasError() {
			t.Fatalf("unexpected diagnostics for DEVICES device filter: %v", diags)
		}
	})

	t.Run("pmf_mode allows empty string and rejects invalid values once", func(t *testing.T) {
		t.Parallel()
		model := wifiStandardPlan(wifiNativeNetwork(t), wifiSecurityWithField(t, "pmf_mode", types.StringValue("")))
		model.BroadcastingDeviceFilter = types.ObjectNull(wifiBroadcastingDeviceFilterAttrTypes())
		model.DNSAssistanceConfiguration = types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes())
		if diags := runValidateConfig(t, r, model); diags.HasError() {
			t.Fatalf("unexpected diagnostics for empty pmf_mode: %v", diags)
		}

		invalidModel := wifiStandardPlan(wifiNativeNetwork(t), wifiSecurityWithField(t, "pmf_mode", types.StringValue("BOGUS")))
		invalidModel.BroadcastingDeviceFilter = types.ObjectNull(wifiBroadcastingDeviceFilterAttrTypes())
		invalidModel.DNSAssistanceConfiguration = types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes())
		diags := runValidateConfig(t, r, invalidModel)
		if diags.ErrorsCount() != 1 {
			t.Fatalf("expected 1 error for invalid pmf_mode, got %d: %v", diags.ErrorsCount(), diags)
		}
		assertDiagPaths(t, diags, path.Root("security_configuration").AtName("pmf_mode"))
	})
}

func TestInvalidEnumNotDuplicatedByValidateConfig(t *testing.T) {
	t.Parallel()

	t.Run("firewall_policy invalid action and ip_version", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, &firewallPolicyResource{}, firewallPolicyModel{
			Enabled:               types.BoolValue(true),
			Name:                  types.StringValue("bad-enum"),
			Action:                types.StringValue("BOGUS"),
			SourceZoneID:          types.StringValue("zone-src"),
			SourceFilter:          types.ObjectNull(firewallPolicyEndpointFilterAttrTypes()),
			DestinationZoneID:     types.StringValue("zone-dst"),
			DestinationFilter:     types.ObjectNull(firewallPolicyEndpointFilterAttrTypes()),
			IPVersion:             types.StringValue("BOGUS"),
			ProtocolFilter:        types.ObjectNull(firewallPolicyProtocolFilterAttrTypes()),
			ConnectionStateFilter: types.SetNull(types.StringType),
			IPsecFilter:           types.StringValue("BOGUS"),
			Schedule:              types.ObjectNull(firewallPolicyScheduleAttrTypes()),
		})
		if diags.HasError() {
			t.Fatalf("ValidateConfig duplicated schema validator errors: %v", diags)
		}
	})

	t.Run("network invalid management", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, &networkResource{}, networkResourceModel{
			Management:        types.StringValue("BOGUS"),
			Name:              types.StringValue("bad-mgmt"),
			Enabled:           types.BoolValue(true),
			VLANID:            types.Int64Value(10),
			DHCPGuarding:      types.ObjectNull(networkDHCPGuardingAttrTypes()),
			IPv4Configuration: types.ObjectNull(networkIPv4ConfigurationAttrTypes()),
		})
		if diags.HasError() {
			t.Fatalf("ValidateConfig duplicated schema validator errors: %v", diags)
		}
	})

	t.Run("acl_rule invalid action and type", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, &aclRuleResource{}, aclRuleResourceModel{
			Type:                 types.StringValue("BOGUS"),
			Enabled:              types.BoolValue(true),
			Name:                 types.StringValue("bad-acl"),
			Action:               types.StringValue("BOGUS"),
			EnforcingDeviceIDs:   types.SetNull(types.StringType),
			ProtocolFilter:       types.SetNull(types.StringType),
			SourceIPFilter:       types.ObjectNull(aclIPFilterAttrTypes()),
			DestinationIPFilter:  types.ObjectNull(aclIPFilterAttrTypes()),
			SourceMACFilter:      types.ObjectNull(aclMACFilterAttrTypes()),
			DestinationMACFilter: types.ObjectNull(aclMACFilterAttrTypes()),
		})
		if diags.HasError() {
			t.Fatalf("ValidateConfig duplicated schema validator errors: %v", diags)
		}
	})

	t.Run("dns_policy invalid type", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, &dnsPolicyResource{}, dnsPolicyResourceModel{
			Type:    types.StringValue("BOGUS"),
			Enabled: types.BoolValue(true),
			Domain:  types.StringValue("app.example"),
		})
		if diags.HasError() {
			t.Fatalf("ValidateConfig duplicated schema validator errors: %v", diags)
		}
	})

	t.Run("traffic_matching_list invalid type", func(t *testing.T) {
		t.Parallel()
		diags := runValidateConfig(t, &trafficMatchingListResource{}, trafficMatchingListResourceModel{
			Type:          types.StringValue("BOGUS"),
			Name:          types.StringValue("bad-list"),
			Ports:         types.SetNull(types.StringType),
			IPv4Addresses: types.SetNull(types.StringType),
			IPv6Addresses: types.SetNull(types.StringType),
		})
		if diags.HasError() {
			t.Fatalf("ValidateConfig duplicated schema validator errors: %v", diags)
		}
	})

	t.Run("wifi_broadcast invalid enums", func(t *testing.T) {
		t.Parallel()
		network := objectWith(t, wifiNetworkAttrTypes(), map[string]attr.Value{"type": types.StringValue("BOGUS")})
		model := wifiStandardPlan(network, wifiSecurityWithField(t, "type", types.StringValue("BOGUS")))
		model.BroadcastingDeviceFilter = types.ObjectNull(wifiBroadcastingDeviceFilterAttrTypes())
		model.DNSAssistanceConfiguration = types.ObjectNull(wifiDNSAssistanceConfigurationAttrTypes())
		if diags := runValidateConfig(t, &wifiBroadcastResource{}, model); diags.HasError() {
			t.Fatalf("ValidateConfig duplicated schema validator errors: %v", diags)
		}
	})
}

func TestWANSLAResourceValidateConfigDecomposed(t *testing.T) {
	t.Parallel()
	r := &wanSLAResource{}

	monitor := objectWith(t, wanSLAMonitorAttrTypes, map[string]attr.Value{
		"type":              types.StringValue("DNS"),
		"target":            types.StringValue("1.1.1.1"),
		"interval":          types.Int64Value(10),
		"time_period":       types.Int64Value(5),
		"loss_threshold":    types.Int64Value(0),
		"latency_threshold": types.Int64Value(0),
		"jitter_threshold":  types.Int64Value(0),
		"threshold_policy":  types.StringValue("ANY"),
	})
	diags := runValidateConfig(t, r, wanSLAModel{
		Name:              types.StringValue("sla-1"),
		MonitorHealthType: types.StringValue("ANY"),
		Monitors:          types.ListValueMust(types.ObjectType{AttrTypes: wanSLAMonitorAttrTypes}, []attr.Value{monitor}),
	})
	if diags.ErrorsCount() < 3 {
		t.Fatalf("expected at least 3 accumulated errors, got %d: %v", diags.ErrorsCount(), diags)
	}
	assertDiagPaths(t, diags,
		path.Root("monitors").AtListIndex(0).AtName("time_period"),
		path.Root("monitors").AtListIndex(0).AtName("latency_threshold"),
		path.Root("monitors").AtListIndex(0).AtName("jitter_threshold"),
		path.Root("monitors").AtListIndex(0).AtName("domain"),
	)
}

func TestSharedFormatValidators(t *testing.T) {
	t.Parallel()

	t.Run("ipv4AddressValidator strict", func(t *testing.T) {
		t.Parallel()
		runStringValidator(t, ipv4AddressValidator{},
			[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue("192.0.2.10"), types.StringValue("10.0.0.1")},
			[]types.String{types.StringValue(""), types.StringValue("2001:db8::1"), types.StringValue("192.0.2.0/24"), types.StringValue("not-an-ip")},
		)
	})

	t.Run("ipv4AddressValidator allowEmpty", func(t *testing.T) {
		t.Parallel()
		runStringValidator(t, ipv4AddressValidator{allowEmpty: true},
			[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue(""), types.StringValue("192.0.2.10")},
			[]types.String{types.StringValue("2001:db8::1"), types.StringValue("192.0.2.0/24"), types.StringValue("not-an-ip")},
		)
	})

	t.Run("ipv6AddressValidator", func(t *testing.T) {
		t.Parallel()
		runStringValidator(t, ipv6AddressValidator{},
			[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue("2001:db8::1"), types.StringValue("::1")},
			[]types.String{types.StringValue(""), types.StringValue("192.0.2.1"), types.StringValue("::ffff:192.0.2.1"), types.StringValue("2001:db8::/64"), types.StringValue("not-an-ip")},
		)
		runStringValidator(t, ipv6AddressValidator{allowEmpty: true},
			[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue(""), types.StringValue("2001:db8::1")},
			[]types.String{types.StringValue("192.0.2.1"), types.StringValue("::ffff:192.0.2.1"), types.StringValue("not-an-ip")},
		)
	})

	t.Run("ipAddressValidator", func(t *testing.T) {
		t.Parallel()
		runStringValidator(t, ipAddressValidator{},
			[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue("192.0.2.1"), types.StringValue("2001:db8::1")},
			[]types.String{types.StringValue(""), types.StringValue("::ffff:192.0.2.1"), types.StringValue("192.0.2.0/24"), types.StringValue("example.internal")},
		)
		runStringValidator(t, ipAddressValidator{allowEmpty: true},
			[]types.String{types.StringNull(), types.StringUnknown(), types.StringValue(""), types.StringValue("192.0.2.1"), types.StringValue("2001:db8::1")},
			[]types.String{types.StringValue("::ffff:192.0.2.1"), types.StringValue("example.internal")},
		)
	})

	t.Run("caseInsensitiveMACValidator", func(t *testing.T) {
		t.Parallel()
		runStringValidator(t, caseInsensitiveMACValidator{},
			[]types.String{
				types.StringNull(),
				types.StringUnknown(),
				types.StringValue("0c:ea:14:00:00:01"),
				types.StringValue("0C:EA:14:00:00:01"),
				types.StringValue("0c:EA:14:aB:00:01"),
			},
			[]types.String{
				types.StringValue(""),
				types.StringValue("0c-ea-14-00-00-01"),
				types.StringValue("0cea14000001"),
				types.StringValue("0c:ea:14:00:00:zz"),
				types.StringValue("not-a-mac"),
			},
		)
	})
}

func runDataSourceConfigValidators(t *testing.T, ds datasource.DataSourceWithConfigValidators, values map[string]tftypes.Value) diag.Diagnostics {
	t.Helper()
	ctx := context.Background()

	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("Schema() diagnostics = %v", schemaResp.Diagnostics)
	}

	objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("expected tftypes.Object schema type")
	}
	attrs := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, attrType := range objType.AttributeTypes {
		if val, exists := values[name]; exists {
			attrs[name] = val
		} else {
			attrs[name] = tftypes.NewValue(attrType, nil)
		}
	}

	cfg := tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(objType, attrs),
	}

	var allDiags diag.Diagnostics
	for _, v := range ds.ConfigValidators(ctx) {
		var resp datasource.ValidateConfigResponse
		v.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: cfg}, &resp)
		allDiags.Append(resp.Diagnostics...)
	}
	return allDiags
}

func sampleSelectorValue(attrType tftypes.Type) tftypes.Value {
	if attrType.Is(tftypes.Number) {
		return tftypes.NewValue(tftypes.Number, 42)
	}
	return tftypes.NewValue(tftypes.String, "sample-selector")
}

// dataSourceSelectorAttributes classifies every data source registered in
// unifiProvider.DataSources by its mutually exclusive lookup selector attributes.
// A nil slice marks data sources that use a single Required lookup key (such as
// unifi_lag) or plural list data sources with optional client-side filters.
// Every data source must be listed here so future additions cannot silently omit
// plan-time selector validation.
var dataSourceSelectorAttributes = map[string][]string{
	"unifi_site":                     {"id", "name", "internal_reference"},
	"unifi_port_forward":             {"id", "name"},
	"unifi_device":                   {"id", "name", "mac_address"},
	"unifi_network":                  {"id", "name"},
	"unifi_wifi_broadcast":           {"id", "name"},
	"unifi_firewall_zone":            {"id", "name"},
	"unifi_firewall_policy":          {"id", "name"},
	"unifi_traffic_matching_list":    {"id", "name"},
	"unifi_dns_policy":               {"id", "domain"},
	"unifi_acl_rule":                 {"id", "name"},
	"unifi_vpn_server":               {"id", "name"},
	"unifi_site_to_site_vpn_tunnel":  {"id", "name"},
	"unifi_dpi_application":          {"id", "name"},
	"unifi_dpi_application_category": {"id", "name"},
	"unifi_country":                  {"code", "name"},
	"unifi_radius_profile":           {"id", "name"},
	"unifi_device_tag":               {"id", "name"},
	"unifi_wan":                      {"id", "name"},
	"unifi_switch_stack":             {"id", "name"},
	"unifi_mc_lag_domain":            {"id", "name"},
	"unifi_lag":                      nil,
	// Plural data sources use optional client-side filters rather than mutually exclusive selectors.
	"unifi_sites":                      nil,
	"unifi_devices":                    nil,
	"unifi_networks":                   nil,
	"unifi_wifi_broadcasts":            nil,
	"unifi_firewall_zones":             nil,
	"unifi_firewall_policies":          nil,
	"unifi_traffic_matching_lists":     nil,
	"unifi_dns_policies":               nil,
	"unifi_acl_rules":                  nil,
	"unifi_dhcp_reservations":          nil,
	"unifi_port_forwards":              nil,
	"unifi_wan_slas":                   nil,
	"unifi_radius_profiles":            nil,
	"unifi_device_tags":                nil,
	"unifi_vpn_servers":                nil,
	"unifi_site_to_site_vpn_tunnels":   nil,
	"unifi_dpi_applications":           nil,
	"unifi_dpi_application_categories": nil,
	"unifi_countries":                  nil,
	"unifi_wans":                       nil,
	"unifi_switch_stacks":              nil,
	"unifi_mc_lag_domains":             nil,
	"unifi_lags":                       nil,
}

type coreResourceValidationExpectation struct {
	requiresValidateConfig bool
	validatedAttrPaths     [][]string
}

var coreResourceValidationExpectations = map[string]coreResourceValidationExpectation{
	"unifi_dhcp_reservation": {
		requiresValidateConfig: false,
		validatedAttrPaths:     [][]string{{"site_id"}, {"mac_address"}, {"fixed_ip"}},
	},
	"unifi_network": {
		requiresValidateConfig: true,
		validatedAttrPaths: [][]string{
			{"site_id"},
			{"management"},
			{"name"},
			{"vlan_id"},
			{"ipv4_configuration", "host_ip_address"},
			{"ipv4_configuration", "prefix_length"},
			{"ipv4_configuration", "dhcp_configuration", "mode"},
			{"ipv4_configuration", "dhcp_configuration", "start_ip_address"},
			{"ipv4_configuration", "dhcp_configuration", "end_ip_address"},
			{"ipv4_configuration", "dhcp_configuration", "gateway_ip_address_override"},
		},
	},
	"unifi_dns_policy": {
		requiresValidateConfig: true,
		validatedAttrPaths: [][]string{
			{"site_id"},
			{"type"},
			{"domain"},
			{"ipv4_address"},
			{"ipv6_address"},
			{"ip_address"},
		},
	},
	"unifi_traffic_matching_list": {
		requiresValidateConfig: true,
		validatedAttrPaths:     [][]string{{"site_id"}, {"type"}, {"name"}},
	},
	"unifi_acl_rule": {
		requiresValidateConfig: true,
		validatedAttrPaths: [][]string{
			{"site_id"},
			{"type"},
			{"name"},
			{"action"},
			{"protocol_filter"},
			{"source_ip_filter", "type"},
			{"destination_ip_filter", "type"},
			{"source_mac_filter", "type"},
			{"destination_mac_filter", "type"},
		},
	},
	"unifi_firewall_policy": {
		requiresValidateConfig: true,
		validatedAttrPaths: [][]string{
			{"site_id"},
			{"name"},
			{"action"},
			{"ip_version"},
			{"ipsec_filter"},
			{"connection_state_filter"},
			{"protocol_filter", "type"},
			{"protocol_filter", "protocol_number"},
			{"schedule", "mode"},
			{"source_filter", "type"},
			{"destination_filter", "type"},
			{"source_filter", "port_filter", "type"},
			{"destination_filter", "port_filter", "type"},
		},
	},
}

func checkDataSourceValidationContract(ctx context.Context, typeName string, ds datasource.DataSource, selectorMap map[string][]string) error {
	selectors, ok := selectorMap[typeName]
	if !ok {
		return fmt.Errorf("%s is registered in unifiProvider.DataSources but is not classified in dataSourceSelectorAttributes", typeName)
	}
	if len(selectors) == 0 {
		return nil
	}

	withValidators, ok := ds.(datasource.DataSourceWithConfigValidators)
	if !ok {
		return fmt.Errorf("%s does not implement datasource.DataSourceWithConfigValidators", typeName)
	}
	validators := withValidators.ConfigValidators(ctx)
	if len(validators) == 0 {
		return fmt.Errorf("%s ConfigValidators() returned no validators", typeName)
	}

	var schemaResp datasource.SchemaResponse
	ds.Schema(ctx, datasource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		return fmt.Errorf("%s Schema() returned errors: %v", typeName, schemaResp.Diagnostics)
	}
	objType, ok := schemaResp.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		return fmt.Errorf("%s schema terraform type is not tftypes.Object", typeName)
	}

	eval := func(overrides map[string]tftypes.Value) diag.Diagnostics {
		attrs := make(map[string]tftypes.Value, len(objType.AttributeTypes))
		for name, attrType := range objType.AttributeTypes {
			if val, exists := overrides[name]; exists {
				attrs[name] = val
			} else {
				attrs[name] = tftypes.NewValue(attrType, nil)
			}
		}
		cfg := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(objType, attrs)}
		var diags diag.Diagnostics
		for _, v := range validators {
			var resp datasource.ValidateConfigResponse
			v.ValidateDataSource(ctx, datasource.ValidateConfigRequest{Config: cfg}, &resp)
			diags.Append(resp.Diagnostics...)
		}
		return diags
	}

	// 1. Missing all selectors must fail.
	if diags := eval(nil); !diags.HasError() {
		return fmt.Errorf("%s accepted configuration with no selectors set", typeName)
	}

	// 2. Setting each selector individually must pass.
	for _, sel := range selectors {
		attrType, exists := objType.AttributeTypes[sel]
		if !exists {
			return fmt.Errorf("%s declared selector %q does not exist in schema", typeName, sel)
		}
		if diags := eval(map[string]tftypes.Value{sel: sampleSelectorValue(attrType)}); diags.HasError() {
			return fmt.Errorf("%s rejected valid single selector %q: %v", typeName, sel, diags)
		}
	}

	// 3. Setting two selectors simultaneously must fail.
	if len(selectors) >= 2 {
		s0, s1 := selectors[0], selectors[1]
		if diags := eval(map[string]tftypes.Value{
			s0: sampleSelectorValue(objType.AttributeTypes[s0]),
			s1: sampleSelectorValue(objType.AttributeTypes[s1]),
		}); !diags.HasError() {
			return fmt.Errorf("%s accepted conflicting selectors %q and %q", typeName, s0, s1)
		}
	}

	// 4. Unknown selector values (e.g. dynamic references or conditional expressions) must pass.
	unknownOverrides := make(map[string]tftypes.Value, len(selectors))
	for _, sel := range selectors {
		unknownOverrides[sel] = tftypes.NewValue(objType.AttributeTypes[sel], tftypes.UnknownValue)
	}
	if diags := eval(unknownOverrides); diags.HasError() {
		return fmt.Errorf("%s rejected unknown selector values: %v", typeName, diags)
	}

	return nil
}

func resourceSchemaAttributeHasValidators(attrs map[string]rschema.Attribute, attrPath []string) (bool, error) {
	current := attrs
	for i, segment := range attrPath {
		attr, exists := current[segment]
		if !exists {
			return false, fmt.Errorf("attribute %q not found", strings.Join(attrPath[:i+1], "."))
		}
		if i < len(attrPath)-1 {
			nested, ok := attr.(rschema.SingleNestedAttribute)
			if !ok {
				return false, fmt.Errorf("attribute %q is not a SingleNestedAttribute", strings.Join(attrPath[:i+1], "."))
			}
			current = nested.Attributes
			continue
		}
		switch typed := attr.(type) {
		case rschema.StringAttribute:
			return len(typed.Validators) > 0, nil
		case rschema.Int64Attribute:
			return len(typed.Validators) > 0, nil
		case rschema.SetAttribute:
			return len(typed.Validators) > 0, nil
		default:
			return false, fmt.Errorf("unsupported attribute type %T at %q", attr, strings.Join(attrPath, "."))
		}
	}
	return false, fmt.Errorf("empty attribute path")
}

func checkCoreResourceValidationContract(ctx context.Context, typeName string, r resource.Resource, expectations map[string]coreResourceValidationExpectation) error {
	expected, ok := expectations[typeName]
	if !ok {
		return nil
	}
	if expected.requiresValidateConfig {
		if _, ok := r.(resource.ResourceWithValidateConfig); !ok {
			return fmt.Errorf("%s does not implement resource.ResourceWithValidateConfig", typeName)
		}
	}

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		return fmt.Errorf("%s Schema() returned errors: %v", typeName, schemaResp.Diagnostics)
	}

	for _, attrPath := range expected.validatedAttrPaths {
		hasValidators, err := resourceSchemaAttributeHasValidators(schemaResp.Schema.Attributes, attrPath)
		if err != nil {
			return fmt.Errorf("%s: %w", typeName, err)
		}
		if !hasValidators {
			return fmt.Errorf("%s: attribute %q has no schema validators", typeName, strings.Join(attrPath, "."))
		}
	}
	return nil
}

func TestDataSourceConfigValidators(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := &unifiProvider{}
	seen := make(map[string]bool, len(dataSourceSelectorAttributes))

	for _, newDS := range p.DataSources(ctx) {
		ds := newDS()
		var metadata datasource.MetadataResponse
		ds.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "unifi"}, &metadata)
		seen[metadata.TypeName] = true

		t.Run(metadata.TypeName, func(t *testing.T) {
			t.Parallel()
			if err := checkDataSourceValidationContract(ctx, metadata.TypeName, ds, dataSourceSelectorAttributes); err != nil {
				t.Fatal(err)
			}
		})
	}

	for typeName := range dataSourceSelectorAttributes {
		if !seen[typeName] {
			t.Errorf("%s is listed in dataSourceSelectorAttributes but is not registered in unifiProvider.DataSources", typeName)
		}
	}

	t.Run("empty string selector treated as unset", func(t *testing.T) {
		t.Parallel()
		diags := runDataSourceConfigValidators(t, &siteDataSource{}, map[string]tftypes.Value{
			"id":   tftypes.NewValue(tftypes.String, ""),
			"name": tftypes.NewValue(tftypes.String, ""),
		})
		if !diags.HasError() {
			t.Fatal("expected error when all string selectors are empty strings")
		}
	})

	t.Run("conflicting known selectors still fail when third selector is unknown", func(t *testing.T) {
		t.Parallel()
		diags := runDataSourceConfigValidators(t, &deviceDataSource{}, map[string]tftypes.Value{
			"site_id":     tftypes.NewValue(tftypes.String, "site-1"),
			"id":          tftypes.NewValue(tftypes.String, "dev-1"),
			"name":        tftypes.NewValue(tftypes.String, "core-sw"),
			"mac_address": tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		})
		if !diags.HasError() {
			t.Fatal("expected error when two selectors are known even if third is unknown")
		}
	})
}

func TestCoreResourceValidationContracts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p := &unifiProvider{}
	seen := make(map[string]bool, len(coreResourceValidationExpectations))

	for _, newRes := range p.Resources(ctx) {
		r := newRes()
		var metadata resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "unifi"}, &metadata)
		if _, tracked := coreResourceValidationExpectations[metadata.TypeName]; !tracked {
			continue
		}
		seen[metadata.TypeName] = true

		t.Run(metadata.TypeName, func(t *testing.T) {
			t.Parallel()
			if err := checkCoreResourceValidationContract(ctx, metadata.TypeName, r, coreResourceValidationExpectations); err != nil {
				t.Fatal(err)
			}
		})
	}

	for typeName := range coreResourceValidationExpectations {
		if !seen[typeName] {
			t.Errorf("%s is listed in coreResourceValidationExpectations but is not registered in unifiProvider.Resources", typeName)
		}
	}
}

type stubUnvalidatedDataSource struct{}

func (stubUnvalidatedDataSource) Metadata(_ context.Context, _ datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = "unifi_stub"
}
func (stubUnvalidatedDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = dsschema.Schema{
		Attributes: map[string]dsschema.Attribute{
			"id":   dsschema.StringAttribute{Optional: true, Computed: true},
			"name": dsschema.StringAttribute{Optional: true, Computed: true},
		},
	}
}
func (stubUnvalidatedDataSource) Read(context.Context, datasource.ReadRequest, *datasource.ReadResponse) {
}

type stubUnvalidatedResource struct{}

func (stubUnvalidatedResource) Metadata(_ context.Context, _ resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = "unifi_stub_resource"
}
func (stubUnvalidatedResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = rschema.Schema{
		Attributes: map[string]rschema.Attribute{
			"id":      rschema.StringAttribute{Computed: true},
			"site_id": rschema.StringAttribute{Required: true},
		},
	}
}
func (stubUnvalidatedResource) Create(context.Context, resource.CreateRequest, *resource.CreateResponse) {
}
func (stubUnvalidatedResource) Read(context.Context, resource.ReadRequest, *resource.ReadResponse) {}
func (stubUnvalidatedResource) Update(context.Context, resource.UpdateRequest, *resource.UpdateResponse) {
}
func (stubUnvalidatedResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
}

func TestProviderValidationContractChecksRejectViolations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("unclassified data source fails", func(t *testing.T) {
		t.Parallel()
		err := checkDataSourceValidationContract(ctx, "unifi_unclassified", stubUnvalidatedDataSource{}, map[string][]string{})
		if err == nil {
			t.Fatal("expected error for unclassified data source, got nil")
		}
	})

	t.Run("selector data source omitting ConfigValidators fails", func(t *testing.T) {
		t.Parallel()
		err := checkDataSourceValidationContract(ctx, "unifi_stub", stubUnvalidatedDataSource{}, map[string][]string{"unifi_stub": {"id", "name"}})
		if err == nil {
			t.Fatal("expected error when selector data source omits ConfigValidators, got nil")
		}
	})

	t.Run("core resource omitting ValidateConfig fails", func(t *testing.T) {
		t.Parallel()
		err := checkCoreResourceValidationContract(ctx, "unifi_stub_resource", stubUnvalidatedResource{}, map[string]coreResourceValidationExpectation{
			"unifi_stub_resource": {requiresValidateConfig: true},
		})
		if err == nil {
			t.Fatal("expected error when core resource omits ValidateConfig, got nil")
		}
	})

	t.Run("core resource omitting schema validator fails", func(t *testing.T) {
		t.Parallel()
		err := checkCoreResourceValidationContract(ctx, "unifi_stub_resource", stubUnvalidatedResource{}, map[string]coreResourceValidationExpectation{
			"unifi_stub_resource": {requiresValidateConfig: false, validatedAttrPaths: [][]string{{"site_id"}}},
		})
		if err == nil {
			t.Fatal("expected error when core resource omits schema validator, got nil")
		}
	})
}
