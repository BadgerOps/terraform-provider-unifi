package provider

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func (api *mockUniFiAPI) handleNetworks(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var networks []client.Network
		for _, network := range api.networks[siteID] {
			networks = append(networks, network)
		}
		sort.Slice(networks, func(i, j int) bool {
			return networks[i].ID < networks[j].ID
		})
		writePage(writer, request, networks)
	case http.MethodPost:
		var network client.Network
		api.decodeRequest(writer, request, &network)
		network.ID = api.newID()
		if network.Default == false {
			network.Default = false
		}
		api.networks[siteID][network.ID] = network
		api.writeJSON(writer, http.StatusCreated, network)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleNetwork(writer http.ResponseWriter, request *http.Request, siteID, networkID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	if rawSite, ok := api.rawNetworks[siteID]; ok {
		if raw, exists := rawSite[networkID]; exists {
			switch request.Method {
			case http.MethodGet:
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusOK)
				_, _ = writer.Write(raw)
			case http.MethodPut:
				var payload map[string]json.RawMessage
				api.decodeRequest(writer, request, &payload)
				var existing map[string]json.RawMessage
				_ = json.Unmarshal(raw, &existing)
				idRaw, _ := json.Marshal(networkID)
				payload["id"] = idRaw
				if def, hasDefault := existing["default"]; hasDefault {
					payload["default"] = def
				}
				if meta, hasMeta := existing["metadata"]; hasMeta {
					payload["metadata"] = meta
				}
				encoded, _ := json.Marshal(payload)
				rawSite[networkID] = encoded
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusOK)
				_, _ = writer.Write(encoded)
			case http.MethodDelete:
				delete(rawSite, networkID)
				writer.WriteHeader(http.StatusOK)
			default:
				writer.WriteHeader(http.StatusMethodNotAllowed)
			}
			return
		}
	}

	network, ok := api.networks[siteID][networkID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, network)
	case http.MethodPut:
		var updated client.Network
		api.decodeRequest(writer, request, &updated)
		updated.ID = networkID
		updated.Default = network.Default
		api.networks[siteID][networkID] = updated
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.networks[siteID], networkID)
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDeviceTags(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var tags []client.DeviceTag
		for _, tag := range api.deviceTags[siteID] {
			tags = append(tags, tag)
		}
		sort.Slice(tags, func(i, j int) bool {
			return tags[i].ID < tags[j].ID
		})
		writePage(writer, request, tags)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleCountries(writer http.ResponseWriter, request *http.Request) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var countries []client.Country
		for _, country := range api.countries {
			countries = append(countries, country)
		}
		sort.Slice(countries, func(i, j int) bool {
			return countries[i].Code < countries[j].Code
		})
		writePage(writer, request, countries)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDPIApplications(writer http.ResponseWriter, request *http.Request) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var applications []client.DPIApplication
		for _, application := range api.dpiApplications {
			applications = append(applications, application)
		}
		sort.Slice(applications, func(i, j int) bool {
			return applications[i].ID < applications[j].ID
		})
		writePage(writer, request, applications)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDPIApplicationCategories(writer http.ResponseWriter, request *http.Request) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var categories []client.DPIApplicationCategory
		for _, category := range api.dpiApplicationCategories {
			categories = append(categories, category)
		}
		sort.Slice(categories, func(i, j int) bool {
			return categories[i].ID < categories[j].ID
		})
		writePage(writer, request, categories)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDevices(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var devices []client.Device
		for _, device := range api.devices[siteID] {
			devices = append(devices, device)
		}
		sort.Slice(devices, func(i, j int) bool {
			return devices[i].ID < devices[j].ID
		})
		writePage(writer, request, devices)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleWANs(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var wans []client.WAN
		for _, wan := range api.wans[siteID] {
			wans = append(wans, wan)
		}
		sort.Slice(wans, func(i, j int) bool {
			return wans[i].ID < wans[j].ID
		})
		writePage(writer, request, wans)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleSwitchStacks(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var stacks []client.SwitchStack
		for _, stack := range api.switchStacks[siteID] {
			stacks = append(stacks, stack)
		}
		sort.Slice(stacks, func(i, j int) bool {
			return stacks[i].ID < stacks[j].ID
		})
		writePage(writer, request, stacks)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleLags(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var lags []client.Lag
		for _, lag := range api.lags[siteID] {
			lags = append(lags, lag)
		}
		sort.Slice(lags, func(i, j int) bool {
			return lags[i].ID < lags[j].ID
		})
		writePage(writer, request, lags)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleLag(writer http.ResponseWriter, request *http.Request, siteID, lagID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	lag, ok := api.lags[siteID][lagID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, lag)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleMcLagDomains(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var domains []client.McLagDomain
		for _, domain := range api.mcLagDomains[siteID] {
			domains = append(domains, domain)
		}
		sort.Slice(domains, func(i, j int) bool {
			return domains[i].ID < domains[j].ID
		})
		writePage(writer, request, domains)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDNSPolicies(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var policies []client.DNSPolicy
		for _, policy := range api.dnsPolicies[siteID] {
			policies = append(policies, policy)
		}
		sort.Slice(policies, func(i, j int) bool {
			return policies[i].ID < policies[j].ID
		})
		writePage(writer, request, policies)
	case http.MethodPost:
		var policy client.DNSPolicy
		api.decodeRequest(writer, request, &policy)
		policy.ID = api.newID()
		api.dnsPolicies[siteID][policy.ID] = policy
		api.writeJSON(writer, http.StatusCreated, policy)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDNSPolicy(writer http.ResponseWriter, request *http.Request, siteID, policyID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	policy, ok := api.dnsPolicies[siteID][policyID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, policy)
	case http.MethodPut:
		var updated client.DNSPolicy
		api.decodeRequest(writer, request, &updated)
		updated.ID = policyID
		api.dnsPolicies[siteID][policyID] = updated
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.dnsPolicies[siteID], policyID)
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}
