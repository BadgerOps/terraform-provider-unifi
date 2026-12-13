package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

type mockUniFiAPI struct {
	server *httptest.Server

	mu sync.Mutex

	nextID int

	siteID                        string
	existingNetworkID             string
	existingZoneID                string
	existingFirewallPolicyID      string
	existingTrafficMatchingListID string
	existingWifiBroadcastID       string
	existingDNSPolicyID           string
	existingACLRuleID             string
	existingRadiusProfileID       string
	existingDeviceTagID           string
	existingVPNServerID           string
	existingSiteToSiteTunnelID    string
	existingDPIApplicationID      int64
	existingDPICategoryID         int64
	existingCountryCode           string
	existingSwitchDeviceID        string
	existingWANID                 string
	existingSwitchStackID         string
	existingMcLagDomainID         string
	existingSwitchStackLagID      string
	unitSwitchStackID             string
	unitSwitchStackLagID          string
	existingMcLagID               string
	existingDHCPReservationMAC    string
	existingAdoptedDeviceMAC      string

	sites                    map[string]client.Site
	networks                 map[string]map[string]client.Network
	rawNetworks              map[string]map[string]json.RawMessage
	wifiBroadcasts           map[string]map[string]client.WifiBroadcast
	rawWifiBroadcasts        map[string]map[string]json.RawMessage
	firewallZones            map[string]map[string]client.FirewallZone
	firewallPolicies         map[string]map[string]client.FirewallPolicy
	firewallPolicyOrderings  map[string]map[string]client.FirewallPolicyOrdering
	trafficMatchingLists     map[string]map[string]client.TrafficMatchingList
	radiusProfiles           map[string]map[string]client.RadiusProfile
	deviceTags               map[string]map[string]client.DeviceTag
	vpnServers               map[string]map[string]client.VPNServer
	siteToSiteVPNTunnels     map[string]map[string]client.SiteToSiteVPNTunnel
	devices                  map[string]map[string]client.Device
	dpiApplications          map[int64]client.DPIApplication
	dpiApplicationCategories map[int64]client.DPIApplicationCategory
	countries                map[string]client.Country
	dnsPolicies              map[string]map[string]client.DNSPolicy
	aclRules                 map[string]map[string]client.ACLRule
	aclRuleOrderings         map[string]client.ACLRuleOrdering
	wans                     map[string]map[string]client.WAN
	switchStacks             map[string]map[string]client.SwitchStack
	mcLagDomains             map[string]map[string]client.McLagDomain
	lags                     map[string]map[string]client.Lag
	dhcpReservations         map[string]map[string]client.DHCPReservation
	portForwards             map[string]map[string]any
	ipsSuppression           map[string]any
	ipsSuppressionPuts       int
	siteSettings             map[string]map[string]any
	siteSettingPuts          int
	siteSettingsBroken       bool
	legacyDevices            []map[string]any
	legacyNetworkconfs       []map[string]any
	networkconfWrites        int
	networkconfWriteFailure  bool
	devicePuts               int
	wanSLAs                  []map[string]any
	wanSLAWrites             int
	wanSLACreateOmitsID      bool
	wanSLAFailMethod         string
}

func newMockUniFiAPI(t *testing.T) *mockUniFiAPI {
	t.Helper()

	api := &mockUniFiAPI{
		nextID:                   1,
		sites:                    make(map[string]client.Site),
		networks:                 make(map[string]map[string]client.Network),
		rawNetworks:              make(map[string]map[string]json.RawMessage),
		wifiBroadcasts:           make(map[string]map[string]client.WifiBroadcast),
		rawWifiBroadcasts:        make(map[string]map[string]json.RawMessage),
		firewallZones:            make(map[string]map[string]client.FirewallZone),
		firewallPolicies:         make(map[string]map[string]client.FirewallPolicy),
		firewallPolicyOrderings:  make(map[string]map[string]client.FirewallPolicyOrdering),
		trafficMatchingLists:     make(map[string]map[string]client.TrafficMatchingList),
		radiusProfiles:           make(map[string]map[string]client.RadiusProfile),
		deviceTags:               make(map[string]map[string]client.DeviceTag),
		vpnServers:               make(map[string]map[string]client.VPNServer),
		siteToSiteVPNTunnels:     make(map[string]map[string]client.SiteToSiteVPNTunnel),
		devices:                  make(map[string]map[string]client.Device),
		dpiApplications:          make(map[int64]client.DPIApplication),
		dpiApplicationCategories: make(map[int64]client.DPIApplicationCategory),
		countries:                make(map[string]client.Country),
		dnsPolicies:              make(map[string]map[string]client.DNSPolicy),
		aclRules:                 make(map[string]map[string]client.ACLRule),
		aclRuleOrderings:         make(map[string]client.ACLRuleOrdering),
		wans:                     make(map[string]map[string]client.WAN),
		switchStacks:             make(map[string]map[string]client.SwitchStack),
		mcLagDomains:             make(map[string]map[string]client.McLagDomain),
		lags:                     make(map[string]map[string]client.Lag),
		dhcpReservations:         make(map[string]map[string]client.DHCPReservation),
		portForwards:             make(map[string]map[string]any),
		ipsSuppression: map[string]any{
			"_id": "setting-ips-suppression", "key": "ips_suppression", "site_id": "legacy-site",
			"alerts": []any{}, "whitelist": []any{map[string]any{"mode": "ip", "value": "192.0.2.200", "direction": "both"}},
		},
		siteSettings: newMockSiteSettings(),
	}

	api.seedFixtures()
	api.server = httptest.NewServer(http.HandlerFunc(api.serveHTTP))
	return api
}

func (api *mockUniFiAPI) Close() {
	api.server.Close()
}

func (api *mockUniFiAPI) URL() string {
	return api.server.URL
}

func (api *mockUniFiAPI) newID() string {
	id := fmt.Sprintf("00000000-0000-0000-0000-%012d", api.nextID)
	api.nextID++
	return id
}

func (api *mockUniFiAPI) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Header.Get("X-API-KEY") != "test-key" {
		writer.WriteHeader(http.StatusUnauthorized)
		return
	}

	if strings.HasPrefix(request.URL.Path, "/proxy/network/api/") {
		api.handleLegacyHTTP(writer, request)
		return
	}
	if strings.HasPrefix(request.URL.Path, "/proxy/network/v2/api/") {
		api.handleV2HTTP(writer, request)
		return
	}

	if !strings.HasPrefix(request.URL.Path, "/integration") {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	trimmedPath := strings.TrimPrefix(request.URL.Path, "/integration")
	segments := strings.Split(strings.Trim(trimmedPath, "/"), "/")
	if len(segments) < 1 || segments[0] != "v1" {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch {
	case len(segments) == 2 && segments[1] == "countries":
		api.handleCountries(writer, request)
		return
	case len(segments) == 3 && segments[1] == "dpi" && segments[2] == "applications":
		api.handleDPIApplications(writer, request)
		return
	case len(segments) == 3 && segments[1] == "dpi" && segments[2] == "categories":
		api.handleDPIApplicationCategories(writer, request)
		return
	}

	if len(segments) < 2 || segments[1] != "sites" {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch {
	case len(segments) == 2 && request.Method == http.MethodGet:
		writePage(writer, request, orderedSiteSlice(api.sites))
		return
	case len(segments) == 4 && segments[3] == "networks":
		api.handleNetworks(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "networks":
		api.handleNetwork(writer, request, segments[2], segments[4])
		return
	case len(segments) == 5 && segments[3] == "wifi" && segments[4] == "broadcasts":
		api.handleWifiBroadcasts(writer, request, segments[2])
		return
	case len(segments) == 6 && segments[3] == "wifi" && segments[4] == "broadcasts":
		api.handleWifiBroadcast(writer, request, segments[2], segments[5])
		return
	case len(segments) == 5 && segments[3] == "firewall" && segments[4] == "zones":
		api.handleFirewallZones(writer, request, segments[2])
		return
	case len(segments) == 6 && segments[3] == "firewall" && segments[4] == "zones":
		api.handleFirewallZone(writer, request, segments[2], segments[5])
		return
	case len(segments) == 5 && segments[3] == "firewall" && segments[4] == "policies":
		api.handleFirewallPolicies(writer, request, segments[2])
		return
	case len(segments) == 6 && segments[3] == "firewall" && segments[4] == "policies" && segments[5] == "ordering":
		api.handleFirewallPolicyOrdering(writer, request, segments[2])
		return
	case len(segments) == 6 && segments[3] == "firewall" && segments[4] == "policies":
		api.handleFirewallPolicy(writer, request, segments[2], segments[5])
		return
	case len(segments) == 4 && segments[3] == "traffic-matching-lists":
		api.handleTrafficMatchingLists(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "traffic-matching-lists":
		api.handleTrafficMatchingList(writer, request, segments[2], segments[4])
		return
	case len(segments) == 5 && segments[3] == "radius" && segments[4] == "profiles":
		api.handleRadiusProfiles(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "vpn" && segments[4] == "servers":
		api.handleVPNServers(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "vpn" && segments[4] == "site-to-site-tunnels":
		api.handleSiteToSiteVPNTunnels(writer, request, segments[2])
		return
	case len(segments) == 4 && segments[3] == "device-tags":
		api.handleDeviceTags(writer, request, segments[2])
		return
	case len(segments) == 4 && segments[3] == "devices":
		api.handleDevices(writer, request, segments[2])
		return
	case len(segments) == 4 && segments[3] == "wans":
		api.handleWANs(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "switching" && segments[4] == "switch-stacks":
		api.handleSwitchStacks(writer, request, segments[2])
		return
	case len(segments) == 6 && segments[3] == "switching" && segments[4] == "lags":
		api.handleLag(writer, request, segments[2], segments[5])
		return
	case len(segments) == 5 && segments[3] == "switching" && segments[4] == "lags":
		api.handleLags(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "switching" && segments[4] == "mc-lag-domains":
		api.handleMcLagDomains(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "dns" && segments[4] == "policies":
		api.handleDNSPolicies(writer, request, segments[2])
		return
	case len(segments) == 6 && segments[3] == "dns" && segments[4] == "policies":
		api.handleDNSPolicy(writer, request, segments[2], segments[5])
		return
	case len(segments) == 4 && segments[3] == "acl-rules":
		api.handleACLRules(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "acl-rules" && segments[4] == "ordering":
		api.handleACLRuleOrdering(writer, request, segments[2])
		return
	case len(segments) == 5 && segments[3] == "acl-rules":
		api.handleACLRule(writer, request, segments[2], segments[4])
		return
	default:
		writer.WriteHeader(http.StatusNotFound)
	}
}

func (api *mockUniFiAPI) decodeRequest(writer http.ResponseWriter, request *http.Request, target any) {
	if err := json.NewDecoder(request.Body).Decode(target); err != nil {
		writer.WriteHeader(http.StatusBadRequest)
	}
}

func (api *mockUniFiAPI) writeJSON(writer http.ResponseWriter, statusCode int, payload any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(statusCode)
	_ = json.NewEncoder(writer).Encode(payload)
}

func (api *mockUniFiAPI) writeLegacyJSON(writer http.ResponseWriter, statusCode int, payload any) {
	api.writeJSON(writer, statusCode, map[string]any{
		"meta": map[string]string{"rc": "ok"},
		"data": payload,
	})
}

func writePage[T any](writer http.ResponseWriter, request *http.Request, data []T) {
	offset, _ := strconv.Atoi(request.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = len(data)
	}
	if offset > len(data) {
		offset = len(data)
	}
	end := offset + limit
	if end > len(data) {
		end = len(data)
	}

	payload := map[string]any{
		"offset":     offset,
		"limit":      limit,
		"count":      end - offset,
		"totalCount": len(data),
		"data":       data[offset:end],
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(payload)
}

func orderedSiteSlice(input map[string]client.Site) []client.Site {
	output := make([]client.Site, 0, len(input))
	for _, site := range input {
		output = append(output, site)
	}
	sort.Slice(output, func(i, j int) bool {
		return output[i].ID < output[j].ID
	})
	return output
}
