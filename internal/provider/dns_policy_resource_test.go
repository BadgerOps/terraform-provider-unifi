package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccResourceDNSPolicy(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_dns_policy.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_dns_policy" "test" {
  site_id      = data.unifi_site.main.id
  type         = "A_RECORD"
  enabled      = true
  domain       = "printer.internal"
  ipv4_address = "10.30.0.50"
  ttl_seconds  = 300
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "A_RECORD"),
					resource.TestCheckResourceAttr(resourceName, "domain", "printer.internal"),
					resource.TestCheckResourceAttr(resourceName, "ipv4_address", "10.30.0.50"),
					resource.TestCheckResourceAttr(resourceName, "ttl_seconds", "300"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_dns_policy" "test" {
  site_id       = data.unifi_site.main.id
  type          = "SRV_RECORD"
  enabled       = true
  domain        = "_ldap._tcp.example.internal"
  server_domain = "ldap01.example.internal"
  service       = "_ldap"
  protocol      = "_tcp"
  port          = 389
  priority      = 10
  weight        = 20
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "SRV_RECORD"),
					resource.TestCheckResourceAttr(resourceName, "server_domain", "ldap01.example.internal"),
					resource.TestCheckResourceAttr(resourceName, "service", "_ldap"),
					resource.TestCheckResourceAttr(resourceName, "protocol", "_tcp"),
					resource.TestCheckResourceAttr(resourceName, "port", "389"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testImportCompositeID(resourceName, api.siteID),
				ImportStateVerify: true,
			},
		},
	})
}
