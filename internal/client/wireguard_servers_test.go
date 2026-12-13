package client

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const wireGuardTestSite = "11111111-1111-1111-1111-111111111111"

func wireGuardTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/integration/v1/sites" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"data":[{"id":%q,"internalReference":"default","name":"Default"}],"totalCount":1}`, wireGuardTestSite)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/proxy/network/api/s/default/rest/networkconf") {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	c, err := New(Config{BaseURL: server.URL, APIKey: "test-key"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func writeNetworkconfs(w http.ResponseWriter, networks ...string) {
	_, _ = fmt.Fprintf(w, `{"meta":{"rc":"ok"},"data":[%s]}`, strings.Join(networks, ","))
}

const (
	wgServerJSON = `{"_id":"legacy-1","external_id":"ext-1","name":"VPN","purpose":"remote-user-vpn","vpn_type":"wireguard-server","enabled":true,"ip_subnet":"192.168.4.1/24","local_port":51821,"wireguard_interface":"wan","dhcpd_dns_enabled":false,"wireguard_public_key":"pub","x_wireguard_private_key":"a/b+c=","mss_clamp":"auto"}`
	lanJSON      = `{"_id":"legacy-2","external_id":"ext-2","name":"LAN","purpose":"corporate","ip_subnet":"10.0.0.1/24"}`
	clientVPN    = `{"_id":"legacy-3","external_id":"ext-3","name":"Out","purpose":"vpn-client","vpn_type":"wireguard-client"}`
)

func TestGenerateWireGuardKeyPairIsAClampedX25519Pair(t *testing.T) {
	privateKey, publicKey, err := GenerateWireGuardKeyPair(bytes.NewReader(bytes.Repeat([]byte{0xff}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(privateKey)
	if raw[0]&7 != 0 || raw[31]&128 != 0 || raw[31]&64 == 0 {
		t.Fatalf("private key not clamped: %x", raw)
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	if want := base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()); publicKey != want {
		t.Fatalf("public key = %s, want %s", publicKey, want)
	}
	if _, _, err := GenerateWireGuardKeyPair(bytes.NewReader(nil)); err == nil {
		t.Fatal("expected an error when randomness runs out")
	}
}

func TestWireGuardServerDNSServers(t *testing.T) {
	var server WireGuardServer
	server.SetDNSServers([]string{"192.168.4.1", "9.9.9.9"})
	if !server.DNSEnabled || server.DNS3 != "" || !reflect.DeepEqual(server.DNSServers(), []string{"192.168.4.1", "9.9.9.9"}) {
		t.Fatalf("set DNS servers: %#v", server)
	}
	server.SetDNSServers(nil)
	if server.DNSEnabled || server.DNS1 != "" || len(server.DNSServers()) != 0 {
		t.Fatalf("clear DNS servers: %#v", server)
	}
	disabled := WireGuardServer{DNSEnabled: false, DNS1: "1.1.1.1"}
	if len(disabled.DNSServers()) != 0 {
		t.Fatal("servers kept by the controller but not handed out must read as none")
	}
}

func TestGetWireGuardServerFindsOnlyWireGuardServersByIntegrationID(t *testing.T) {
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		writeNetworkconfs(w, lanJSON, clientVPN, wgServerJSON)
	})
	server, err := c.GetWireGuardServer(context.Background(), wireGuardTestSite, "ext-1")
	if err != nil {
		t.Fatal(err)
	}
	if server.ID != "legacy-1" || server.Port != 51821 || server.Subnet != "192.168.4.1/24" || server.PublicKey != "pub" {
		t.Fatalf("server = %#v", server)
	}
	for _, id := range []string{"ext-2", "ext-3", "missing"} {
		if _, err := c.GetWireGuardServer(context.Background(), wireGuardTestSite, id); !IsNotFound(err) {
			t.Fatalf("%s: err = %v, want not found", id, err)
		}
	}
}

func TestGetWireGuardServerErrors(t *testing.T) {
	for name, body := range map[string]string{
		"null data": `{"meta":{"rc":"ok"},"data":null}`,
		"api error": `{"meta":{"rc":"error","msg":"api.err.NoPermission"},"data":[]}`,
		"bad json":  `{"meta":{"rc":"ok"},"data":[{"name":1}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, body) })
			if _, err := c.GetWireGuardServer(context.Background(), wireGuardTestSite, "ext-1"); err == nil || IsNotFound(err) {
				t.Fatalf("err = %v, want a read error", err)
			}
		})
	}
}

func TestCreateWireGuardServerSendsGeneratedKeyAndRereadsWhenResponseLacksID(t *testing.T) {
	var posted map[string]any
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			if err := json.NewDecoder(r.Body).Decode(&posted); err != nil {
				t.Fatal(err)
			}
			// No external_id in the response: the client must re-read.
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[{"_id":"legacy-1"}]}`)
		case http.MethodGet:
			writeNetworkconfs(w, wgServerJSON)
		}
	})
	server := WireGuardServer{Name: "VPN", Enabled: true, Subnet: "192.168.4.1/24", Port: 51821, WANInterface: "wan"}
	created, err := c.CreateWireGuardServer(context.Background(), wireGuardTestSite, server)
	if err != nil {
		t.Fatal(err)
	}
	if created.ExternalID != "ext-1" {
		t.Fatalf("created = %#v", created)
	}
	privateKey, _ := posted["x_wireguard_private_key"].(string)
	raw, err := base64.StdEncoding.DecodeString(privateKey)
	if err != nil || len(raw) != 32 {
		t.Fatalf("posted private key is not a 32-byte base64 key")
	}
	key, _ := ecdh.X25519().NewPrivateKey(raw)
	if posted["wireguard_public_key"] != base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()) {
		t.Fatal("posted public key does not belong to the posted private key")
	}
	for field, want := range map[string]any{"purpose": "remote-user-vpn", "vpn_type": "wireguard-server", "wireguard_local_wan_ip": "any", "local_port": float64(51821), "dhcpd_dns_enabled": false} {
		if posted[field] != want {
			t.Fatalf("posted %s = %v, want %v", field, posted[field], want)
		}
	}
	if _, ok := posted["_id"]; ok {
		t.Fatal("create must not send an _id")
	}
}

func TestCreateWireGuardServerErrorsNeverContainThePrivateKey(t *testing.T) {
	var key string
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		var posted map[string]any
		_ = json.NewDecoder(r.Body).Decode(&posted)
		key, _ = posted["x_wireguard_private_key"].(string)
		// Echo the key, once plain and once JSON-escaped.
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"meta":{"rc":"error","msg":"bad key %s %s"},"data":[]}`, key, strings.ReplaceAll(key, "/", `\/`))
	})
	for range 16 { // only some generated keys contain "/"
		_, err := c.CreateWireGuardServer(context.Background(), wireGuardTestSite, WireGuardServer{Name: "VPN"})
		if err == nil || !strings.Contains(err.Error(), "bad key <redacted>") {
			t.Fatalf("err = %v, want a redacted controller error", err)
		}
		if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), strings.ReplaceAll(key, "/", `\/`)) {
			t.Fatalf("error leaks the key: %v", err)
		}
	}
}

func TestCreateWireGuardServerRejectsResponseWithoutID(t *testing.T) {
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[]}`)
	})
	if _, err := c.CreateWireGuardServer(context.Background(), wireGuardTestSite, WireGuardServer{Name: "VPN"}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestUpdateWireGuardServerKeepsKeyAndUnmodelledFields(t *testing.T) {
	var put map[string]any
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			if r.URL.Path != "/proxy/network/api/s/default/rest/networkconf/legacy-1" {
				t.Errorf("PUT to %s", r.URL.Path)
			}
			if err := json.NewDecoder(r.Body).Decode(&put); err != nil {
				t.Fatal(err)
			}
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[]}`)
		case http.MethodGet:
			writeNetworkconfs(w, wgServerJSON)
		}
	})
	server := WireGuardServer{Name: "Staff", Enabled: false, Subnet: "192.168.5.1/24", Port: 51822, WANInterface: "wan2"}
	server.SetDNSServers([]string{"9.9.9.9"})
	if _, err := c.UpdateWireGuardServer(context.Background(), wireGuardTestSite, "ext-1", server); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]any{
		"x_wireguard_private_key": "a/b+c=", "mss_clamp": "auto", "purpose": "remote-user-vpn", "external_id": "ext-1",
		"wireguard_public_key": "pub", "name": "Staff", "local_port": float64(51822), "dhcpd_dns_1": "9.9.9.9", "dhcpd_dns_enabled": true,
	} {
		if put[field] != want {
			t.Fatalf("PUT %s = %v, want %v", field, put[field], want)
		}
	}
}

func TestUpdateWireGuardServerRefusesWhenControllerHidesTheKey(t *testing.T) {
	puts := 0
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			puts++
		}
		writeNetworkconfs(w, strings.Replace(wgServerJSON, `,"x_wireguard_private_key":"a/b+c="`, "", 1))
	})
	_, err := c.UpdateWireGuardServer(context.Background(), wireGuardTestSite, "ext-1", WireGuardServer{Name: "VPN"})
	if err == nil || !strings.Contains(err.Error(), "private key") || puts != 0 {
		t.Fatalf("err = %v, puts = %d; want a refusal before any write", err, puts)
	}
}

func TestUpdateWireGuardServerErrors(t *testing.T) {
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"error","msg":"rejected a\/b+c="},"data":[]}`)
			return
		}
		writeNetworkconfs(w, wgServerJSON)
	})
	_, err := c.UpdateWireGuardServer(context.Background(), wireGuardTestSite, "ext-1", WireGuardServer{Name: "VPN"})
	if err == nil || strings.Contains(err.Error(), "a/b+c=") || strings.Contains(err.Error(), `a\/b+c=`) {
		t.Fatalf("err = %v, want a redacted error", err)
	}
	if _, err := c.UpdateWireGuardServer(context.Background(), wireGuardTestSite, "missing", WireGuardServer{}); !IsNotFound(err) {
		t.Fatalf("err = %v, want not found", err)
	}
}

func TestDeleteWireGuardServer(t *testing.T) {
	var deleted []string
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deleted = append(deleted, r.URL.Path)
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[]}`)
			return
		}
		writeNetworkconfs(w, wgServerJSON)
	})
	if err := c.DeleteWireGuardServer(context.Background(), wireGuardTestSite, "ext-1"); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteWireGuardServer(context.Background(), wireGuardTestSite, "already-gone"); err != nil {
		t.Fatalf("deleting a missing server: %v", err)
	}
	if !reflect.DeepEqual(deleted, []string{"/proxy/network/api/s/default/rest/networkconf/legacy-1"}) {
		t.Fatalf("deleted = %v", deleted)
	}
}

func TestDeleteWireGuardServerReportsListErrors(t *testing.T) {
	c := wireGuardTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"meta":{"rc":"error","msg":"api.err.NoPermission"},"data":[]}`)
	})
	if err := c.DeleteWireGuardServer(context.Background(), wireGuardTestSite, "ext-1"); err == nil {
		t.Fatal("expected an error")
	}
}

func TestRedactSecret(t *testing.T) {
	if redactSecret(nil, "k") != nil {
		t.Fatal("nil error must stay nil")
	}
	original := errors.New("unrelated")
	if !errors.Is(redactSecret(original, "k/ey"), original) || !errors.Is(redactSecret(original, ""), original) {
		t.Fatal("an error without the secret must be returned unchanged")
	}
}
