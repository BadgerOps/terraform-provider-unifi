package provider

import (
	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func (api *mockUniFiAPI) seedFixtures() {
	api.siteID = api.newID()
	api.sites[api.siteID] = client.Site{
		ID:                api.siteID,
		Name:              "Default",
		InternalReference: "default",
	}
	api.networks[api.siteID] = make(map[string]client.Network)
	api.wifiBroadcasts[api.siteID] = make(map[string]client.WifiBroadcast)
	api.firewallZones[api.siteID] = make(map[string]client.FirewallZone)
	api.firewallPolicies[api.siteID] = make(map[string]client.FirewallPolicy)
	api.firewallPolicyOrderings[api.siteID] = make(map[string]client.FirewallPolicyOrdering)
	api.trafficMatchingLists[api.siteID] = make(map[string]client.TrafficMatchingList)
	api.radiusProfiles[api.siteID] = make(map[string]client.RadiusProfile)
	api.deviceTags[api.siteID] = make(map[string]client.DeviceTag)
	api.vpnServers[api.siteID] = make(map[string]client.VPNServer)
	api.siteToSiteVPNTunnels[api.siteID] = make(map[string]client.SiteToSiteVPNTunnel)
	api.devices[api.siteID] = make(map[string]client.Device)
	api.dnsPolicies[api.siteID] = make(map[string]client.DNSPolicy)
	api.aclRules[api.siteID] = make(map[string]client.ACLRule)
	api.wans[api.siteID] = make(map[string]client.WAN)
	api.switchStacks[api.siteID] = make(map[string]client.SwitchStack)
	api.mcLagDomains[api.siteID] = make(map[string]client.McLagDomain)
	api.lags[api.siteID] = make(map[string]client.Lag)
	api.dhcpReservations["default"] = make(map[string]client.DHCPReservation)

	existingNetwork := client.Network{
		ID:                    api.newID(),
		Management:            "GATEWAY",
		Name:                  "existing-network",
		Enabled:               true,
		VLANID:                200,
		Default:               false,
		IsolationEnabled:      boolPtr(false),
		CellularBackupEnabled: boolPtr(false),
		InternetAccessEnabled: boolPtr(true),
		MDNSForwardingEnabled: boolPtr(false),
		IPv4Configuration: &client.IPv4Configuration{
			AutoScaleEnabled: false,
			HostIPAddress:    "10.200.0.1",
			PrefixLength:     24,
		},
	}
	api.existingNetworkID = existingNetwork.ID
	api.networks[api.siteID][existingNetwork.ID] = existingNetwork

	existingZone := client.FirewallZone{
		ID:         api.newID(),
		Name:       "existing-zone",
		NetworkIDs: []string{existingNetwork.ID},
	}
	api.existingZoneID = existingZone.ID
	api.firewallZones[api.siteID][existingZone.ID] = existingZone

	existingFirewallPolicy := client.FirewallPolicy{
		ID:          api.newID(),
		Enabled:     true,
		Name:        "existing-policy",
		Description: stringPtr("existing firewall policy"),
		Action: &client.FirewallPolicyAction{
			Type:               "ALLOW",
			AllowReturnTraffic: boolPtr(true),
		},
		Source: &client.FirewallPolicyEndpoint{
			ZoneID: existingZone.ID,
			TrafficFilter: &client.FirewallPolicyTrafficFilter{
				Type: "NETWORK",
				NetworkFilter: &client.FirewallPolicyNetworkFilter{
					NetworkIDs:    []string{existingNetwork.ID},
					MatchOpposite: false,
				},
			},
		},
		Destination: &client.FirewallPolicyEndpoint{
			ZoneID: existingZone.ID,
			TrafficFilter: &client.FirewallPolicyTrafficFilter{
				Type: "PORT",
				PortFilter: &client.FirewallPolicyPortFilter{
					Type:          "PORTS",
					MatchOpposite: false,
					Items: []client.PortMatch{
						portNumberMatch(443),
					},
				},
			},
		},
		IPProtocolScope: &client.FirewallPolicyIPProtocolScope{
			IPVersion: "IPV4",
			ProtocolFilter: &client.FirewallPolicyProtocolFilter{
				Type:          "NAMED_PROTOCOL",
				Protocol:      &client.FirewallPolicyNamedProtocol{Name: "tcp"},
				MatchOpposite: boolPtr(false),
			},
		},
		ConnectionStateFilter: []string{"NEW", "ESTABLISHED"},
		LoggingEnabled:        true,
		Index:                 0,
	}
	api.existingFirewallPolicyID = existingFirewallPolicy.ID
	api.firewallPolicies[api.siteID][existingFirewallPolicy.ID] = existingFirewallPolicy
	api.firewallPolicyOrderings[api.siteID][firewallPolicyOrderingKey(existingZone.ID, existingZone.ID)] = client.FirewallPolicyOrdering{
		OrderedFirewallPolicyIDs: client.FirewallPolicyOrderedIDs{
			BeforeSystemDefined: []string{existingFirewallPolicy.ID},
		},
	}
	api.reindexFirewallPolicies(api.siteID, existingZone.ID, existingZone.ID)

	existingTrafficMatchingList := client.TrafficMatchingList{
		ID:   api.newID(),
		Type: "PORTS",
		Name: "existing-web-ports",
		Items: []client.TrafficMatchingItem{
			portNumberTrafficMatch(80),
			portRangeTrafficMatch(443, 444),
		},
	}
	api.existingTrafficMatchingListID = existingTrafficMatchingList.ID
	api.trafficMatchingLists[api.siteID][existingTrafficMatchingList.ID] = existingTrafficMatchingList

	existingDNSPolicy := client.DNSPolicy{
		ID:       api.newID(),
		Type:     "TXT_RECORD",
		Enabled:  true,
		Domain:   stringPtr("existing.example.internal"),
		Text:     stringPtr("existing"),
		Metadata: map[string]any{"origin": "user"},
	}
	api.existingDNSPolicyID = existingDNSPolicy.ID
	api.dnsPolicies[api.siteID][existingDNSPolicy.ID] = existingDNSPolicy

	existingDHCPReservation := client.DHCPReservation{
		ClientID:                  api.newID(),
		MACAddress:                "aa:bb:cc:dd:ee:10",
		Enabled:                   false,
		Hostname:                  stringPtr("printer"),
		Name:                      stringPtr("office-printer"),
		LastIP:                    stringPtr("10.170.0.40"),
		LastConnectionNetworkName: stringPtr("mgmt"),
	}
	api.existingDHCPReservationMAC = existingDHCPReservation.MACAddress
	api.dhcpReservations["default"][existingDHCPReservation.ClientID] = existingDHCPReservation

	existingACLRule := client.ACLRule{
		ID:      api.newID(),
		Type:    "IPV4",
		Enabled: true,
		Name:    "existing-acl",
		Action:  "BLOCK",
		EnforcingDeviceFilter: &client.ACLRuleDeviceFilter{
			Type:      "DEVICES",
			DeviceIDs: []string{api.newID()},
		},
		ProtocolFilter: []string{"TCP"},
		SourceFilter: &client.ACLRuleEndpointFilter{
			Type:                 "IP_ADDRESSES_OR_SUBNETS",
			IPAddressesOrSubnets: []string{"10.0.0.0/8"},
			PortFilter:           []int64{443},
		},
		Index: 0,
	}
	api.existingACLRuleID = existingACLRule.ID
	api.aclRules[api.siteID][existingACLRule.ID] = existingACLRule
	api.aclRuleOrderings[api.siteID] = client.ACLRuleOrdering{
		OrderedACLRuleIDs: []string{existingACLRule.ID},
	}
	api.reindexACLRules(api.siteID)

	existingRadiusProfile := client.RadiusProfile{
		ID:   api.newID(),
		Name: "existing-radius",
	}
	api.existingRadiusProfileID = existingRadiusProfile.ID
	api.radiusProfiles[api.siteID][existingRadiusProfile.ID] = existingRadiusProfile

	existingDeviceTag := client.DeviceTag{
		ID:        api.newID(),
		Name:      "existing-tag",
		DeviceIDs: []string{api.newID()},
	}
	api.existingDeviceTagID = existingDeviceTag.ID
	api.deviceTags[api.siteID][existingDeviceTag.ID] = existingDeviceTag

	existingWifiBroadcast := client.WifiBroadcast{
		ID:      api.newID(),
		Type:    "STANDARD",
		Name:    "existing-wifi",
		Enabled: true,
		Network: &client.WifiNetworkReference{
			Type:      "SPECIFIC",
			NetworkID: existingNetwork.ID,
		},
		SecurityConfiguration: &client.WifiSecurityConfiguration{
			Type:       "OPEN",
			Encryption: stringPtr("ENHANCED_OPEN"),
		},
		ClientIsolationEnabled:              false,
		HideName:                            false,
		UAPSDEnabled:                        true,
		MulticastToUnicastConversionEnabled: false,
		BroadcastingFrequenciesGHz:          []float64{2.4, 5},
		AdvertiseDeviceName:                 boolPtr(false),
		ARPProxyEnabled:                     boolPtr(false),
		BandSteeringEnabled:                 boolPtr(true),
		BSSTransitionEnabled:                boolPtr(true),
		DNSAssistanceConfiguration: &client.WifiDNSAssistanceConfiguration{
			Mode: "AUTO",
		},
		BroadcastingDeviceFilter: &client.WifiBroadcastingDeviceFilter{
			Type:         "DEVICE_TAGS",
			DeviceTagIDs: []string{existingDeviceTag.ID},
		},
	}
	api.existingWifiBroadcastID = existingWifiBroadcast.ID
	api.wifiBroadcasts[api.siteID][existingWifiBroadcast.ID] = existingWifiBroadcast

	existingVPNServer := client.VPNServer{
		ID:       api.newID(),
		Enabled:  true,
		Name:     "existing-vpn-server",
		Type:     "OPENVPN",
		Metadata: client.ReferenceMetadata{Origin: "user"},
	}
	api.existingVPNServerID = existingVPNServer.ID
	api.vpnServers[api.siteID][existingVPNServer.ID] = existingVPNServer

	existingSiteToSiteTunnel := client.SiteToSiteVPNTunnel{
		ID:       api.newID(),
		Name:     "existing-site-to-site",
		Type:     "SITE_TO_SITE",
		Metadata: client.ReferenceMetadata{Origin: "user"},
	}
	api.existingSiteToSiteTunnelID = existingSiteToSiteTunnel.ID
	api.siteToSiteVPNTunnels[api.siteID][existingSiteToSiteTunnel.ID] = existingSiteToSiteTunnel

	existingDPIApplication := client.DPIApplication{
		ID:   720973,
		Name: "Zoom",
	}
	api.existingDPIApplicationID = existingDPIApplication.ID
	api.dpiApplications[existingDPIApplication.ID] = existingDPIApplication

	existingDPICategory := client.DPIApplicationCategory{
		ID:   5,
		Name: "Business tools",
	}
	api.existingDPICategoryID = existingDPICategory.ID
	api.dpiApplicationCategories[existingDPICategory.ID] = existingDPICategory

	existingCountry := client.Country{
		Code: "US",
		Name: "United States",
	}
	api.existingCountryCode = existingCountry.Code
	api.countries[existingCountry.Code] = existingCountry

	existingSwitchDevice := client.Device{
		ID:                api.newID(),
		Name:              "core-switch-a",
		Model:             "USW-Pro-24",
		MacAddress:        "AA:BB:CC:DD:EE:01",
		IPAddress:         "10.0.0.10",
		State:             "ONLINE",
		Supported:         true,
		FirmwareUpdatable: false,
		FirmwareVersion:   stringPtr("7.1.26"),
		Features:          []string{"switching"},
		Interfaces:        []string{"ports"},
	}
	api.existingSwitchDeviceID = existingSwitchDevice.ID
	api.existingAdoptedDeviceMAC = existingSwitchDevice.MacAddress
	api.devices[api.siteID][existingSwitchDevice.ID] = existingSwitchDevice

	existingWAN := client.WAN{
		ID:   api.newID(),
		Name: "Internet 1",
	}
	api.existingWANID = existingWAN.ID
	api.wans[api.siteID][existingWAN.ID] = existingWAN

	switchMemberA := api.newID()
	switchMemberB := api.newID()
	existingSwitchStackLag := client.Lag{
		ID:   api.newID(),
		Type: "SWITCH_STACK",
		Members: []client.LagMember{
			{DeviceID: switchMemberA, PortIdxs: []int64{1, 2}},
			{DeviceID: switchMemberB, PortIdxs: []int64{1, 2}},
		},
	}
	existingSwitchStackID := api.newID()
	existingSwitchStackLag.SwitchStackID = stringPtr(existingSwitchStackID)
	existingSwitchStack := client.SwitchStack{
		ID:   existingSwitchStackID,
		Name: "core-stack",
		Members: []client.SwitchStackMember{
			{DeviceID: switchMemberA},
			{DeviceID: switchMemberB},
		},
		Lags: []client.SwitchStackLag{
			{ID: existingSwitchStackLag.ID, Members: existingSwitchStackLag.Members},
		},
	}
	api.existingSwitchStackID = existingSwitchStack.ID
	api.existingSwitchStackLagID = existingSwitchStackLag.ID
	api.switchStacks[api.siteID][existingSwitchStack.ID] = existingSwitchStack
	api.lags[api.siteID][existingSwitchStackLag.ID] = existingSwitchStackLag

	// UniFi Network 10.6+ reports stack members as units keyed by MAC address
	// and identifies switch stack LAG members by unit MAC address.
	unitSwitchDevice := client.Device{
		ID:         api.newID(),
		Name:       "edge-switch-b",
		Model:      "USW-Pro-24",
		MacAddress: "AA:BB:CC:DD:EE:02",
		IPAddress:  "10.0.0.11",
		State:      "ONLINE",
		Supported:  true,
		Features:   []string{"switching"},
		Interfaces: []string{"ports"},
	}
	api.devices[api.siteID][unitSwitchDevice.ID] = unitSwitchDevice

	unitSwitchStackID := api.newID()
	unitSwitchStackLag := client.Lag{
		ID:            api.newID(),
		Type:          "SWITCH_STACK",
		SwitchStackID: stringPtr(unitSwitchStackID),
		Members: []client.LagMember{
			{UnitMacAddress: "aa:bb:cc:dd:ee:01", UnitID: int64Ptr(1), PortIdxs: []int64{3, 4}},
			{UnitMacAddress: "aa:bb:cc:dd:ee:02", UnitID: int64Ptr(2), PortIdxs: []int64{3, 4}},
		},
	}
	unitSwitchStack := client.SwitchStack{
		ID:       unitSwitchStackID,
		Name:     "edge-stack",
		DeviceID: stringPtr(existingSwitchDevice.ID),
		Units: []client.SwitchStackUnit{
			{ID: 1, MacAddress: "aa:bb:cc:dd:ee:01", Role: stringPtr("ACTIVE_CONTROLLER")},
			{ID: 2, MacAddress: "aa:bb:cc:dd:ee:02", Role: stringPtr("MEMBER")},
		},
		Lags: []client.SwitchStackLag{
			{ID: unitSwitchStackLag.ID, Members: unitSwitchStackLag.Members},
		},
	}
	api.unitSwitchStackID = unitSwitchStack.ID
	api.unitSwitchStackLagID = unitSwitchStackLag.ID
	api.switchStacks[api.siteID][unitSwitchStack.ID] = unitSwitchStack
	api.lags[api.siteID][unitSwitchStackLag.ID] = unitSwitchStackLag

	mcPeerTop := api.newID()
	mcPeerBottom := api.newID()
	existingMcLag := client.Lag{
		ID:   api.newID(),
		Type: "MULTI_CHASSIS",
		Members: []client.LagMember{
			{DeviceID: mcPeerTop, PortIdxs: []int64{5}},
			{DeviceID: mcPeerBottom, PortIdxs: []int64{5}},
		},
	}
	existingMcLagDomainID := api.newID()
	existingMcLag.McLagDomainID = stringPtr(existingMcLagDomainID)
	existingMcLagDomain := client.McLagDomain{
		ID:   existingMcLagDomainID,
		Name: "leaf-domain",
		Peers: []client.McLagPeer{
			{Role: "TOP", DeviceID: mcPeerTop, LinkPortIdxs: []int64{49, 50}},
			{Role: "BOTTOM", DeviceID: mcPeerBottom, LinkPortIdxs: []int64{49, 50}},
		},
		Lags: []client.McLagLocalLag{
			{ID: existingMcLag.ID, Members: existingMcLag.Members},
		},
	}
	api.existingMcLagDomainID = existingMcLagDomain.ID
	api.existingMcLagID = existingMcLag.ID
	api.mcLagDomains[api.siteID][existingMcLagDomain.ID] = existingMcLagDomain
	api.lags[api.siteID][existingMcLag.ID] = existingMcLag
}
