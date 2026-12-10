package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccResourceTrafficMatchingList(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_traffic_matching_list.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_traffic_matching_list" "test" {
  site_id = data.unifi_site.main.id
  type    = "PORTS"
  name    = "web-ports"
  ports   = ["80", "443", "8443-8444"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "PORTS"),
					resource.TestCheckResourceAttr(resourceName, "name", "web-ports"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "80"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "443"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "8443-8444"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_traffic_matching_list" "test" {
  site_id = data.unifi_site.main.id
  type    = "PORTS"
  name    = "web-ports-updated"
  ports   = ["53", "443", "10000-10010"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "name", "web-ports-updated"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "53"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "443"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ports.*", "10000-10010"),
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

func TestAccResourceTrafficMatchingListIPAddresses(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_traffic_matching_list.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_traffic_matching_list" "test" {
  site_id        = data.unifi_site.main.id
  type           = "IPV4_ADDRESSES"
  name           = "protected-ipv4"
  ipv4_addresses = ["192.168.1.10", "192.168.1.0/24", "192.168.1.20-192.168.1.30"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "IPV4_ADDRESSES"),
					resource.TestCheckResourceAttr(resourceName, "name", "protected-ipv4"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ipv4_addresses.*", "192.168.1.10"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ipv4_addresses.*", "192.168.1.0/24"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ipv4_addresses.*", "192.168.1.20-192.168.1.30"),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_traffic_matching_list" "test" {
  site_id        = data.unifi_site.main.id
  type           = "IPV6_ADDRESSES"
  name           = "protected-ipv6"
  ipv6_addresses = ["2001:db8::10", "2001:db8::/64"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "type", "IPV6_ADDRESSES"),
					resource.TestCheckResourceAttr(resourceName, "name", "protected-ipv6"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ipv6_addresses.*", "2001:db8::10"),
					resource.TestCheckTypeSetElemAttr(resourceName, "ipv6_addresses.*", "2001:db8::/64"),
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
