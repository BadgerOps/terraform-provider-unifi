package provider

import (
	"net/http"
	"sort"
	"strings"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func (api *mockUniFiAPI) handleLegacyHTTP(writer http.ResponseWriter, request *http.Request) {
	segments := strings.Split(strings.Trim(strings.TrimPrefix(request.URL.Path, "/proxy/network/api"), "/"), "/")
	if len(segments) == 5 && segments[0] == "s" && (segments[2] == "get" || segments[2] == "set") && segments[3] == "setting" && segments[4] == "ips_suppression" {
		api.handleIPSSuppression(writer, request, segments)
		return
	}
	if len(segments) == 5 && segments[0] == "s" && (segments[2] == "get" || segments[2] == "set") && segments[3] == "setting" {
		api.handleSiteSetting(writer, request, segments)
		return
	}
	if len(segments) >= 4 && segments[0] == "s" && segments[2] == "rest" && segments[3] == "networkconf" && request.Method != http.MethodGet {
		api.handleNetworkconfWrites(writer, request, segments)
		return
	}
	if len(segments) >= 4 && segments[0] == "s" && ((segments[2] == "stat" || segments[2] == "rest") && segments[3] == "device" || segments[2] == "rest" && segments[3] == "networkconf") {
		api.handleLegacyDevices(writer, request, segments)
		return
	}
	if len(segments) >= 4 && segments[0] == "s" && segments[2] == "rest" && segments[3] == "portforward" {
		api.handlePortForwards(writer, request, segments)
		return
	}
	if len(segments) != 4 || segments[0] != "s" || segments[2] != "rest" || segments[3] != "user" {
		if len(segments) == 5 && segments[0] == "s" && segments[2] == "rest" && segments[3] == "user" {
			api.handleDHCPReservation(writer, request, segments[1], segments[4])
			return
		}
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	api.handleDHCPReservations(writer, request, segments[1])
}

func (api *mockUniFiAPI) handleDHCPReservations(writer http.ResponseWriter, request *http.Request, siteReference string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	if _, ok := api.siteIDByInternalReference(siteReference); !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		var reservations []client.DHCPReservation
		for _, reservation := range api.dhcpReservations[siteReference] {
			reservations = append(reservations, reservation)
		}
		sort.Slice(reservations, func(i, j int) bool {
			return reservations[i].ClientID < reservations[j].ClientID
		})
		api.writeLegacyJSON(writer, http.StatusOK, reservations)
	case http.MethodPost:
		var createRequest struct {
			MACAddress string  `json:"mac"`
			Name       *string `json:"name"`
		}
		api.decodeRequest(writer, request, &createRequest)
		clientID := api.newID()
		reservation := client.DHCPReservation{
			ClientID:   clientID,
			MACAddress: createRequest.MACAddress,
			Name:       createRequest.Name,
			Enabled:    false,
		}
		api.dhcpReservations[siteReference][clientID] = reservation
		api.writeLegacyJSON(writer, http.StatusCreated, []client.DHCPReservation{reservation})
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleDHCPReservation(writer http.ResponseWriter, request *http.Request, siteReference, clientID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	if _, ok := api.siteIDByInternalReference(siteReference); !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	reservation, ok := api.dhcpReservations[siteReference][clientID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodPut:
		var update client.DHCPReservation
		api.decodeRequest(writer, request, &update)
		if update.NetworkID != nil {
			reservation.NetworkID = update.NetworkID
		}
		if update.FixedIP != nil {
			reservation.FixedIP = update.FixedIP
		}
		reservation.Enabled = update.Enabled
		api.dhcpReservations[siteReference][clientID] = reservation
		api.writeLegacyJSON(writer, http.StatusOK, []client.DHCPReservation{})
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) siteIDByInternalReference(siteReference string) (string, bool) {
	for siteID, site := range api.sites {
		if site.InternalReference == siteReference {
			return siteID, true
		}
	}

	return "", false
}
