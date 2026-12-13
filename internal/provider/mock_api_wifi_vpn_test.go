package provider

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func (api *mockUniFiAPI) handleWifiBroadcasts(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var broadcasts []client.WifiBroadcast
		for _, broadcast := range api.wifiBroadcasts[siteID] {
			broadcasts = append(broadcasts, broadcast)
		}
		sort.Slice(broadcasts, func(i, j int) bool {
			return broadcasts[i].ID < broadcasts[j].ID
		})
		writePage(writer, request, broadcasts)
	case http.MethodPost:
		var broadcast client.WifiBroadcast
		api.decodeRequest(writer, request, &broadcast)
		broadcast.ID = api.newID()
		api.wifiBroadcasts[siteID][broadcast.ID] = broadcast
		api.writeJSON(writer, http.StatusCreated, broadcast)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleWifiBroadcast(writer http.ResponseWriter, request *http.Request, siteID, broadcastID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	if rawSite, ok := api.rawWifiBroadcasts[siteID]; ok {
		if raw, exists := rawSite[broadcastID]; exists {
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
				idRaw, _ := json.Marshal(broadcastID)
				payload["id"] = idRaw
				if meta, hasMeta := existing["metadata"]; hasMeta {
					payload["metadata"] = meta
				}
				encoded, _ := json.Marshal(payload)
				rawSite[broadcastID] = encoded
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusOK)
				_, _ = writer.Write(encoded)
			case http.MethodDelete:
				delete(rawSite, broadcastID)
				writer.WriteHeader(http.StatusOK)
			default:
				writer.WriteHeader(http.StatusMethodNotAllowed)
			}
			return
		}
	}

	broadcast, ok := api.wifiBroadcasts[siteID][broadcastID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, broadcast)
	case http.MethodPut:
		var updated client.WifiBroadcast
		api.decodeRequest(writer, request, &updated)
		updated.ID = broadcastID
		api.wifiBroadcasts[siteID][broadcastID] = updated
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.wifiBroadcasts[siteID], broadcastID)
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleRadiusProfiles(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var profiles []client.RadiusProfile
		for _, profile := range api.radiusProfiles[siteID] {
			profiles = append(profiles, profile)
		}
		sort.Slice(profiles, func(i, j int) bool {
			return profiles[i].ID < profiles[j].ID
		})
		writePage(writer, request, profiles)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleVPNServers(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var servers []client.VPNServer
		for _, server := range api.vpnServers[siteID] {
			servers = append(servers, server)
		}
		sort.Slice(servers, func(i, j int) bool {
			return servers[i].ID < servers[j].ID
		})
		writePage(writer, request, servers)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleSiteToSiteVPNTunnels(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var tunnels []client.SiteToSiteVPNTunnel
		for _, tunnel := range api.siteToSiteVPNTunnels[siteID] {
			tunnels = append(tunnels, tunnel)
		}
		sort.Slice(tunnels, func(i, j int) bool {
			return tunnels[i].ID < tunnels[j].ID
		})
		writePage(writer, request, tunnels)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}
