package provider

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestFlattenNetworkDHCPGuarding(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		want   []string
		absent bool
	}{
		{"gateway with blank slots", `{"dhcpGuarding":{"trustedDhcpServerIpAddresses":["192.0.2.1","",""]}}`, []string{"192.0.2.1"}, false},
		{"multiple real servers and duplicate", `{"dhcpGuarding":{"trustedDhcpServerIpAddresses":["192.0.2.1","","192.0.2.2","192.0.2.1"]}}`, []string{"192.0.2.1", "192.0.2.2"}, false},
		{"empty slots", `{"dhcpGuarding":{"trustedDhcpServerIpAddresses":["",""]}}`, []string{}, false},
		{"empty set", `{"dhcpGuarding":{"trustedDhcpServerIpAddresses":[]}}`, []string{}, false},
		{"absent", `{}`, nil, true},
	}
	ctx := context.Background()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var network client.Network
			if err := json.Unmarshal([]byte(tc.body), &network); err != nil {
				t.Fatal(err)
			}
			object, diags := flattenNetworkDHCPGuarding(ctx, network.DHCPGuarding)
			if diags.HasError() {
				t.Fatalf("unexpected conversion diagnostics: %v", diags)
			}
			if object.IsNull() != tc.absent || object.IsUnknown() {
				t.Fatalf("unexpected object state: %v", object)
			}
			if tc.absent {
				return
			}
			var model networkDHCPGuardingModel
			if diags := object.As(ctx, &model, basetypes.ObjectAsOptions{}); diags.HasError() {
				t.Fatalf("unable to decode model: %v", diags)
			}
			set := model.TrustedDHCPServerIPAddresses
			if set.IsNull() || set.IsUnknown() {
				t.Fatalf("required child is not a known set: %v", set)
			}
			got := make([]string, 0)
			if diags := set.ElementsAs(ctx, &got, false); diags.HasError() {
				t.Fatalf("unable to decode set: %v", diags)
			}
			sort.Strings(got)
			if len(got) == 0 {
				got = []string{}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v; want %v", got, tc.want)
			}
		})
	}
}

// Exercise the resource state conversion with duplicate empty address slots.
func TestNetworkDHCPGuardingWriteState(t *testing.T) {
	ctx := context.Background()
	var network client.Network
	if err := json.Unmarshal([]byte(`{
		"id":"00000000-0000-4000-8000-000000000001",
		"name":"Synthetic network","management":"GATEWAY","enabled":true,"vlanId":200,
		"dhcpGuarding":{"trustedDhcpServerIpAddresses":["192.0.2.1","",""]},
		"ipv4Configuration":{"autoScaleEnabled":false,"hostIpAddress":"192.0.2.1","prefixLength":24},
		"isolationEnabled":false,"cellularBackupEnabled":true,
		"internetAccessEnabled":true,"mdnsForwardingEnabled":false
	}`), &network); err != nil {
		t.Fatal(err)
	}
	if network.DHCPGuarding == nil || !reflect.DeepEqual(network.DHCPGuarding.TrustedDHCPServerIPAddresses, []string{"192.0.2.1", "", ""}) {
		t.Fatal("fixture did not decode to the expected raw values")
	}
	r := &networkResource{}
	var schema resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schema)
	if schema.Diagnostics.HasError() {
		t.Fatalf("schema: %v", schema.Diagnostics)
	}
	state := tfsdk.State{Schema: schema.Schema}
	var diagnostics diag.Diagnostics
	r.writeState(ctx, &state, &diagnostics, types.StringValue("00000000-0000-4000-8000-000000000002"), &network)
	if diagnostics.HasError() {
		t.Fatalf("writeState: %v", diagnostics)
	}
	var model networkResourceModel
	if d := state.Get(ctx, &model); d.HasError() {
		t.Fatalf("read state: %v", d)
	}
	if model.DHCPGuarding.IsNull() || model.DHCPGuarding.IsUnknown() {
		t.Fatal("guarding object is not known")
	}
	var guarding networkDHCPGuardingModel
	if d := model.DHCPGuarding.As(ctx, &guarding, basetypes.ObjectAsOptions{}); d.HasError() {
		t.Fatalf("decode guarding: %v", d)
	}
	set := guarding.TrustedDHCPServerIPAddresses
	t.Logf("state trusted DHCP set: %s", set.String())
	if set.IsNull() || set.IsUnknown() {
		t.Fatal("required trusted DHCP set is null or unknown")
	}
	var got []string
	if d := set.ElementsAs(ctx, &got, false); d.HasError() {
		t.Fatalf("decode set: %v", d)
	}
	if !reflect.DeepEqual(got, []string{"192.0.2.1"}) {
		t.Fatalf("expected sole normalized gateway, got %q", got)
	}
}
