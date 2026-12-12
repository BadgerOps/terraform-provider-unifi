package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// Two zones and one policy between them; name, the policy's destination
// zone and the ordering's policy order vary per step.
func firewallPlanTestConfig(api *mockUniFiAPI, policyName, destinationZone string, order string) string {
	return siteLookupConfig(api.URL()) + fmt.Sprintf(`
resource "unifi_network" "a" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "a"
  enabled    = true
  vlan_id    = 80
}

resource "unifi_network" "b" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "b"
  enabled    = true
  vlan_id    = 81
}

resource "unifi_network" "c" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "c"
  enabled    = true
  vlan_id    = 82
}

resource "unifi_firewall_zone" "a" {
  site_id     = data.unifi_site.main.id
  name        = "a"
  network_ids = [unifi_network.a.id]
}

resource "unifi_firewall_zone" "b" {
  site_id     = data.unifi_site.main.id
  name        = "b"
  network_ids = [unifi_network.b.id]
}

resource "unifi_firewall_zone" "c" {
  site_id     = data.unifi_site.main.id
  name        = "c"
  network_ids = [unifi_network.c.id]
}

resource "unifi_firewall_policy" "test" {
  site_id              = data.unifi_site.main.id
  enabled              = true
  name                 = %q
  action               = "ALLOW"
  allow_return_traffic = false
  source_zone_id       = unifi_firewall_zone.a.id
  destination_zone_id  = unifi_firewall_zone.%s.id
  ip_version           = "IPV4"
  logging_enabled      = false
}

resource "unifi_firewall_policy" "other" {
  site_id             = data.unifi_site.main.id
  enabled             = true
  name                = "other"
  action              = "BLOCK"
  source_zone_id      = unifi_firewall_zone.a.id
  destination_zone_id = unifi_firewall_zone.b.id
  ip_version          = "IPV4"
  logging_enabled     = false
}

resource "unifi_firewall_policy_ordering" "test" {
  site_id                          = data.unifi_site.main.id
  source_zone_id                   = unifi_firewall_zone.a.id
  destination_zone_id              = unifi_firewall_zone.b.id
  before_system_defined_policy_ids = %s
  after_system_defined_policy_ids  = []
  # Applied after the policy, so a policy moving out of this zone pair has left it.
  depends_on = [unifi_firewall_policy.test]
}
`, policyName, destinationZone, order)
}

// In-place changes plan the policy's id and index and the ordering's id as
// known values instead of "(known after apply)"; a move to another zone pair
// leaves the index unknown, because the controller assigns a new one.
func TestAccFirewallPlanKeepsKnownValues(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	policy := "unifi_firewall_policy.test"
	ordering := "unifi_firewall_policy_ordering.test"
	bothInB := "[unifi_firewall_policy.test.id, unifi_firewall_policy.other.id]"
	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: firewallPlanTestConfig(api, "first", "b", bothInB)},
			{
				// Renaming the policy: an in-place update.
				Config: firewallPlanTestConfig(api, "renamed", "b", bothInB),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(policy, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(policy, tfjsonpath.New("id"), knownvalue.NotNull()),
					plancheck.ExpectUnknownValue(policy, tfjsonpath.New("index")),
				}},
			},
			{
				// Reordering: the ordering's id stays known.
				Config: firewallPlanTestConfig(api, "renamed", "b", "[unifi_firewall_policy.other.id, unifi_firewall_policy.test.id]"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(ordering, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(ordering, tfjsonpath.New("id"), knownvalue.NotNull()),
				}},
			},
			{
				// Moving the policy to the zone pair a -> c: a new index, unknown in the plan,
				// and the apply must still be consistent.
				Config: firewallPlanTestConfig(api, "renamed", "c", "[unifi_firewall_policy.other.id]"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(policy, plancheck.ResourceActionUpdate),
					plancheck.ExpectKnownValue(policy, tfjsonpath.New("id"), knownvalue.NotNull()),
					plancheck.ExpectUnknownValue(policy, tfjsonpath.New("index")),
				}},
			},
		},
	})
}

// Two policies in one zone pair; the first can be left out.
func firewallSiblingPolicyConfig(api *mockUniFiAPI, withFirst bool, secondName string) string {
	first := ""
	if withFirst {
		first = `
resource "unifi_firewall_policy" "first" {
  site_id             = data.unifi_site.main.id
  enabled             = true
  name                = "first"
  action              = "BLOCK"
  source_zone_id      = unifi_firewall_zone.a.id
  destination_zone_id = unifi_firewall_zone.b.id
  ip_version          = "IPV4"
  logging_enabled     = false
}
`
	}
	return siteLookupConfig(api.URL()) + `
resource "unifi_network" "a" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "a"
  enabled    = true
  vlan_id    = 80
}

resource "unifi_network" "b" {
  site_id    = data.unifi_site.main.id
  management = "UNMANAGED"
  name       = "b"
  enabled    = true
  vlan_id    = 81
}

resource "unifi_firewall_zone" "a" {
  site_id     = data.unifi_site.main.id
  name        = "a"
  network_ids = [unifi_network.a.id]
}

resource "unifi_firewall_zone" "b" {
  site_id     = data.unifi_site.main.id
  name        = "b"
  network_ids = [unifi_network.b.id]
}
` + first + fmt.Sprintf(`
resource "unifi_firewall_policy" "second" {
  site_id              = data.unifi_site.main.id
  enabled              = true
  name                 = %q
  action               = "ALLOW"
  allow_return_traffic = false
  source_zone_id       = unifi_firewall_zone.a.id
  destination_zone_id  = unifi_firewall_zone.b.id
  ip_version           = "IPV4"
  logging_enabled      = false
}
`, secondName)
}

// The controller renumbers a zone pair when one of its policies is deleted, so
// a policy updated in the same apply can read back another index than it had.
// Its plan must not promise the old one, or the apply fails with "inconsistent
// result after apply" whenever the delete runs first.
func TestAccFirewallPolicyUpdateWhileSiblingDeleted(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: firewallSiblingPolicyConfig(api, true, "second")},
			{
				Config: firewallSiblingPolicyConfig(api, false, "second-renamed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("unifi_firewall_policy.first", plancheck.ResourceActionDestroy),
					plancheck.ExpectResourceAction("unifi_firewall_policy.second", plancheck.ResourceActionUpdate),
					// Terraform may delete "first" before or after this update, so the
					// plan can't know the index the controller will report.
					plancheck.ExpectUnknownValue("unifi_firewall_policy.second", tfjsonpath.New("index")),
				}},
			},
		},
	})
}
