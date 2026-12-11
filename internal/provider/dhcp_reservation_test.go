package provider

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestMACAddressChanged(t *testing.T) {
	cases := []struct {
		name        string
		state, plan types.String
		replace     bool
	}{
		{"another MAC", types.StringValue("02:00:00:00:00:01"), types.StringValue("02:00:00:00:ab:cd"), true},
		{"same MAC", types.StringValue("02:00:00:00:ab:cd"), types.StringValue("02:00:00:00:ab:cd"), false},
		{"letter case only", types.StringValue("02:00:00:00:ab:cd"), types.StringValue("02:00:00:00:AB:CD"), false},
		{"surrounding space only", types.StringValue("02:00:00:00:ab:cd"), types.StringValue(" 02:00:00:00:ab:cd "), false},
		{"no state yet (create)", types.StringNull(), types.StringValue("02:00:00:00:ab:cd"), false},
		{"plan unknown", types.StringValue("02:00:00:00:ab:cd"), types.StringUnknown(), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			request := planmodifier.StringRequest{StateValue: c.state, PlanValue: c.plan}
			response := &stringplanmodifier.RequiresReplaceIfFuncResponse{}
			macAddressChanged(context.Background(), request, response)
			if response.RequiresReplace != c.replace {
				t.Fatalf("RequiresReplace = %v, want %v", response.RequiresReplace, c.replace)
			}
		})
	}
}

func TestDHCPReservationSchemaReplacesOnMACAndSite(t *testing.T) {
	var response resource.SchemaResponse
	NewDHCPReservationResource().Schema(context.Background(), resource.SchemaRequest{}, &response)
	for _, name := range []string{"mac_address", "site_id"} {
		attribute, ok := response.Schema.Attributes[name].(schema.StringAttribute)
		if !ok {
			t.Fatalf("%s is not a string attribute", name)
		}
		if len(attribute.PlanModifiers) == 0 {
			t.Fatalf("%s has no plan modifier: changing it would be an in-place update", name)
		}
	}
}
