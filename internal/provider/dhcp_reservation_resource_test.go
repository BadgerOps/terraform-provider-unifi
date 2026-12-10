package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccResourceDHCPReservation(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_dhcp_reservation.test"

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_dhcp_reservation" "test" {
  site_id     = data.unifi_site.main.id
  mac_address = "` + api.existingDHCPReservationMAC + `"
  fixed_ip    = "10.170.0.14"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "site_id", api.siteID),
					resource.TestCheckResourceAttr(resourceName, "mac_address", strings.ToLower(api.existingDHCPReservationMAC)),
					resource.TestCheckResourceAttr(resourceName, "fixed_ip", "10.170.0.14"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					resource.TestCheckResourceAttr(resourceName, "id", fmt.Sprintf("%s/%s", api.siteID, strings.ToLower(api.existingDHCPReservationMAC))),
				),
			},
			{
				Config: siteLookupConfig(api.URL()) + `
resource "unifi_dhcp_reservation" "test" {
  site_id     = data.unifi_site.main.id
  mac_address = "` + api.existingDHCPReservationMAC + `"
  fixed_ip    = "10.170.0.15"
  enabled     = false
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "fixed_ip", "10.170.0.15"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "false"),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testImportResourceID(resourceName),
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccResourceDHCPReservationCreatesConfiguredClientForAdoptedDevice(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_dhcp_reservation.test"
	config := siteLookupConfig(api.URL()) + `
resource "unifi_dhcp_reservation" "test" {
  site_id     = data.unifi_site.main.id
  mac_address = "` + api.existingAdoptedDeviceMAC + `"
  fixed_ip    = "10.200.0.25"
}
`

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "site_id", api.siteID),
					resource.TestCheckResourceAttr(resourceName, "mac_address", api.existingAdoptedDeviceMAC),
					resource.TestCheckResourceAttr(resourceName, "fixed_ip", "10.200.0.25"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
					func(_ *tfstate.State) error {
						for _, reservation := range api.dhcpReservations["default"] {
							if strings.EqualFold(reservation.MACAddress, api.existingAdoptedDeviceMAC) {
								if reservation.FixedIP == nil || *reservation.FixedIP != "10.200.0.25" {
									return fmt.Errorf("expected adopted device reservation fixed_ip to be set, got %#v", reservation.FixedIP)
								}
								if reservation.NetworkID == nil || *reservation.NetworkID != api.existingNetworkID {
									return fmt.Errorf("expected adopted device reservation network_id %q, got %#v", api.existingNetworkID, reservation.NetworkID)
								}
								if !reservation.Enabled {
									return fmt.Errorf("expected adopted device reservation to be enabled")
								}
								return nil
							}
						}

						return fmt.Errorf("expected adopted device reservation for MAC %s to be created", api.existingAdoptedDeviceMAC)
					},
				),
			},
		},
	})
}

func TestAccResourceDHCPReservationRecreatesMissingLegacyClient(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	resourceName := "unifi_dhcp_reservation.test"
	config := siteLookupConfig(api.URL()) + `
resource "unifi_dhcp_reservation" "test" {
  site_id     = data.unifi_site.main.id
  mac_address = "` + api.existingAdoptedDeviceMAC + `"
  fixed_ip    = "10.200.0.25"
}
`

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:             config,
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "fixed_ip", "10.200.0.25"),
					func(_ *tfstate.State) error {
						api.mu.Lock()
						defer api.mu.Unlock()

						for clientID, reservation := range api.dhcpReservations["default"] {
							if strings.EqualFold(reservation.MACAddress, api.existingAdoptedDeviceMAC) {
								delete(api.dhcpReservations["default"], clientID)
								return nil
							}
						}

						return fmt.Errorf("expected adopted device reservation for MAC %s to exist before deletion", api.existingAdoptedDeviceMAC)
					},
				),
			},
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "site_id", api.siteID),
					resource.TestCheckResourceAttr(resourceName, "mac_address", api.existingAdoptedDeviceMAC),
					resource.TestCheckResourceAttr(resourceName, "fixed_ip", "10.200.0.25"),
					resource.TestCheckResourceAttr(resourceName, "enabled", "true"),
				),
			},
		},
	})
}
