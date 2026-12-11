package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	helperresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestFirewallPolicyOrderingReadNotFoundRemovesState(t *testing.T) {
	ctx := context.Background()
	siteID := "11111111-1111-4111-8111-111111111111"
	sourceZoneID := "22222222-2222-4222-8222-222222222222"
	destZoneID := "33333333-3333-4333-8333-333333333333"

	t.Run("not found removes resource from state without error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"statusCode":404,"message":"not found"}`))
		}))
		defer server.Close()

		apiClient, err := client.New(client.Config{
			BaseURL: server.URL,
			APIKey:  "test-api-key",
		})
		if err != nil {
			t.Fatalf("client.New: %v", err)
		}

		r := &firewallPolicyOrderingResource{
			providerData: &providerData{client: apiClient},
		}

		var schemaResp resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

		state := tfsdk.State{Schema: schemaResp.Schema}
		beforeList, diags := types.ListValueFrom(ctx, types.StringType, []string{})
		if diags.HasError() {
			t.Fatalf("ListValueFrom: %v", diags)
		}
		diags = state.Set(ctx, &firewallPolicyOrderingResourceModel{
			ID:                           types.StringValue(firewallPolicyOrderingResourceID(siteID, sourceZoneID, destZoneID)),
			SiteID:                       types.StringValue(siteID),
			SourceZoneID:                 types.StringValue(sourceZoneID),
			DestinationZoneID:            types.StringValue(destZoneID),
			BeforeSystemDefinedPolicyIDs: beforeList,
			AfterSystemDefinedPolicyIDs:  beforeList,
		})
		if diags.HasError() {
			t.Fatalf("state.Set: %v", diags)
		}

		readResp := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &readResp)

		if readResp.Diagnostics.HasError() {
			t.Fatalf("unexpected diagnostics on 404 Read: %v", readResp.Diagnostics)
		}
		if !readResp.State.Raw.IsNull() {
			t.Fatalf("expected state to be removed (null) on 404 Read, got %v", readResp.State.Raw)
		}
	})

	t.Run("non-404 error returns diagnostic", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"statusCode":500,"message":"internal error"}`))
		}))
		defer server.Close()

		apiClient, err := client.New(client.Config{
			BaseURL: server.URL,
			APIKey:  "test-api-key",
		})
		if err != nil {
			t.Fatalf("client.New: %v", err)
		}

		r := &firewallPolicyOrderingResource{
			providerData: &providerData{client: apiClient},
		}

		var schemaResp resource.SchemaResponse
		r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

		state := tfsdk.State{Schema: schemaResp.Schema}
		beforeList, diags := types.ListValueFrom(ctx, types.StringType, []string{})
		if diags.HasError() {
			t.Fatalf("ListValueFrom: %v", diags)
		}
		diags = state.Set(ctx, &firewallPolicyOrderingResourceModel{
			ID:                           types.StringValue(firewallPolicyOrderingResourceID(siteID, sourceZoneID, destZoneID)),
			SiteID:                       types.StringValue(siteID),
			SourceZoneID:                 types.StringValue(sourceZoneID),
			DestinationZoneID:            types.StringValue(destZoneID),
			BeforeSystemDefinedPolicyIDs: beforeList,
			AfterSystemDefinedPolicyIDs:  beforeList,
		})
		if diags.HasError() {
			t.Fatalf("state.Set: %v", diags)
		}

		readResp := resource.ReadResponse{State: state}
		r.Read(ctx, resource.ReadRequest{State: state}, &readResp)

		if !readResp.Diagnostics.HasError() {
			t.Fatal("expected error diagnostic on 500 Read, got none")
		}
	})
}

func TestAccResourceFirewallPolicyOrderingReplaceAndKnownID(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_firewall_policy_ordering.test"
	baseConfig := siteLookupConfig(api.URL()) + `
resource "unifi_network" "trusted" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "trusted"
  enabled    = true
  vlan_id    = 70
}

resource "unifi_network" "iot" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "iot"
  enabled    = true
  vlan_id    = 71
}

resource "unifi_network" "guest" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "guest"
  enabled    = true
  vlan_id    = 72
}

resource "unifi_firewall_zone" "trusted" {
  site_id     = data.unifi_site.main.id
  name        = "trusted"
  network_ids = [unifi_network.trusted.id]
}

resource "unifi_firewall_zone" "iot" {
  site_id     = data.unifi_site.main.id
  name        = "iot"
  network_ids = [unifi_network.iot.id]
}

resource "unifi_firewall_zone" "guest" {
  site_id     = data.unifi_site.main.id
  name        = "guest"
  network_ids = [unifi_network.guest.id]
}

resource "unifi_firewall_policy" "allow_https" {
  site_id              = data.unifi_site.main.id
  enabled              = true
  name                 = "allow-https"
  action               = "ALLOW"
  allow_return_traffic = false
  source_zone_id       = unifi_firewall_zone.trusted.id
  destination_zone_id  = unifi_firewall_zone.iot.id
  ip_version           = "IPV4"
  logging_enabled      = false
}

resource "unifi_firewall_policy" "block_dns" {
  site_id             = data.unifi_site.main.id
  enabled             = true
  name                = "block-dns"
  action              = "BLOCK"
  source_zone_id      = unifi_firewall_zone.trusted.id
  destination_zone_id = unifi_firewall_zone.iot.id
  ip_version          = "IPV4"
  logging_enabled     = true
}
`

	helperresource.UnitTest(t, helperresource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []helperresource.TestStep{
			{
				Config: baseConfig + `
resource "unifi_firewall_policy_ordering" "test" {
  site_id                          = data.unifi_site.main.id
  source_zone_id                   = unifi_firewall_zone.trusted.id
  destination_zone_id              = unifi_firewall_zone.iot.id
  before_system_defined_policy_ids = [unifi_firewall_policy.block_dns.id, unifi_firewall_policy.allow_https.id]
  after_system_defined_policy_ids  = []
}
`,
			},
			{
				// In-place update keeps id known during plan (firewallPolicyOrderingIDFromScope).
				Config: baseConfig + `
resource "unifi_firewall_policy_ordering" "test" {
  site_id                          = data.unifi_site.main.id
  source_zone_id                   = unifi_firewall_zone.trusted.id
  destination_zone_id              = unifi_firewall_zone.iot.id
  before_system_defined_policy_ids = [unifi_firewall_policy.allow_https.id, unifi_firewall_policy.block_dns.id]
  after_system_defined_policy_ids  = []
}
`,
				ConfigPlanChecks: helperresource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(resourceName, tfjsonpath.New("id"), knownvalue.NotNull()),
					},
				},
			},
			{
				// Changing destination_zone_id plans a replacement.
				Config: baseConfig + `
resource "unifi_firewall_policy_ordering" "test" {
  site_id                          = data.unifi_site.main.id
  source_zone_id                   = unifi_firewall_zone.trusted.id
  destination_zone_id              = unifi_firewall_zone.guest.id
  before_system_defined_policy_ids = []
  after_system_defined_policy_ids  = []
}
`,
				ConfigPlanChecks: helperresource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionReplace),
					},
				},
			},
			{
				// Changing source_zone_id plans a replacement.
				Config: baseConfig + `
resource "unifi_firewall_policy_ordering" "test" {
  site_id                          = data.unifi_site.main.id
  source_zone_id                   = unifi_firewall_zone.iot.id
  destination_zone_id              = unifi_firewall_zone.guest.id
  before_system_defined_policy_ids = []
  after_system_defined_policy_ids  = []
}
`,
				ConfigPlanChecks: helperresource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(resourceName, plancheck.ResourceActionReplace),
					},
				},
			},
		},
	})
}
