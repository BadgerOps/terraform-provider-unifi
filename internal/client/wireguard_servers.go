package client

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	wireGuardServerPurpose = "remote-user-vpn"
	wireGuardServerType    = "wireguard-server"
	wireGuardKeyField      = "x_wireguard_private_key"
)

// WireGuardServer is a WireGuard remote-access VPN server: a legacy networkconf
// object. ExternalID is the Integration API ID that VPN server lookups and
// firewall policies use. The private key is deliberately not a field: it is
// generated on create, kept only in the controller, and preserved on update
// through the raw fields.
type WireGuardServer struct {
	ID           string `json:"_id,omitempty"`
	ExternalID   string `json:"external_id,omitempty"`
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	Subnet       string `json:"ip_subnet"`
	Port         int64  `json:"local_port"`
	WANInterface string `json:"wireguard_interface"`
	DNSEnabled   bool   `json:"dhcpd_dns_enabled"`
	DNS1         string `json:"dhcpd_dns_1"`
	DNS2         string `json:"dhcpd_dns_2"`
	DNS3         string `json:"dhcpd_dns_3"`
	DNS4         string `json:"dhcpd_dns_4"`
	PublicKey    string `json:"wireguard_public_key,omitempty"`
	purpose      string
	vpnType      string
	rawFields    map[string]json.RawMessage
}

// DNSServers returns the DNS servers handed to clients, in order.
func (s WireGuardServer) DNSServers() []string {
	servers := []string{}
	if !s.DNSEnabled {
		return servers
	}
	for _, server := range []string{s.DNS1, s.DNS2, s.DNS3, s.DNS4} {
		if server != "" {
			servers = append(servers, server)
		}
	}
	return servers
}

// SetDNSServers hands the given servers (at most four) to clients; none turns
// DNS handout off.
func (s *WireGuardServer) SetDNSServers(servers []string) {
	slots := [4]string{}
	copy(slots[:], servers)
	s.DNSEnabled = len(servers) > 0
	s.DNS1, s.DNS2, s.DNS3, s.DNS4 = slots[0], slots[1], slots[2], slots[3]
}

func (s *WireGuardServer) UnmarshalJSON(data []byte) error {
	type wireWireGuardServer WireGuardServer
	var decoded wireWireGuardServer
	raw, err := unmarshalWithRawFields(data, &decoded)
	if err != nil {
		return err
	}
	var kind struct {
		Purpose string `json:"purpose"`
		VPNType string `json:"vpn_type"`
	}
	if err := json.Unmarshal(data, &kind); err != nil {
		return err
	}
	decoded.purpose, decoded.vpnType, decoded.rawFields = kind.Purpose, kind.VPNType, raw
	*s = WireGuardServer(decoded)
	return nil
}

func (s WireGuardServer) isWireGuardServer() bool {
	return s.purpose == wireGuardServerPurpose && s.vpnType == wireGuardServerType
}

// GenerateWireGuardKeyPair returns a new base64 X25519 key pair, clamped like
// `wg genkey`.
func GenerateWireGuardKeyPair(random io.Reader) (privateKey, publicKey string, err error) {
	raw := make([]byte, 32)
	if _, err := io.ReadFull(random, raw); err != nil {
		return "", "", fmt.Errorf("generate WireGuard key: %w", err)
	}
	raw[0] &= 248
	raw[31] = (raw[31] & 127) | 64
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", "", fmt.Errorf("generate WireGuard key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(raw), base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func (c *Client) listWireGuardServers(ctx context.Context, site string) ([]WireGuardServer, error) {
	var response legacyResponse[[]WireGuardServer]
	if err := c.doLegacyRequest(ctx, http.MethodGet, []string{"s", site, "rest", "networkconf"}, nil, &response); err != nil {
		return nil, fmt.Errorf("list networks: %w", err)
	}
	if response.Data == nil {
		return nil, fmt.Errorf("network list has missing or null data")
	}
	servers := []WireGuardServer{}
	for _, network := range response.Data {
		if network.isWireGuardServer() {
			servers = append(servers, network)
		}
	}
	return servers, nil
}

// GetWireGuardServer finds a WireGuard server by its Integration API ID.
func (c *Client) GetWireGuardServer(ctx context.Context, siteID, id string) (*WireGuardServer, error) {
	site, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("get WireGuard server site: %w", err)
	}
	return c.getWireGuardServer(ctx, site, func(s WireGuardServer) bool { return s.ExternalID == id }, id)
}

func (c *Client) getWireGuardServer(ctx context.Context, site string, match func(WireGuardServer) bool, id string) (*WireGuardServer, error) {
	servers, err := c.listWireGuardServers(ctx, site)
	if err != nil {
		return nil, err
	}
	for _, server := range servers {
		if match(server) {
			return &server, nil
		}
	}
	return nil, &Error{StatusCode: http.StatusNotFound, Message: fmt.Sprintf("WireGuard server %s not found in site %s", id, site)}
}

// CreateWireGuardServer creates a server with a newly generated private key.
// The controller does not generate one and rejects a server without it.
func (c *Client) CreateWireGuardServer(ctx context.Context, siteID string, server WireGuardServer) (*WireGuardServer, error) {
	site, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("create WireGuard server site: %w", err)
	}
	defer c.forgetLegacyNetworks(siteID)
	privateKey, publicKey, err := GenerateWireGuardKeyPair(rand.Reader)
	if err != nil {
		return nil, err
	}
	server.ID, server.ExternalID, server.PublicKey = "", "", publicKey
	payload := struct {
		WireGuardServer
		Purpose    string `json:"purpose"`
		VPNType    string `json:"vpn_type"`
		LocalWANIP string `json:"wireguard_local_wan_ip"`
		PrivateKey string `json:"x_wireguard_private_key"`
	}{WireGuardServer: server, Purpose: wireGuardServerPurpose, VPNType: wireGuardServerType, LocalWANIP: "any", PrivateKey: privateKey}
	var response legacyResponse[[]WireGuardServer]
	err = c.doLegacyRequestWithExpectedStatus(ctx, http.MethodPost, []string{"s", site, "rest", "networkconf"}, payload, &response, http.StatusOK, http.StatusCreated)
	if err != nil {
		return nil, redactSecret(fmt.Errorf("create WireGuard server: %w", err), privateKey)
	}
	if len(response.Data) != 1 || response.Data[0].ID == "" {
		return nil, fmt.Errorf("create WireGuard server: expected one network with an _id in response")
	}
	created := response.Data[0]
	if created.ExternalID != "" && created.isWireGuardServer() {
		return &created, nil
	}
	// Re-read when the response lacks the Integration API ID.
	return c.getWireGuardServer(ctx, site, func(s WireGuardServer) bool { return s.ID == created.ID }, created.ID)
}

// UpdateWireGuardServer overlays the modelled fields onto the complete fetched
// object, so the private key and unmodelled fields survive the full PUT.
func (c *Client) UpdateWireGuardServer(ctx context.Context, siteID, id string, server WireGuardServer) (*WireGuardServer, error) {
	site, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("update WireGuard server site: %w", err)
	}
	defer c.forgetLegacyNetworks(siteID)
	existing, err := c.getWireGuardServer(ctx, site, func(s WireGuardServer) bool { return s.ExternalID == id }, id)
	if err != nil {
		return nil, err
	}
	var privateKey string
	if raw, ok := existing.rawFields[wireGuardKeyField]; ok {
		_ = json.Unmarshal(raw, &privateKey)
	}
	if privateKey == "" {
		return nil, fmt.Errorf("WireGuard server %s: the controller did not return its private key, so an update would remove it; refusing to update", id)
	}
	server.ID, server.ExternalID, server.PublicKey = existing.ID, existing.ExternalID, existing.PublicKey
	modelled, err := json.Marshal(server)
	if err != nil {
		return nil, fmt.Errorf("encode WireGuard server: %w", err)
	}
	payload := existing.rawFields
	if err := json.Unmarshal(modelled, &payload); err != nil {
		return nil, fmt.Errorf("merge WireGuard server: %w", err)
	}
	var response legacyResponse[[]WireGuardServer]
	if err := c.doLegacyRequest(ctx, http.MethodPut, []string{"s", site, "rest", "networkconf", existing.ID}, payload, &response); err != nil {
		return nil, redactSecret(fmt.Errorf("update WireGuard server: %w", err), privateKey)
	}
	// Some controllers acknowledge without returning the object.
	return c.getWireGuardServer(ctx, site, func(s WireGuardServer) bool { return s.ExternalID == id }, id)
}

func (c *Client) DeleteWireGuardServer(ctx context.Context, siteID, id string) error {
	site, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return fmt.Errorf("delete WireGuard server site: %w", err)
	}
	defer c.forgetLegacyNetworks(siteID)
	existing, err := c.getWireGuardServer(ctx, site, func(s WireGuardServer) bool { return s.ExternalID == id }, id)
	if IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	err = c.doLegacyRequestWithExpectedStatus(ctx, http.MethodDelete, []string{"s", site, "rest", "networkconf", existing.ID}, nil, nil, http.StatusOK, http.StatusNoContent)
	if IsNotFound(err) {
		return nil
	}
	return err
}

// redactSecret removes a secret that a controller error may echo back.
func redactSecret(err error, secret string) error {
	if err == nil || secret == "" {
		return err
	}
	message := err.Error()
	// JSON may escape "/" in the base64 key as "\/".
	redacted := strings.NewReplacer(secret, "<redacted>", strings.ReplaceAll(secret, "/", `\/`), "<redacted>").Replace(message)
	if redacted == message {
		return err
	}
	return errors.New(redacted)
}
