package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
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
