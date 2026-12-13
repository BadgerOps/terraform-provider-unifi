package provider

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// resourceIdentityAttributes classifies every resource registered in
// unifiProvider.Resources by its immutable identity attributes (site_id plus
// any composite-key attributes). Every resource must be listed here so future
// additions cannot silently omit RequiresReplace on identity keys.
var resourceIdentityAttributes = map[string][]string{
	"unifi_network":                   {"site_id"},
	"unifi_wifi_broadcast":            {"site_id"},
	"unifi_firewall_zone":             {"site_id"},
	"unifi_firewall_policy":           {"site_id"},
	"unifi_firewall_policy_ordering":  {"site_id", "source_zone_id", "destination_zone_id"},
	"unifi_dhcp_reservation":          {"site_id", "mac_address"},
	"unifi_port_forward":              {"site_id"},
	"unifi_wireguard_server":          {"site_id"},
	"unifi_setting_ips_suppression":   {"site_id"},
	"unifi_setting_remote_syslog":     {"site_id"},
	"unifi_setting_ntp":               {"site_id"},
	"unifi_wan_sla":                   {"site_id"},
	"unifi_setting_snmp":              {"site_id"},
	"unifi_setting_device_management": {"site_id"},
	"unifi_device_port_override":      {"site_id", "device_mac", "port_idx"},
	"unifi_device_management_network": {"site_id", "device_mac"},
	"unifi_traffic_matching_list":     {"site_id"},
	"unifi_dns_policy":                {"site_id"},
	"unifi_acl_rule":                  {"site_id"},
	"unifi_acl_rule_ordering":         {"site_id"},
}

// Every resource must keep its id known across in-place updates
// (UseStateForUnknown or a scope-derived plan modifier) and require replacement
// whenever any identity attribute (site_id or composite key) changes.
func TestResourceSiteIDRequiresReplace(t *testing.T) {
	ctx := context.Background()
	p := &unifiProvider{}
	seen := make(map[string]bool, len(resourceIdentityAttributes))

	for _, newResource := range p.Resources(ctx) {
		r := newResource()

		var metadata resource.MetadataResponse
		r.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "unifi"}, &metadata)
		seen[metadata.TypeName] = true

		var response resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &response)
		if response.Diagnostics.HasError() {
			t.Fatalf("%s: schema: %v", metadata.TypeName, response.Diagnostics)
		}

		t.Run(metadata.TypeName, func(t *testing.T) {
			if err := checkResourceSchemaInvariants(ctx, metadata.TypeName, response.Schema, resourceIdentityAttributes); err != nil {
				t.Fatal(err)
			}
		})
	}

	for typeName := range resourceIdentityAttributes {
		if !seen[typeName] {
			t.Errorf("%s is listed in resourceIdentityAttributes but is not registered in unifiProvider.Resources", typeName)
		}
	}
}

func checkResourceSchemaInvariants(ctx context.Context, typeName string, resourceSchema schema.Schema, identityAttrs map[string][]string) error {
	keys, ok := identityAttrs[typeName]
	if !ok {
		return fmt.Errorf("%s is registered in unifiProvider.Resources but is not classified in resourceIdentityAttributes; add its identity attributes (site_id plus any composite keys) to site_id_requires_replace_test.go", typeName)
	}

	idAttr, ok := resourceSchema.Attributes["id"].(schema.StringAttribute)
	if !ok {
		return fmt.Errorf("%s: id is not a schema.StringAttribute", typeName)
	}
	if !hasKnownIDOnUpdate(ctx, resourceSchema, idAttr.PlanModifiers) {
		return fmt.Errorf("%s: id does not stay known on in-place updates (missing UseStateForUnknown or equivalent plan modifier)", typeName)
	}

	if !slices.Contains(keys, "site_id") {
		return fmt.Errorf("%s: resourceIdentityAttributes entry must include site_id", typeName)
	}

	for _, attrName := range keys {
		attr, exists := resourceSchema.Attributes[attrName]
		if !exists {
			return fmt.Errorf("%s: declared identity attribute %q does not exist in schema", typeName, attrName)
		}

		switch typed := attr.(type) {
		case schema.StringAttribute:
			if !hasStringRequiresReplace(ctx, typed.PlanModifiers) {
				return fmt.Errorf("%s: identity attribute %q has no RequiresReplace plan modifier", typeName, attrName)
			}
		case schema.Int64Attribute:
			if !hasInt64RequiresReplace(ctx, typed.PlanModifiers) {
				return fmt.Errorf("%s: identity attribute %q has no RequiresReplace plan modifier", typeName, attrName)
			}
		default:
			return fmt.Errorf("%s: identity attribute %q must be a schema.StringAttribute or schema.Int64Attribute", typeName, attrName)
		}
	}

	return nil
}

func hasKnownIDOnUpdate(ctx context.Context, resourceSchema schema.Schema, modifiers []planmodifier.String) bool {
	objType, ok := resourceSchema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		return false
	}

	stateAttrs := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	planAttrs := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for attrName, attrType := range objType.AttributeTypes {
		switch {
		case attrName == "id":
			stateAttrs[attrName] = tftypes.NewValue(tftypes.String, "existing-id")
			planAttrs[attrName] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
		case attrType.Is(tftypes.String):
			val := tftypes.NewValue(tftypes.String, "existing-"+attrName)
			stateAttrs[attrName] = val
			planAttrs[attrName] = val
		default:
			val := tftypes.NewValue(attrType, nil)
			stateAttrs[attrName] = val
			planAttrs[attrName] = val
		}
	}

	state := tfsdk.State{Schema: resourceSchema, Raw: tftypes.NewValue(objType, stateAttrs)}
	plan := tfsdk.Plan{Schema: resourceSchema, Raw: tftypes.NewValue(objType, planAttrs)}

	planValue := types.StringUnknown()
	for _, modifier := range modifiers {
		resp := &planmodifier.StringResponse{PlanValue: planValue}
		modifier.PlanModifyString(ctx, planmodifier.StringRequest{
			State:       state,
			Plan:        plan,
			StateValue:  types.StringValue("existing-id"),
			PlanValue:   planValue,
			ConfigValue: types.StringNull(),
		}, resp)
		if resp.Diagnostics.HasError() {
			return false
		}
		planValue = resp.PlanValue
	}
	return !planValue.IsUnknown() && !planValue.IsNull() && planValue.ValueString() != ""
}

func hasStringRequiresReplace(ctx context.Context, modifiers []planmodifier.String) bool {
	state := tfsdk.State{Raw: tftypes.NewValue(tftypes.String, "02:00:00:00:00:01")}
	plan := tfsdk.Plan{Raw: tftypes.NewValue(tftypes.String, "02:00:00:00:00:02")}
	for _, modifier := range modifiers {
		resp := &planmodifier.StringResponse{PlanValue: types.StringValue("02:00:00:00:00:02")}
		modifier.PlanModifyString(ctx, planmodifier.StringRequest{
			State:       state,
			Plan:        plan,
			StateValue:  types.StringValue("02:00:00:00:00:01"),
			PlanValue:   types.StringValue("02:00:00:00:00:02"),
			ConfigValue: types.StringValue("02:00:00:00:00:02"),
		}, resp)
		if resp.RequiresReplace {
			return true
		}
	}
	return false
}

func hasInt64RequiresReplace(ctx context.Context, modifiers []planmodifier.Int64) bool {
	state := tfsdk.State{Raw: tftypes.NewValue(tftypes.Number, 1)}
	plan := tfsdk.Plan{Raw: tftypes.NewValue(tftypes.Number, 2)}
	for _, modifier := range modifiers {
		resp := &planmodifier.Int64Response{PlanValue: types.Int64Value(2)}
		modifier.PlanModifyInt64(ctx, planmodifier.Int64Request{
			State:       state,
			Plan:        plan,
			StateValue:  types.Int64Value(1),
			PlanValue:   types.Int64Value(2),
			ConfigValue: types.Int64Value(2),
		}, resp)
		if resp.RequiresReplace {
			return true
		}
	}
	return false
}

func TestResourceSchemaInvariantChecksRejectViolations(t *testing.T) {
	ctx := context.Background()

	validSchema := schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"site_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"zone_id": schema.StringAttribute{
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"port_idx": schema.Int64Attribute{
				Required: true,
			},
		},
	}

	t.Run("unclassified resource fails", func(t *testing.T) {
		err := checkResourceSchemaInvariants(ctx, "unifi_unclassified", validSchema, map[string][]string{})
		if err == nil {
			t.Fatal("expected error for unclassified resource, got nil")
		}
	})

	t.Run("missing UseStateForUnknown on id fails", func(t *testing.T) {
		s := schema.Schema{
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{Computed: true},
				"site_id": schema.StringAttribute{
					Required:      true,
					PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				},
			},
		}
		err := checkResourceSchemaInvariants(ctx, "unifi_test", s, map[string][]string{"unifi_test": {"site_id"}})
		if err == nil {
			t.Fatal("expected error when id omits UseStateForUnknown, got nil")
		}
	})

	t.Run("missing RequiresReplace on string composite key fails", func(t *testing.T) {
		s := schema.Schema{
			Attributes: map[string]schema.Attribute{
				"id": schema.StringAttribute{
					Computed:      true,
					PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				},
				"site_id": schema.StringAttribute{
					Required:      true,
					PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				},
				"zone_id": schema.StringAttribute{Required: true},
			},
		}
		err := checkResourceSchemaInvariants(ctx, "unifi_test", s, map[string][]string{"unifi_test": {"site_id", "zone_id"}})
		if err == nil {
			t.Fatal("expected error when string composite key omits RequiresReplace, got nil")
		}
	})

	t.Run("missing RequiresReplace on int64 composite key fails", func(t *testing.T) {
		err := checkResourceSchemaInvariants(ctx, "unifi_test", validSchema, map[string][]string{"unifi_test": {"site_id", "port_idx"}})
		if err == nil {
			t.Fatal("expected error when int64 composite key omits RequiresReplace, got nil")
		}
	})
}
