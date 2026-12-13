package provider

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck/queryfilter"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func TestListResourceRegistrationsAndIdentitySchemas(t *testing.T) {
	t.Parallel()

	p := New("test")()
	listProvider, ok := p.(provider.ProviderWithListResources)
	if !ok {
		t.Fatal("unifiProvider must implement provider.ProviderWithListResources")
	}

	expectedListTypes := map[string]string{
		"unifi_network":               "id",
		"unifi_wifi_broadcast":        "id",
		"unifi_firewall_zone":         "id",
		"unifi_firewall_policy":       "id",
		"unifi_traffic_matching_list": "id",
		"unifi_dns_policy":            "id",
		"unifi_acl_rule":              "id",
		"unifi_dhcp_reservation":      "mac_address",
		"unifi_port_forward":          "id",
		"unifi_wan_sla":               "id",
	}

	listFactories := listProvider.ListResources(context.Background())
	if len(listFactories) != len(expectedListTypes) {
		t.Fatalf("expected %d list resources, got %d", len(expectedListTypes), len(listFactories))
	}

	seenListTypes := make(map[string]bool, len(listFactories))
	for _, factory := range listFactories {
		lr := factory()
		var metaResp fwresource.MetadataResponse
		lr.Metadata(context.Background(), fwresource.MetadataRequest{ProviderTypeName: "unifi"}, &metaResp)
		if _, expected := expectedListTypes[metaResp.TypeName]; !expected {
			t.Errorf("unexpected list resource type %q", metaResp.TypeName)
		}
		if seenListTypes[metaResp.TypeName] {
			t.Errorf("duplicate list resource type %q", metaResp.TypeName)
		}
		seenListTypes[metaResp.TypeName] = true

		var schemaResp list.ListResourceSchemaResponse
		lr.ListResourceConfigSchema(context.Background(), list.ListResourceSchemaRequest{}, &schemaResp)
		if schemaResp.Diagnostics.HasError() {
			t.Errorf("list resource %q returned schema diagnostics: %v", metaResp.TypeName, schemaResp.Diagnostics)
		}
		if _, hasSiteID := schemaResp.Schema.Attributes["site_id"]; !hasSiteID {
			t.Errorf("list resource %q config schema must include site_id", metaResp.TypeName)
		}
	}

	// Verify all 10 managed resources implement ResourceWithIdentity with matching identity attributes.
	resourceFactories := p.Resources(context.Background())
	checkedIdentity := make(map[string]bool)
	for _, factory := range resourceFactories {
		res := factory()
		var metaResp fwresource.MetadataResponse
		res.Metadata(context.Background(), fwresource.MetadataRequest{ProviderTypeName: "unifi"}, &metaResp)

		keyAttr, needsIdentity := expectedListTypes[metaResp.TypeName]
		if !needsIdentity {
			continue
		}

		idRes, ok := res.(fwresource.ResourceWithIdentity)
		if !ok {
			t.Errorf("managed resource %q must implement resource.ResourceWithIdentity", metaResp.TypeName)
			continue
		}

		var idResp fwresource.IdentitySchemaResponse
		idRes.IdentitySchema(context.Background(), fwresource.IdentitySchemaRequest{}, &idResp)
		if idResp.Diagnostics.HasError() {
			t.Errorf("managed resource %q returned identity schema diagnostics: %v", metaResp.TypeName, idResp.Diagnostics)
			continue
		}
		if _, hasSiteID := idResp.IdentitySchema.Attributes["site_id"]; !hasSiteID {
			t.Errorf("managed resource %q identity schema missing site_id", metaResp.TypeName)
		}
		if _, hasKey := idResp.IdentitySchema.Attributes[keyAttr]; !hasKey {
			t.Errorf("managed resource %q identity schema missing %q", metaResp.TypeName, keyAttr)
		}
		checkedIdentity[metaResp.TypeName] = true
	}

	for typeName := range expectedListTypes {
		if !checkedIdentity[typeName] {
			t.Errorf("managed resource %q was not found in provider Resources()", typeName)
		}
	}
}

func TestAccListResources(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	seedExtraPluralFixtures(api)

	listQueryConfig := func(includeResource bool) string {
		includeLine := ""
		if includeResource {
			includeLine = "\n  include_resource = true"
		}
		return fmt.Sprintf(`%s
list "unifi_network" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_network" "limited" {
  provider = unifi
  limit    = 1%s
  config {
    site_id = %q
  }
}

list "unifi_wifi_broadcast" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_firewall_zone" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_firewall_policy" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_traffic_matching_list" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_dns_policy" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_acl_rule" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_dhcp_reservation" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_port_forward" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}

list "unifi_wan_sla" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}
`,
			providerConfig(api.URL()),
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
			includeLine, api.siteID,
		)
	}

	siteIDCheck := knownvalue.StringExact(api.siteID)

	runProviderUnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_14_0),
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Query:  true,
				Config: listQueryConfig(false),
				QueryResultChecks: []querycheck.QueryResultCheck{
					// unifi_network (2 total, limit=1 returns 1)
					querycheck.ExpectLength("unifi_network.all", 2),
					querycheck.ExpectLength("unifi_network.limited", 1),
					querycheck.ExpectIdentity("unifi_network.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingNetworkID),
					}),
					querycheck.ExpectResourceDisplayName("unifi_network.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingNetworkID),
					}), knownvalue.StringExact("existing-network")),

					// unifi_wifi_broadcast
					querycheck.ExpectLength("unifi_wifi_broadcast.all", 2),
					querycheck.ExpectIdentity("unifi_wifi_broadcast.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingWifiBroadcastID),
					}),
					querycheck.ExpectResourceDisplayName("unifi_wifi_broadcast.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingWifiBroadcastID),
					}), knownvalue.StringExact("existing-wifi")),

					// unifi_firewall_zone
					querycheck.ExpectLength("unifi_firewall_zone.all", 2),
					querycheck.ExpectIdentity("unifi_firewall_zone.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingZoneID),
					}),

					// unifi_firewall_policy
					querycheck.ExpectLength("unifi_firewall_policy.all", 2),
					querycheck.ExpectIdentity("unifi_firewall_policy.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingFirewallPolicyID),
					}),

					// unifi_traffic_matching_list
					querycheck.ExpectLength("unifi_traffic_matching_list.all", 2),
					querycheck.ExpectIdentity("unifi_traffic_matching_list.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingTrafficMatchingListID),
					}),

					// unifi_dns_policy
					querycheck.ExpectLength("unifi_dns_policy.all", 2),
					querycheck.ExpectIdentity("unifi_dns_policy.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingDNSPolicyID),
					}),
					querycheck.ExpectResourceDisplayName("unifi_dns_policy.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingDNSPolicyID),
					}), knownvalue.StringExact("existing.example.internal (TXT_RECORD)")),

					// unifi_acl_rule
					querycheck.ExpectLength("unifi_acl_rule.all", 2),
					querycheck.ExpectIdentity("unifi_acl_rule.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingACLRuleID),
					}),

					// unifi_dhcp_reservation
					querycheck.ExpectLength("unifi_dhcp_reservation.all", 2),
					querycheck.ExpectIdentity("unifi_dhcp_reservation.all", map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("11:22:33:44:55:66"),
					}),
					querycheck.ExpectResourceDisplayName("unifi_dhcp_reservation.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("11:22:33:44:55:66"),
					}), knownvalue.StringExact("11:22:33:44:55:66 (10.200.0.25)")),

					// unifi_port_forward
					querycheck.ExpectLength("unifi_port_forward.all", 2),
					querycheck.ExpectIdentity("unifi_port_forward.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact("pf-1"),
					}),

					// unifi_wan_sla
					querycheck.ExpectLength("unifi_wan_sla.all", 2),
					querycheck.ExpectIdentity("unifi_wan_sla.all", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact("sla-meo"),
					}),
				},
			},
			{
				Query:  true,
				Config: listQueryConfig(true),
				QueryResultChecks: []querycheck.QueryResultCheck{
					querycheck.ExpectResourceKnownValues("unifi_network.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingNetworkID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("existing-network")},
						{Path: tfjsonpath.New("vlan_id"), KnownValue: knownvalue.Int64Exact(200)},
					}),
					querycheck.ExpectResourceKnownValues("unifi_wifi_broadcast.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingWifiBroadcastID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("existing-wifi")},
						{Path: tfjsonpath.New("type"), KnownValue: knownvalue.StringExact("STANDARD")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_firewall_zone.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingZoneID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("existing-zone")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_firewall_policy.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingFirewallPolicyID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("existing-policy")},
						{Path: tfjsonpath.New("action"), KnownValue: knownvalue.StringExact("ALLOW")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_traffic_matching_list.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingTrafficMatchingListID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("existing-web-ports")},
						{Path: tfjsonpath.New("type"), KnownValue: knownvalue.StringExact("PORTS")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_dns_policy.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingDNSPolicyID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("domain"), KnownValue: knownvalue.StringExact("existing.example.internal")},
						{Path: tfjsonpath.New("type"), KnownValue: knownvalue.StringExact("TXT_RECORD")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_acl_rule.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact(api.existingACLRuleID),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("existing-acl")},
						{Path: tfjsonpath.New("action"), KnownValue: knownvalue.StringExact("BLOCK")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_dhcp_reservation.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("11:22:33:44:55:66"),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("fixed_ip"), KnownValue: knownvalue.StringExact("10.200.0.25")},
						{Path: tfjsonpath.New("enabled"), KnownValue: knownvalue.Bool(true)},
					}),
					querycheck.ExpectResourceKnownValues("unifi_port_forward.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact("pf-1"),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("https-ingress")},
						{Path: tfjsonpath.New("destination_port"), KnownValue: knownvalue.StringExact("443")},
					}),
					querycheck.ExpectResourceKnownValues("unifi_wan_sla.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.StringExact("sla-meo"),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("name"), KnownValue: knownvalue.StringExact("ping 1.1.1.1")},
						{Path: tfjsonpath.New("monitor_health_type"), KnownValue: knownvalue.StringExact("ALL")},
					}),
				},
			},
		},
	})
}

func TestAccIdentityImport(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	baseConfig := fmt.Sprintf(`%s
resource "unifi_network" "test" {
  site_id    = %q
  management = "UNMANAGED"
  name       = "identity-net"
  enabled    = true
  vlan_id    = 250
}

resource "unifi_wifi_broadcast" "test" {
  site_id                                 = %q
  type                                    = "STANDARD"
  name                                    = "identity-wifi"
  enabled                                 = true
  client_isolation_enabled                = false
  hide_name                               = false
  uapsd_enabled                           = false
  multicast_to_unicast_conversion_enabled = false
  broadcasting_frequencies_ghz            = [2.4, 5]
  advertise_device_name                   = false
  arp_proxy_enabled                       = false
  bss_transition_enabled                  = false

  network = {
    type = "NATIVE"
  }

  security_configuration = {
    type = "OPEN"
  }
}

resource "unifi_firewall_zone" "test" {
  site_id     = %q
  name        = "identity-zone"
  network_ids = [unifi_network.test.id]
}

resource "unifi_firewall_policy" "test" {
  site_id              = %q
  enabled              = true
  name                 = "identity-policy"
  action               = "ALLOW"
  allow_return_traffic = true
  source_zone_id       = unifi_firewall_zone.test.id
  destination_zone_id  = unifi_firewall_zone.test.id
  ip_version           = "IPV4"
  logging_enabled      = false
}

resource "unifi_traffic_matching_list" "test" {
  site_id = %q
  type    = "PORTS"
  name    = "identity-ports"
  ports   = [8080]
}

resource "unifi_dns_policy" "test" {
  site_id      = %q
  type         = "A_RECORD"
  enabled      = true
  domain       = "identity.example.internal"
  ipv4_address = "10.250.0.10"
  ttl_seconds  = 300
}

resource "unifi_acl_rule" "test" {
  site_id = %q
  type    = "IPV4"
  enabled = true
  name    = "identity-acl"
  action  = "BLOCK"
}

resource "unifi_dhcp_reservation" "test" {
  site_id     = %q
  mac_address = "aa:bb:cc:dd:ee:10"
  fixed_ip    = "10.250.0.20"
  enabled     = true
}

resource "unifi_port_forward" "test" {
  site_id          = %q
  name             = "identity-pf"
  enabled          = true
  wan_interface    = "wan"
  protocol         = "tcp"
  source           = "any"
  destination_port = "8443"
  forward_ip       = "10.250.0.30"
  forward_port     = "443"
  logging_enabled  = false
}

resource "unifi_wan_sla" "test" {
  site_id             = %q
  name                = "identity-sla"
  monitor_health_type = "ALL"
  monitors = [
    {
      type             = "ICMP"
      target           = "1.1.1.1"
      interval         = 5
      time_period      = 60
      threshold_policy = "any"
      loss_threshold   = 20
      latency_threshold = 300
    }
  ]
}
`,
		providerConfig(api.URL()),
		api.siteID, api.siteID, api.siteID, api.siteID, api.siteID,
		api.siteID, api.siteID, api.siteID, api.siteID, api.siteID,
	)

	siteIDCheck := knownvalue.StringExact(api.siteID)

	runProviderUnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_14_0),
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: baseConfig,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity("unifi_network.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_wifi_broadcast.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_firewall_zone.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_firewall_policy.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_traffic_matching_list.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_dns_policy.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_acl_rule.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_dhcp_reservation.test", map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("aa:bb:cc:dd:ee:10"),
					}),
					statecheck.ExpectIdentity("unifi_port_forward.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_wan_sla.test", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
				},
			},
			// Verify identity-based import (Terraform 1.12+) AND legacy composite ID import still work.
			{
				ResourceName:    "unifi_network.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:      "unifi_network.test",
				ImportState:       true,
				ImportStateKind:   resource.ImportCommandWithID,
				ImportStateIdFunc: testImportCompositeID("unifi_network.test", api.siteID),
				ImportStateVerify: true,
			},
			{
				ResourceName:    "unifi_wifi_broadcast.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_firewall_zone.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_firewall_policy.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_traffic_matching_list.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_dns_policy.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_acl_rule.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_dhcp_reservation.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:      "unifi_dhcp_reservation.test",
				ImportState:       true,
				ImportStateKind:   resource.ImportCommandWithID,
				ImportStateIdFunc: testImportResourceID("unifi_dhcp_reservation.test"),
				ImportStateVerify: true,
			},
			{
				ResourceName:    "unifi_port_forward.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
			{
				ResourceName:    "unifi_wan_sla.test",
				ImportState:     true,
				ImportStateKind: resource.ImportBlockWithResourceIdentity,
			},
		},
	})
}

func TestAccListResourcesDHCPReservationMixedClients(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	api.mu.Lock()
	api.dhcpReservations["default"] = map[string]client.DHCPReservation{
		"plain-nil": {
			ClientID:   "plain-nil",
			MACAddress: "aa:00:00:00:00:01",
			FixedIP:    nil,
			Enabled:    false,
			Name:       stringPtr("plain-client-nil"),
		},
		"plain-empty": {
			ClientID:   "plain-empty",
			MACAddress: "aa:00:00:00:00:02",
			FixedIP:    stringPtr(""),
			Enabled:    false,
			Name:       stringPtr("plain-client-empty"),
		},
		"enabled-res": {
			ClientID:   "enabled-res",
			MACAddress: "aa:00:00:00:00:03",
			FixedIP:    stringPtr("10.200.0.50"),
			Enabled:    true,
			Name:       stringPtr("enabled-reservation"),
		},
		"disabled-res": {
			ClientID:   "disabled-res",
			MACAddress: "aa:00:00:00:00:04",
			FixedIP:    stringPtr("10.200.0.51"),
			Enabled:    false,
			Name:       stringPtr("disabled-reservation"),
		},
	}
	api.mu.Unlock()

	queryCfg := func(includeResource bool) string {
		includeLine := ""
		if includeResource {
			includeLine = "\n  include_resource = true"
		}
		return fmt.Sprintf(`%s
list "unifi_dhcp_reservation" "all" {
  provider = unifi%s
  config {
    site_id = %q
  }
}
`, providerConfig(api.URL()), includeLine, api.siteID)
	}

	siteIDCheck := knownvalue.StringExact(api.siteID)

	runProviderUnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_14_0),
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Query:  true,
				Config: queryCfg(false),
				QueryResultChecks: []querycheck.QueryResultCheck{
					// Plain clients with nil or empty fixed_ip are skipped; enabled and disabled reservations stay listed.
					querycheck.ExpectLength("unifi_dhcp_reservation.all", 2),
					querycheck.ExpectResourceDisplayName("unifi_dhcp_reservation.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("aa:00:00:00:00:03"),
					}), knownvalue.StringExact("aa:00:00:00:00:03 (10.200.0.50)")),
					querycheck.ExpectResourceDisplayName("unifi_dhcp_reservation.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("aa:00:00:00:00:04"),
					}), knownvalue.StringExact("aa:00:00:00:00:04 (10.200.0.51)")),
				},
			},
			{
				Query:  true,
				Config: queryCfg(true),
				QueryResultChecks: []querycheck.QueryResultCheck{
					querycheck.ExpectLength("unifi_dhcp_reservation.all", 2),
					querycheck.ExpectResourceKnownValues("unifi_dhcp_reservation.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("aa:00:00:00:00:03"),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("fixed_ip"), KnownValue: knownvalue.StringExact("10.200.0.50")},
						{Path: tfjsonpath.New("enabled"), KnownValue: knownvalue.Bool(true)},
					}),
					querycheck.ExpectResourceKnownValues("unifi_dhcp_reservation.all", queryfilter.ByResourceIdentity(map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact("aa:00:00:00:00:04"),
					}), []querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("fixed_ip"), KnownValue: knownvalue.StringExact("10.200.0.51")},
						{Path: tfjsonpath.New("enabled"), KnownValue: knownvalue.Bool(false)},
					}),
				},
			},
		},
	})
}

func TestAccIdentityImportUpgradeFromReleasedProvider(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	cfg := fmt.Sprintf(`%s
resource "unifi_firewall_zone" "upgrade" {
  site_id     = %q
  name        = "upgrade-zone"
  network_ids = []
}

resource "unifi_dhcp_reservation" "upgrade" {
  site_id     = %q
  mac_address = %q
  fixed_ip    = "10.200.0.88"
  enabled     = true
}
`, providerConfig(api.URL()), api.siteID, api.siteID, api.existingAdoptedDeviceMAC)

	siteIDCheck := knownvalue.StringExact(api.siteID)

	runProviderUnitTest(t, resource.TestCase{
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_12_0),
		},
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"unifi": {
						Source:            "BadgerOps/unifi",
						VersionConstraint: "0.7.0",
					},
				},
				Config: cfg,
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   cfg,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity("unifi_firewall_zone.upgrade", map[string]knownvalue.Check{
						"site_id": siteIDCheck,
						"id":      knownvalue.NotNull(),
					}),
					statecheck.ExpectIdentity("unifi_dhcp_reservation.upgrade", map[string]knownvalue.Check{
						"site_id":     siteIDCheck,
						"mac_address": knownvalue.StringExact(normalizeMACAddress(api.existingAdoptedDeviceMAC)),
					}),
				},
			},
		},
	})
}
