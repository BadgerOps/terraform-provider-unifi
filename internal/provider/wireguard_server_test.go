package provider

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	tfstate "github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

const wireGuardResource = "unifi_wireguard_server.test"

// wireGuardPublicKey derives the public key the way the controller does, so the
// mock rejects anything that is not a usable X25519 private key.
func wireGuardPublicKey(privateKey string) (string, bool) {
	raw, err := base64.StdEncoding.DecodeString(privateKey)
	if err != nil || len(raw) != 32 {
		return "", false
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", false
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), true
}

// handleNetworkconfWrites stores what the client sends as the whole networkconf
// object, as the controller does: a PUT that drops a field loses it. Like the
// controller, it refuses a WireGuard server without a private key and lists
// the server in the Integration API under its external_id.
func (api *mockUniFiAPI) handleNetworkconfWrites(w http.ResponseWriter, r *http.Request, segments []string) {
	api.mu.Lock()
	defer api.mu.Unlock()
	if segments[1] != "default" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	index := -1
	if len(segments) == 5 {
		for i, network := range api.legacyNetworkconfs {
			if network["_id"] == segments[4] {
				index = i
			}
		}
		if index < 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
	}
	switch {
	case len(segments) == 5 && r.Method == http.MethodDelete:
		delete(api.vpnServers[api.siteID], api.legacyNetworkconfs[index]["external_id"].(string))
		api.legacyNetworkconfs = append(api.legacyNetworkconfs[:index], api.legacyNetworkconfs[index+1:]...)
		api.networkconfWrites++
		api.writeLegacyJSON(w, http.StatusOK, []any{})
	case (len(segments) == 4 && r.Method == http.MethodPost) || (len(segments) == 5 && r.Method == http.MethodPut):
		var network map[string]any
		if err := json.NewDecoder(r.Body).Decode(&network); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		api.networkconfWrites++
		privateKey, _ := network["x_wireguard_private_key"].(string)
		if api.networkconfWriteFailure {
			// Some controller errors echo submitted values back.
			api.writeJSON(w, http.StatusBadRequest, map[string]any{
				"meta": map[string]string{"rc": "error", "msg": "api.err.InvalidPayload x_wireguard_private_key=" + privateKey},
				"data": []any{network},
			})
			return
		}
		publicKey, ok := wireGuardPublicKey(privateKey)
		if !ok {
			api.writeJSON(w, http.StatusBadRequest, map[string]any{"meta": map[string]string{"rc": "error", "msg": "api.err.WireguardPrivateKeyRequired"}, "data": []any{}})
			return
		}
		if network["purpose"] != "remote-user-vpn" || network["vpn_type"] != "wireguard-server" {
			http.Error(w, "not a WireGuard server", http.StatusBadRequest)
			return
		}
		for _, key := range []string{"name", "ip_subnet", "wireguard_interface", "dhcpd_dns_1", "dhcpd_dns_2", "dhcpd_dns_3", "dhcpd_dns_4"} {
			if _, ok := network[key].(string); !ok {
				http.Error(w, "missing string field: "+key, http.StatusBadRequest)
				return
			}
		}
		for _, key := range []string{"enabled", "dhcpd_dns_enabled"} {
			if _, ok := network[key].(bool); !ok {
				http.Error(w, "missing bool field: "+key, http.StatusBadRequest)
				return
			}
		}
		if _, ok := network["local_port"].(float64); !ok {
			http.Error(w, "missing number field: local_port", http.StatusBadRequest)
			return
		}
		network["wireguard_public_key"] = publicKey
		if r.Method == http.MethodPost {
			network["_id"] = api.newID()
			network["external_id"] = api.newID()
			network["wireguard_id"] = float64(len(api.legacyNetworkconfs) + 1)
			api.legacyNetworkconfs = append(api.legacyNetworkconfs, network)
		} else {
			network["_id"] = segments[4]
			api.legacyNetworkconfs[index] = network
		}
		externalID, _ := network["external_id"].(string)
		api.vpnServers[api.siteID][externalID] = client.VPNServer{
			ID: externalID, Name: network["name"].(string), Enabled: network["enabled"].(bool),
			Type: "WIREGUARD", Metadata: client.ReferenceMetadata{Origin: "USER_DEFINED"},
		}
		api.writeLegacyJSON(w, http.StatusOK, []any{network})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

const existingWireGuardID = "19aea99e-0000-4000-8000-000000000001"

// existingWireGuardKey is a throwaway test key, never a real one.
var existingWireGuardKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x41}, 32))

// seedWireGuardServer is the shape of a server created in the UniFi UI on a
// real controller (Network 11.1, 2026-12): DNS off, a custom port, and fields
// this resource does not model.
func seedWireGuardServer(api *mockUniFiAPI) {
	api.mu.Lock()
	defer api.mu.Unlock()
	publicKey, _ := wireGuardPublicKey(existingWireGuardKey)
	api.legacyNetworkconfs = append(api.legacyNetworkconfs, map[string]any{
		"_id": "9a5212f7-0000-4000-8000-000000000002", "external_id": existingWireGuardID,
		"name": "VPN", "purpose": "remote-user-vpn", "vpn_type": "wireguard-server", "enabled": true,
		"ip_subnet": "192.168.4.1/24", "local_port": float64(51821), "wireguard_interface": "wan",
		"wireguard_local_wan_ip": "any", "wireguard_id": float64(2), "dhcpd_dns_enabled": false,
		"dhcpd_dns_1": "", "dhcpd_dns_2": "", "dhcpd_start": "192.168.4.2", "dhcpd_stop": "192.168.4.254",
		"radiusprofile_id": "b1dfd0de-0000-4000-8000-000000000003", "mss_clamp": "auto",
		"wireguard_public_key": publicKey, "x_wireguard_private_key": existingWireGuardKey,
	})
	api.vpnServers[api.siteID][existingWireGuardID] = client.VPNServer{ID: existingWireGuardID, Name: "VPN", Enabled: true, Type: "WIREGUARD", Metadata: client.ReferenceMetadata{Origin: "USER_DEFINED"}}
}

func (api *mockUniFiAPI) wireGuardNetwork(name string) map[string]any {
	api.mu.Lock()
	defer api.mu.Unlock()
	for _, network := range api.legacyNetworkconfs {
		if network["name"] == name && network["vpn_type"] == "wireguard-server" {
			return network
		}
	}
	return nil
}

func (api *mockUniFiAPI) setWireGuardField(name, key string, value any) {
	network := api.wireGuardNetwork(name)
	api.mu.Lock()
	defer api.mu.Unlock()
	network[key] = value
}

func wireGuardConfig(api *mockUniFiAPI, name, extra string) string {
	return siteLookupConfig(api.URL()) + fmt.Sprintf(`
resource "unifi_wireguard_server" "test" {
  site_id = data.unifi_site.main.id
  name    = %q
  subnet  = "192.168.4.1/24"
  %s
}
`, name, extra)
}

// checkPrivateKeyNotInState fails if the controller's private key appears in
// any attribute of the resource's state.
func checkPrivateKeyNotInState(api *mockUniFiAPI, name string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		network := api.wireGuardNetwork(name)
		if network == nil {
			return fmt.Errorf("no WireGuard server %q on the controller", name)
		}
		privateKey, _ := network["x_wireguard_private_key"].(string)
		for key, value := range state.RootModule().Resources[wireGuardResource].Primary.Attributes {
			if privateKey != "" && strings.Contains(value, privateKey) {
				return fmt.Errorf("private key stored in state attribute %s", key)
			}
		}
		return nil
	}
}

func checkControllerPublicKey(api *mockUniFiAPI, name string) resource.TestCheckFunc {
	return func(state *tfstate.State) error {
		network := api.wireGuardNetwork(name)
		if network == nil {
			return fmt.Errorf("no WireGuard server %q on the controller", name)
		}
		return resource.TestCheckResourceAttr(wireGuardResource, "public_key", network["wireguard_public_key"].(string))(state)
	}
}

func TestAccResourceWireGuardServer(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	var firstKey string
	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(_ *tfstate.State) error {
			if api.wireGuardNetwork("Employee-VPN") != nil || api.wireGuardNetwork("Staff-VPN") != nil {
				return fmt.Errorf("WireGuard server survived destroy")
			}
			return nil
		},
		Steps: []resource.TestStep{{
			// Given only a name and a subnet, the server gets working defaults
			// and is visible to everything that references VPN servers by ID.
			Config: wireGuardConfig(api, "Employee-VPN", "") + `
data "unifi_vpn_server" "lookup" {
  site_id = data.unifi_site.main.id
  name    = unifi_wireguard_server.test.name
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrPair(wireGuardResource, "id", "data.unifi_vpn_server.lookup", "id"),
				resource.TestCheckResourceAttr("data.unifi_vpn_server.lookup", "type", "WIREGUARD"),
				resource.TestCheckResourceAttr(wireGuardResource, "enabled", "true"),
				resource.TestCheckResourceAttr(wireGuardResource, "port", "51820"),
				resource.TestCheckResourceAttr(wireGuardResource, "wan_interface", "wan"),
				resource.TestCheckResourceAttr(wireGuardResource, "dns_servers.#", "0"),
				resource.TestCheckResourceAttrSet(wireGuardResource, "networkconf_id"),
				checkControllerPublicKey(api, "Employee-VPN"),
				checkPrivateKeyNotInState(api, "Employee-VPN"),
				func(*tfstate.State) error {
					firstKey, _ = api.wireGuardNetwork("Employee-VPN")["x_wireguard_private_key"].(string)
					return nil
				},
			),
		}, {
			// Changing settings keeps the server's key and fields set outside
			// Terraform.
			PreConfig: func() { api.setWireGuardField("Employee-VPN", "mdns_enabled", true) },
			Config:    wireGuardConfig(api, "Staff-VPN", "enabled = false\nport = 51822\nwan_interface = \"wan2\"\ndns_servers = [\"192.168.4.1\", \"9.9.9.9\"]"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(wireGuardResource, plancheck.ResourceActionUpdate),
			}},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(wireGuardResource, "name", "Staff-VPN"),
				resource.TestCheckResourceAttr(wireGuardResource, "enabled", "false"),
				resource.TestCheckResourceAttr(wireGuardResource, "port", "51822"),
				resource.TestCheckResourceAttr(wireGuardResource, "wan_interface", "wan2"),
				resource.TestCheckResourceAttr(wireGuardResource, "dns_servers.#", "2"),
				resource.TestCheckResourceAttr(wireGuardResource, "dns_servers.1", "9.9.9.9"),
				func(*tfstate.State) error {
					network := api.wireGuardNetwork("Staff-VPN")
					if network["x_wireguard_private_key"] != firstKey {
						return fmt.Errorf("update replaced the server's private key")
					}
					if network["mdns_enabled"] != true {
						return fmt.Errorf("update dropped a field set outside Terraform: %v", network)
					}
					if network["dhcpd_dns_enabled"] != true || network["dhcpd_dns_1"] != "192.168.4.1" {
						return fmt.Errorf("DNS servers not handed out: %v", network)
					}
					return nil
				},
			),
		}, {
			// Removing the DNS servers stops handing them out.
			Config: wireGuardConfig(api, "Staff-VPN", "dns_servers = []"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(wireGuardResource, "dns_servers.#", "0"),
				func(*tfstate.State) error {
					network := api.wireGuardNetwork("Staff-VPN")
					if network["dhcpd_dns_enabled"] != false || network["dhcpd_dns_1"] != "" {
						return fmt.Errorf("DNS servers still handed out: %v", network)
					}
					return nil
				},
			),
		}, {
			ResourceName: wireGuardResource, ImportState: true, ImportStateVerify: true,
			ImportStateIdFunc: testImportCompositeID(wireGuardResource, api.siteID),
		}},
	})
}

// An operator adopts a server that was created in the UI: importing it and
// declaring only name and subnet must not change anything on the controller.
func TestAccResourceWireGuardServerAdoptsExistingServer(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	seedWireGuardServer(api)

	config := wireGuardConfig(api, "VPN", "")
	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config, ResourceName: wireGuardResource, ImportState: true, ImportStatePersist: true,
			ImportStateId: api.siteID + "/" + existingWireGuardID,
			ImportStateCheck: func(states []*tfstate.InstanceState) error {
				attributes := states[0].Attributes
				for key, want := range map[string]string{"name": "VPN", "port": "51821", "subnet": "192.168.4.1/24", "enabled": "true", "dns_servers.#": "0", "wan_interface": "wan"} {
					if attributes[key] != want {
						return fmt.Errorf("imported %s = %q, want %q", key, attributes[key], want)
					}
				}
				return nil
			},
		}, {
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectEmptyPlan(),
			}},
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(wireGuardResource, "id", existingWireGuardID),
				checkControllerPublicKey(api, "VPN"),
				checkPrivateKeyNotInState(api, "VPN"),
			),
		}, {
			// Drift made in the UI shows up and is reverted on the next apply.
			PreConfig: func() { api.setWireGuardField("VPN", "name", "Renamed-in-UI") },
			Config:    wireGuardConfig(api, "VPN", "port = 51821"),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(wireGuardResource, plancheck.ResourceActionUpdate),
			}},
			Check: func(*tfstate.State) error {
				network := api.wireGuardNetwork("VPN")
				if network == nil || network["x_wireguard_private_key"] != existingWireGuardKey || network["radiusprofile_id"] == nil {
					return fmt.Errorf("drift repair changed the key or dropped fields: %v", network != nil)
				}
				return nil
			},
		}},
	})
}

// A server deleted in the UI is planned for creation again instead of failing.
func TestAccResourceWireGuardServerRecreatesServerDeletedOutsideTerraform(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config: wireGuardConfig(api, "Employee-VPN", ""),
		}, {
			PreConfig: func() {
				api.mu.Lock()
				defer api.mu.Unlock()
				api.legacyNetworkconfs = []map[string]any{}
				api.vpnServers[api.siteID] = map[string]client.VPNServer{}
			},
			Config: wireGuardConfig(api, "Employee-VPN", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction(wireGuardResource, plancheck.ResourceActionCreate),
			}},
			Check: checkControllerPublicKey(api, "Employee-VPN"),
		}},
	})
}

// When the controller rejects a server, the operator sees why, and the
// generated private key does not leak into the error output.
func TestAccResourceWireGuardServerRejectedCreateDoesNotLeakPrivateKey(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()
	api.networkconfWriteFailure = true

	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      wireGuardConfig(api, "Employee-VPN", ""),
			ExpectError: regexp.MustCompile(`(?s)Unable to create WireGuard server.*api\.err\.InvalidPayload x_wireguard_private_key=<redacted>`),
		}},
	})
}

func TestAccResourceWireGuardServerRejectsInvalidSettingsBeforeAnyWrite(t *testing.T) {
	api := newMockUniFiAPI(t)
	defer api.Close()

	steps := []resource.TestStep{}
	for _, tc := range []struct{ extra, want string }{
		{`subnet = "192.168.4.0/24"`, `gateway address`},
		{`subnet = "192.168.4.1"`, `gateway address`},
		{`subnet = "fd00::1/64"`, `gateway address`},
		{`port = 0`, `between 1 and 65535`},
		{`wan_interface = "lan"`, `wan_interface`},
		{`dns_servers = ["a.b.c.d"]`, `IPv4`},
		{`dns_servers = ["1.1.1.1", "1.0.0.1", "9.9.9.9", "8.8.8.8", "8.8.4.4"]`, `at most 4`},
	} {
		config := strings.Replace(wireGuardConfig(api, "Employee-VPN", tc.extra), "  subnet  = \"192.168.4.1/24\"\n", "", strings.Count(tc.extra, "subnet"))
		steps = append(steps, resource.TestStep{Config: config, PlanOnly: true, ExpectError: regexp.MustCompile(tc.want)})
	}
	runProviderUnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: func(_ *tfstate.State) error {
			if api.networkconfWrites != 0 {
				return fmt.Errorf("invalid settings reached the controller")
			}
			return nil
		},
		Steps: steps,
	})
}
