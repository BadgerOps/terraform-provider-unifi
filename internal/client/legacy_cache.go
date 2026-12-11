package client

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"sync"
)

// legacyCache keeps the legacy reads that every device and setting resource
// repeats: the site reference, the site's device list and its network ID map.
// A client lives for one provider instance, which Terraform starts per command,
// so the cache never outlives a plan or an apply. Writes never read from it:
// a read-modify-write always fetches the current document, and each write
// clears what it may have changed.
type legacyCache struct {
	mu       sync.Mutex
	siteRefs map[string]string            // integration site ID -> legacy site name
	devices  map[string]json.RawMessage   // legacy site name -> stat/device data
	networks map[string]map[string]string // integration site ID -> integration -> legacy network ID
	// Bumped by every forget, so a read that started before a write can't put
	// its stale result back into the cache afterwards.
	deviceGeneration  map[string]uint64
	networkGeneration map[string]uint64
}

func newLegacyCache() *legacyCache {
	return &legacyCache{
		siteRefs: map[string]string{},
		devices:  map[string]json.RawMessage{},
		networks: map[string]map[string]string{},

		deviceGeneration:  map[string]uint64{},
		networkGeneration: map[string]uint64{},
	}
}

func (c *Client) resolveLegacySiteReference(ctx context.Context, siteID string) (string, error) {
	c.cache.mu.Lock()
	reference, ok := c.cache.siteRefs[siteID]
	c.cache.mu.Unlock()
	if ok {
		return reference, nil
	}

	sites, err := c.ListSites(ctx)
	if err != nil {
		return "", err
	}
	c.cache.mu.Lock()
	defer c.cache.mu.Unlock()
	for _, site := range sites {
		c.cache.siteRefs[site.ID] = site.InternalReference
	}
	if reference, ok := c.cache.siteRefs[siteID]; ok {
		return reference, nil
	}
	return "", fmt.Errorf("site %s not found", siteID)
}

// legacyDevices returns the site's stat/device data, decoded by the caller
// into whatever fields it needs. fresh skips the cache, for writes.
func (c *Client) legacyDevices(ctx context.Context, site string, fresh bool) (json.RawMessage, error) {
	c.cache.mu.Lock()
	data, ok := c.cache.devices[site]
	generation := c.cache.deviceGeneration[site]
	c.cache.mu.Unlock()
	if ok && !fresh {
		return data, nil
	}
	var response legacyResponse[json.RawMessage]
	if err := c.doLegacyRequest(ctx, http.MethodGet, []string{"s", site, "stat", "device"}, nil, &response); err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	c.cache.mu.Lock()
	if c.cache.deviceGeneration[site] == generation {
		c.cache.devices[site] = response.Data
	}
	c.cache.mu.Unlock()
	return response.Data, nil
}

func (c *Client) forgetLegacyDevices(site string) {
	c.cache.mu.Lock()
	delete(c.cache.devices, site)
	c.cache.deviceGeneration[site]++
	c.cache.mu.Unlock()
}

// cachedLegacyNetworkIDs returns a copy of the cached map, or the generation
// to pass to storeLegacyNetworkIDs after fetching it.
func (c *Client) cachedLegacyNetworkIDs(siteID string) (map[string]string, uint64, bool) {
	c.cache.mu.Lock()
	defer c.cache.mu.Unlock()
	ids, ok := c.cache.networks[siteID]
	if !ok {
		return nil, c.cache.networkGeneration[siteID], false
	}
	return maps.Clone(ids), 0, true
}

func (c *Client) storeLegacyNetworkIDs(siteID string, generation uint64, ids map[string]string) {
	c.cache.mu.Lock()
	if c.cache.networkGeneration[siteID] == generation {
		c.cache.networks[siteID] = maps.Clone(ids)
	}
	c.cache.mu.Unlock()
}

// forgetLegacyNetworks runs after every network write: a network created in
// the same apply must be found by the port overrides that reference it.
func (c *Client) forgetLegacyNetworks(siteID string) {
	c.cache.mu.Lock()
	delete(c.cache.networks, siteID)
	c.cache.networkGeneration[siteID]++
	c.cache.mu.Unlock()
}
