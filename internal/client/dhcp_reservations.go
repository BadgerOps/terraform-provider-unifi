package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

type DHCPReservation struct {
	ClientID                  string  `json:"_id,omitempty"`
	MACAddress                string  `json:"mac"`
	NetworkID                 *string `json:"network_id,omitempty"`
	FixedIP                   *string `json:"fixed_ip,omitempty"`
	Enabled                   bool    `json:"use_fixedip"`
	Hostname                  *string `json:"hostname,omitempty"`
	Name                      *string `json:"name,omitempty"`
	LastIP                    *string `json:"last_ip,omitempty"`
	LastConnectionNetworkName *string `json:"last_connection_network_name,omitempty"`
}

type dhcpReservationCreateRequest struct {
	MACAddress string  `json:"mac"`
	Name       *string `json:"name,omitempty"`
}

type dhcpReservationUpdateRequest struct {
	ClientID  string  `json:"_id"`
	NetworkID *string `json:"network_id,omitempty"`
	FixedIP   *string `json:"fixed_ip,omitempty"`
	Enabled   bool    `json:"use_fixedip"`
}

func (c *Client) ListDHCPReservations(ctx context.Context, siteID string) ([]DHCPReservation, error) {
	siteReference, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("list dhcp reservations site id: %w", err)
	}

	return c.listDHCPReservationsWithSiteRef(ctx, siteReference)
}

func (c *Client) listDHCPReservationsWithSiteRef(ctx context.Context, siteReference string) ([]DHCPReservation, error) {
	var response legacyResponse[[]DHCPReservation]
	if err := c.doLegacyRequest(ctx, http.MethodGet, []string{"s", siteReference, "rest", "user"}, nil, &response); err != nil {
		return nil, fmt.Errorf("list dhcp reservations: %w", err)
	}

	return response.Data, nil
}

func (c *Client) GetDHCPReservation(ctx context.Context, siteID, macAddress string) (*DHCPReservation, error) {
	siteReference, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("list dhcp reservations site id: %w", err)
	}

	return c.getDHCPReservationWithSiteRef(ctx, siteID, siteReference, macAddress)
}

func (c *Client) getDHCPReservationWithSiteRef(ctx context.Context, siteID, siteReference, macAddress string) (*DHCPReservation, error) {
	reservations, err := c.listDHCPReservationsWithSiteRef(ctx, siteReference)
	if err != nil {
		return nil, err
	}

	for _, reservation := range reservations {
		if strings.EqualFold(reservation.MACAddress, macAddress) {
			return &reservation, nil
		}
	}

	return nil, &MissingClientError{
		SiteID:     siteID,
		MACAddress: macAddress,
	}
}

func (c *Client) UpsertDHCPReservation(ctx context.Context, siteID, macAddress, fixedIP string, enabled bool) (*DHCPReservation, error) {
	siteReference, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("update dhcp reservation site id: %w", err)
	}

	existing, err := c.getDHCPReservationWithSiteRef(ctx, siteID, siteReference, macAddress)
	if err != nil {
		if !IsMissingClient(err) {
			return nil, err
		}

		existing, err = c.ensureDHCPReservationClient(ctx, siteID, siteReference, macAddress)
		if err != nil {
			return nil, err
		}
	}

	networkID, err := c.resolveDHCPReservationNetworkID(ctx, siteID, fixedIP)
	if err != nil {
		return nil, err
	}
	if networkID == nil {
		networkID = existing.NetworkID
	}

	fixedIPValue := strings.TrimSpace(fixedIP)
	request := dhcpReservationUpdateRequest{
		ClientID:  existing.ClientID,
		NetworkID: networkID,
		FixedIP:   &fixedIPValue,
		Enabled:   enabled,
	}

	if err := c.doLegacyRequest(
		ctx,
		http.MethodPut,
		[]string{"s", siteReference, "rest", "user", existing.ClientID},
		request,
		nil,
	); err != nil {
		if holder, ok := fixedIPHolder(err); ok {
			return nil, fmt.Errorf("update dhcp reservation: the controller won't reserve %s for %s while client %s uses it; disconnect that client or forget it in the controller, then apply again: %w", fixedIPValue, macAddress, holder, err)
		}
		return nil, fmt.Errorf("update dhcp reservation: %w", err)
	}

	return c.getDHCPReservationWithSiteRef(ctx, siteID, siteReference, macAddress)
}

func (c *Client) ensureDHCPReservationClient(ctx context.Context, siteID, siteReference, macAddress string) (*DHCPReservation, error) {
	device, err := c.findAdoptedDeviceByMAC(ctx, siteID, macAddress)
	if err != nil {
		return nil, fmt.Errorf("prepare dhcp reservation client: %w", err)
	}
	if device == nil {
		return nil, &MissingClientError{
			SiteID:     siteID,
			MACAddress: macAddress,
		}
	}

	request := dhcpReservationCreateRequest{
		MACAddress: strings.TrimSpace(macAddress),
		Name:       nonEmptyString(device.Name),
	}

	if err := c.doLegacyRequestWithExpectedStatus(
		ctx,
		http.MethodPost,
		[]string{"s", siteReference, "rest", "user"},
		request,
		nil,
		http.StatusOK,
		http.StatusCreated,
	); err != nil {
		return nil, fmt.Errorf("create dhcp reservation client: %w", err)
	}

	return c.getDHCPReservationWithSiteRef(ctx, siteID, siteReference, macAddress)
}

func (c *Client) findAdoptedDeviceByMAC(ctx context.Context, siteID, macAddress string) (*Device, error) {
	devices, err := c.ListDevices(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("list adopted devices: %w", err)
	}

	for _, device := range devices {
		if strings.EqualFold(device.MacAddress, macAddress) {
			matchedDevice := device
			return &matchedDevice, nil
		}
	}

	return nil, nil
}

func (c *Client) resolveDHCPReservationNetworkID(ctx context.Context, siteID, fixedIP string) (*string, error) {
	address, err := netip.ParseAddr(strings.TrimSpace(fixedIP))
	if err != nil {
		return nil, fmt.Errorf("parse dhcp reservation fixed ip %q: %w", fixedIP, err)
	}

	entries, err := c.cachedNetworkPrefixes(ctx, siteID)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		if entry.prefix.Contains(address) {
			networkID := entry.networkID
			return &networkID, nil
		}
	}

	return nil, nil
}

func ipv4Prefix(configuration *IPv4Configuration) (netip.Prefix, bool) {
	if configuration == nil {
		return netip.Prefix{}, false
	}

	address, err := netip.ParseAddr(strings.TrimSpace(configuration.HostIPAddress))
	if err != nil {
		return netip.Prefix{}, false
	}

	return netip.PrefixFrom(address, int(configuration.PrefixLength)).Masked(), true
}

func nonEmptyString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}

func (c *Client) DeleteDHCPReservation(ctx context.Context, siteID, macAddress string) error {
	siteReference, err := c.resolveLegacySiteReference(ctx, siteID)
	if err != nil {
		return fmt.Errorf("delete dhcp reservation site id: %w", err)
	}

	existing, err := c.getDHCPReservationWithSiteRef(ctx, siteID, siteReference, macAddress)
	if err != nil {
		if IsMissingClient(err) {
			return nil
		}
		return err
	}

	request := dhcpReservationUpdateRequest{
		ClientID: existing.ClientID,
		FixedIP:  existing.FixedIP,
		Enabled:  false,
	}

	if err := c.doLegacyRequest(
		ctx,
		http.MethodPut,
		[]string{"s", siteReference, "rest", "user", existing.ClientID},
		request,
		nil,
	); err != nil {
		return fmt.Errorf("delete dhcp reservation: %w", err)
	}

	return nil
}

// fixedIPHolder recognises api.err.FixedIpAlreadyUsedByClient and returns the
// MAC of the client that holds the address (meta.mac). The controller refuses
// to reserve an address another client still uses, for example when a
// reservation moves to a new MAC while the old device is online with that
// address. Terraform can't resolve that itself.
func fixedIPHolder(err error) (string, bool) {
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Message != "api.err.FixedIpAlreadyUsedByClient" {
		return "", false
	}
	var body struct {
		Meta struct {
			MAC string `json:"mac"`
		} `json:"meta"`
	}
	if json.Unmarshal([]byte(apiErr.Body), &body) != nil || body.Meta.MAC == "" {
		return "another client", true
	}
	return body.Meta.MAC, true
}
