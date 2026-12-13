package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestFixedIPHolder(t *testing.T) {
	inUse := &Error{StatusCode: 400, Code: "error", Message: "api.err.FixedIpAlreadyUsedByClient", Body: `{"meta":{"rc":"error","mac":"02:00:00:00:00:0a","msg":"api.err.FixedIpAlreadyUsedByClient"},"data":[]}`}
	for _, tc := range []struct {
		name       string
		err        error
		wantHolder string
		wantOK     bool
	}{
		{"names the client from meta.mac, also when wrapped", fmt.Errorf("put: %w", inUse), "02:00:00:00:00:0a", true},
		{"no mac in the body", &Error{StatusCode: 400, Message: "api.err.FixedIpAlreadyUsedByClient", Body: `{"meta":{"rc":"error"}}`}, "another client", true},
		{"another controller error", &Error{StatusCode: 400, Message: "api.err.InvalidFixedIP"}, "", false},
		{"not an API error", errors.New("connection refused"), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holder, ok := fixedIPHolder(tc.err)
			if holder != tc.wantHolder || ok != tc.wantOK {
				t.Fatalf("fixedIPHolder = %q, %v; want %q, %v", holder, ok, tc.wantHolder, tc.wantOK)
			}
		})
	}
}

func TestDHCPReservationHelpers(t *testing.T) {
	t.Parallel()

	t.Run("ipv4Prefix", func(t *testing.T) {
		t.Parallel()
		if _, ok := ipv4Prefix(nil); ok {
			t.Fatal("expected nil config to return ok=false")
		}
		if _, ok := ipv4Prefix(&IPv4Configuration{HostIPAddress: "not-an-ip", PrefixLength: 24}); ok {
			t.Fatal("expected invalid IP to return ok=false")
		}
		prefix, ok := ipv4Prefix(&IPv4Configuration{HostIPAddress: " 192.0.2.1 ", PrefixLength: 24})
		if !ok || prefix.String() != "192.0.2.0/24" {
			t.Fatalf("ipv4Prefix() = %v, %v; want 192.0.2.0/24, true", prefix, ok)
		}
	})

	t.Run("nonEmptyString", func(t *testing.T) {
		t.Parallel()
		if got := nonEmptyString("   "); got != nil {
			t.Fatalf("nonEmptyString(blank) = %v, want nil", *got)
		}
		got := nonEmptyString("  Core Switch  ")
		if got == nil || *got != "Core Switch" {
			t.Fatalf("nonEmptyString() = %v, want %q", got, "Core Switch")
		}
	})
}

func TestUpsertAndDeleteDHCPReservation(t *testing.T) {
	t.Parallel()

	const (
		macExisting = "02:00:00:00:00:11"
		macAdopted  = "02:00:00:00:00:22"
		macUnknown  = "02:00:00:00:00:99"
	)

	t.Run("existing client update resolves network by IPv4 prefix", func(t *testing.T) {
		t.Parallel()
		var (
			mu         sync.Mutex
			storedIP   = "192.0.2.5"
			storedNet  = "old-net"
			storedEn   = false
			putPayload dhcpReservationUpdateRequest
		)

		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()

			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{
						{"_id": "client-1", "mac": macExisting, "network_id": storedNet, "fixed_ip": storedIP, "use_fixedip": storedEn},
					},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 2,
					"data": []map[string]any{
						{"id": testResourceID, "name": "NoIPv4"},
						{"id": testResourceID2, "name": "Corp"},
					},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID:
				writeJSON(t, w, http.StatusOK, Network{ID: testResourceID, Name: "NoIPv4"})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID2:
				writeJSON(t, w, http.StatusOK, Network{
					ID:                testResourceID2,
					Name:              "Corp",
					IPv4Configuration: &IPv4Configuration{HostIPAddress: "192.0.2.1", PrefixLength: 24},
				})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/user/client-1":
				if err := json.NewDecoder(r.Body).Decode(&putPayload); err != nil {
					t.Errorf("decode put payload: %v", err)
				}
				if putPayload.FixedIP != nil {
					storedIP = *putPayload.FixedIP
				}
				if putPayload.NetworkID != nil {
					storedNet = *putPayload.NetworkID
				}
				storedEn = putPayload.Enabled
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		got, err := c.UpsertDHCPReservation(context.Background(), testSiteID, macExisting, " 192.0.2.42 ", true)
		if err != nil {
			t.Fatalf("UpsertDHCPReservation() error = %v", err)
		}
		if got.FixedIP == nil || *got.FixedIP != "192.0.2.42" || !got.Enabled {
			t.Fatalf("UpsertDHCPReservation() = %#v", got)
		}
		if putPayload.NetworkID == nil || *putPayload.NetworkID != testResourceID2 {
			t.Fatalf("PUT network_id = %v, want %s", putPayload.NetworkID, testResourceID2)
		}
	})

	t.Run("existing client falls back to existing network when no prefix matches", func(t *testing.T) {
		t.Parallel()
		var putPayload dhcpReservationUpdateRequest
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{
						{"_id": "client-1", "mac": macExisting, "network_id": "kept-net", "fixed_ip": "198.51.100.10", "use_fixedip": true},
					},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 0, "data": []any{}})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/user/client-1":
				if err := json.NewDecoder(r.Body).Decode(&putPayload); err != nil {
					t.Errorf("decode put payload: %v", err)
				}
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		if _, err := c.UpsertDHCPReservation(context.Background(), testSiteID, macExisting, "198.51.100.10", true); err != nil {
			t.Fatalf("UpsertDHCPReservation() error = %v", err)
		}
		if putPayload.NetworkID == nil || *putPayload.NetworkID != "kept-net" {
			t.Fatalf("PUT network_id = %v, want kept-net", putPayload.NetworkID)
		}
	})

	t.Run("missing client is bootstrapped from adopted device", func(t *testing.T) {
		t.Parallel()
		var (
			mu          sync.Mutex
			created     bool
			createBody  dhcpReservationCreateRequest
			updatedOnce bool
		)
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()

			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				data := []map[string]any{}
				if created {
					data = append(data, map[string]any{
						"_id":         "bootstrapped-1",
						"mac":         macAdopted,
						"fixed_ip":    "192.0.2.50",
						"use_fixedip": updatedOnce,
					})
				}
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": data})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/devices":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data": []map[string]any{
						{"id": testResourceID, "name": "  Office AP  ", "macAddress": strings.ToUpper(macAdopted)},
					},
				})
			case r.Method == http.MethodPost && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				if err := json.NewDecoder(r.Body).Decode(&createBody); err != nil {
					t.Errorf("decode create body: %v", err)
				}
				created = true
				writeJSON(t, w, http.StatusCreated, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 0, "data": []any{}})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/user/bootstrapped-1":
				updatedOnce = true
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		got, err := c.UpsertDHCPReservation(context.Background(), testSiteID, macAdopted, "192.0.2.50", true)
		if err != nil {
			t.Fatalf("UpsertDHCPReservation(adopted) error = %v", err)
		}
		if got.ClientID != "bootstrapped-1" || !got.Enabled {
			t.Fatalf("UpsertDHCPReservation(adopted) = %#v", got)
		}
		if createBody.MACAddress != macAdopted || createBody.Name == nil || *createBody.Name != "Office AP" {
			t.Fatalf("POST create body = %#v", createBody)
		}
	})

	t.Run("missing client without adopted device returns MissingClientError", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/devices":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 0, "data": []any{}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		_, err := c.UpsertDHCPReservation(context.Background(), testSiteID, macUnknown, "192.0.2.60", true)
		if !IsMissingClient(err) {
			t.Fatalf("error = %v, want MissingClientError", err)
		}
	})

	t.Run("fixedIPHolder conflict wraps holder MAC", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{{"_id": "client-1", "mac": macExisting}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks":
				writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 0, "data": []any{}})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/user/client-1":
				writeJSON(t, w, http.StatusBadRequest, map[string]any{
					"meta": map[string]any{
						"rc":  "error",
						"msg": "api.err.FixedIpAlreadyUsedByClient",
						"mac": "02:00:00:00:00:fe",
					},
					"data": []any{},
				})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		_, err := c.UpsertDHCPReservation(context.Background(), testSiteID, macExisting, "192.0.2.77", true)
		if err == nil || !strings.Contains(err.Error(), "02:00:00:00:00:fe") || !strings.Contains(err.Error(), "192.0.2.77") {
			t.Fatalf("error = %v, want wrapped conflict naming holder MAC", err)
		}
	})

	t.Run("invalid fixed IP returns error", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{{"_id": "client-1", "mac": macExisting}},
				})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		if _, err := c.UpsertDHCPReservation(context.Background(), testSiteID, macExisting, "not-an-ip", true); err == nil {
			t.Fatal("UpsertDHCPReservation(invalid IP) error = nil, want error")
		}
	})

	t.Run("DeleteDHCPReservation disables existing client and is idempotent when missing", func(t *testing.T) {
		t.Parallel()
		var putPayload dhcpReservationUpdateRequest
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{
						{"_id": "client-1", "mac": macExisting, "fixed_ip": "192.0.2.42", "use_fixedip": true},
					},
				})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/user/client-1":
				if err := json.NewDecoder(r.Body).Decode(&putPayload); err != nil {
					t.Errorf("decode put payload: %v", err)
				}
				writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
			default:
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
			}
		})

		if err := c.DeleteDHCPReservation(context.Background(), testSiteID, macExisting); err != nil {
			t.Fatalf("DeleteDHCPReservation(existing) error = %v", err)
		}
		if putPayload.ClientID != "client-1" || putPayload.Enabled {
			t.Fatalf("DELETE PUT payload = %#v, want enabled=false", putPayload)
		}

		// Idempotent delete for a client that does not exist.
		if err := c.DeleteDHCPReservation(context.Background(), testSiteID, macUnknown); err != nil {
			t.Fatalf("DeleteDHCPReservation(missing) error = %v, want nil", err)
		}
	})

	t.Run("DeleteDHCPReservation propagates PUT error", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"totalCount": 1,
					"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
				})
			case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
				writeJSON(t, w, http.StatusOK, map[string]any{
					"meta": map[string]any{"rc": "ok"},
					"data": []map[string]any{{"_id": "client-1", "mac": macExisting}},
				})
			case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/user/client-1":
				writeJSON(t, w, http.StatusInternalServerError, map[string]any{"meta": map[string]any{"rc": "error", "msg": "fail"}})
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		})

		if err := c.DeleteDHCPReservation(context.Background(), testSiteID, macExisting); err == nil {
			t.Fatal("DeleteDHCPReservation(500) error = nil, want error")
		}
	})
}

func TestUpsertDHCPReservationCachesNetworkPrefixesAcrossConcurrentCalls(t *testing.T) {
	t.Parallel()

	var (
		mu             sync.Mutex
		listSitesHits  int
		listNetHits    int
		getNetHits     = map[string]int{}
		storedByClient = map[string]dhcpReservationUpdateRequest{}
	)

	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites":
			listSitesHits++
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data":       []map[string]any{{"id": testSiteID, "internalReference": "default", "name": "Default"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/user":
			writeJSON(t, w, http.StatusOK, map[string]any{
				"meta": map[string]any{"rc": "ok"},
				"data": []map[string]any{
					{"_id": "client-1", "mac": "02:00:00:00:00:01", "fixed_ip": "192.0.2.10", "use_fixedip": true},
					{"_id": "client-2", "mac": "02:00:00:00:00:02", "fixed_ip": "192.0.2.11", "use_fixedip": true},
					{"_id": "client-3", "mac": "02:00:00:00:00:03", "fixed_ip": "198.51.100.12", "use_fixedip": true},
					{"_id": "client-4", "mac": "02:00:00:00:00:04", "fixed_ip": "198.51.100.13", "use_fixedip": true},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks":
			listNetHits++
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 2,
				"data": []map[string]any{
					{"id": testResourceID, "name": "Corp"},
					{"id": testResourceID2, "name": "IoT"},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID:
			getNetHits[testResourceID]++
			writeJSON(t, w, http.StatusOK, Network{
				ID:                testResourceID,
				Name:              "Corp",
				IPv4Configuration: &IPv4Configuration{HostIPAddress: "192.0.2.1", PrefixLength: 24},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID2:
			getNetHits[testResourceID2]++
			writeJSON(t, w, http.StatusOK, Network{
				ID:                testResourceID2,
				Name:              "IoT",
				IPv4Configuration: &IPv4Configuration{HostIPAddress: "198.51.100.1", PrefixLength: 24},
			})
		case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/proxy/network/api/s/default/rest/user/"):
			var payload dhcpReservationUpdateRequest
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Errorf("decode put payload: %v", err)
			}
			storedByClient[payload.ClientID] = payload
			writeJSON(t, w, http.StatusOK, map[string]any{"meta": map[string]any{"rc": "ok"}, "data": []any{}})
		case r.Method == http.MethodDelete && r.URL.Path == "/integration/v1/sites/"+testSiteID+"/networks/"+testResourceID2:
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})

	type job struct {
		clientID string
		mac      string
		ip       string
		wantNet  string
	}
	jobs := []job{
		{clientID: "client-1", mac: "02:00:00:00:00:01", ip: "192.0.2.10", wantNet: testResourceID},
		{clientID: "client-2", mac: "02:00:00:00:00:02", ip: "192.0.2.11", wantNet: testResourceID},
		{clientID: "client-3", mac: "02:00:00:00:00:03", ip: "198.51.100.12", wantNet: testResourceID2},
		{clientID: "client-4", mac: "02:00:00:00:00:04", ip: "198.51.100.13", wantNet: testResourceID2},
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(jobs))
	for _, j := range jobs {
		j := j
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.UpsertDHCPReservation(context.Background(), testSiteID, j.mac, j.ip, true); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("UpsertDHCPReservation() error = %v", err)
	}

	mu.Lock()
	if listSitesHits != 1 {
		t.Fatalf("ListSites called %d times, want 1", listSitesHits)
	}
	if listNetHits != 1 {
		t.Fatalf("ListNetworks called %d times, want 1", listNetHits)
	}
	if getNetHits[testResourceID] != 1 || getNetHits[testResourceID2] != 1 {
		t.Fatalf("GetNetwork hits = %v, want 1 per network", getNetHits)
	}
	for _, j := range jobs {
		got := storedByClient[j.clientID]
		if got.NetworkID == nil || *got.NetworkID != j.wantNet {
			t.Fatalf("client %s PUT network_id = %v, want %s", j.clientID, got.NetworkID, j.wantNet)
		}
	}
	mu.Unlock()

	// Deleting a network invalidates the prefix cache so the next reservation refreshes it.
	if err := c.DeleteNetwork(context.Background(), testSiteID, testResourceID2); err != nil {
		t.Fatalf("DeleteNetwork() error = %v", err)
	}
	if _, err := c.UpsertDHCPReservation(context.Background(), testSiteID, "02:00:00:00:00:01", "192.0.2.10", true); err != nil {
		t.Fatalf("UpsertDHCPReservation() after DeleteNetwork error = %v", err)
	}

	mu.Lock()
	if listNetHits != 2 {
		t.Fatalf("ListNetworks called %d times after invalidation, want 2", listNetHits)
	}
	mu.Unlock()
}
