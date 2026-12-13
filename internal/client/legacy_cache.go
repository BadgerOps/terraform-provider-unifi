package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"sync"
)

type siteLookupCall struct {
	done chan struct{}
	err  error
}

type networkPrefixEntry struct {
	networkID string
	prefix    netip.Prefix
}

type networkPrefixLookupCall struct {
	done    chan struct{}
	entries []networkPrefixEntry
	err     error
}

// legacyCache keeps the legacy reads that every device and setting resource
// repeats: the site reference, the site's device list, its network ID map, and
// its network IPv4 CIDR prefixes. A client lives for one provider instance,
// which Terraform starts per command, so the cache never outlives a plan or an
// apply. Writes never read from it: a read-modify-write always fetches the
// current document, and each write clears what it may have changed.
type legacyCache struct {
	mu              sync.Mutex
	siteRefs        map[string]string               // integration site ID -> legacy site name
	siteLookup      *siteLookupCall                 // in-flight ListSites call
	devices         map[string]json.RawMessage      // legacy site name -> stat/device data
	networks        map[string]map[string]string    // integration site ID -> integration -> legacy network ID
	networkPrefixes map[string][]networkPrefixEntry // integration site ID -> IPv4 CIDR prefixes
	prefixLookups   map[string]*networkPrefixLookupCall
	// Bumped by every forget, so a read that started before a write can't put
	// its stale result back into the cache afterwards.
	deviceGeneration        map[string]uint64
	networkGeneration       map[string]uint64
	networkPrefixGeneration map[string]uint64
}

func newLegacyCache() *legacyCache {
	return &legacyCache{
		siteRefs:        map[string]string{},
		devices:         map[string]json.RawMessage{},
		networks:        map[string]map[string]string{},
		networkPrefixes: map[string][]networkPrefixEntry{},
		prefixLookups:   map[string]*networkPrefixLookupCall{},

		deviceGeneration:        map[string]uint64{},
		networkGeneration:       map[string]uint64{},
		networkPrefixGeneration: map[string]uint64{},
	}
}

func shouldRetryCoalescedLookup(callErr, callerErr error) bool {
	return callerErr == nil && (errors.Is(callErr, context.Canceled) || errors.Is(callErr, context.DeadlineExceeded))
}

func (c *Client) resolveLegacySiteReference(ctx context.Context, siteID string) (string, error) {
	for {
		c.cache.mu.Lock()
		if reference, ok := c.cache.siteRefs[siteID]; ok {
			c.cache.mu.Unlock()
			return reference, nil
		}
		if call := c.cache.siteLookup; call != nil {
			c.cache.mu.Unlock()
			select {
			case <-call.done:
				if call.err != nil {
					if shouldRetryCoalescedLookup(call.err, ctx.Err()) {
						continue
					}
					return "", call.err
				}
				c.cache.mu.Lock()
				reference, ok := c.cache.siteRefs[siteID]
				c.cache.mu.Unlock()
				if ok {
					return reference, nil
				}
				return "", fmt.Errorf("site %s not found", siteID)
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}

		call := &siteLookupCall{done: make(chan struct{})}
		c.cache.siteLookup = call
		c.cache.mu.Unlock()

		sites, err := c.ListSites(ctx)

		c.cache.mu.Lock()
		call.err = err
		if err == nil {
			for _, site := range sites {
				c.cache.siteRefs[site.ID] = site.InternalReference
			}
		}
		c.cache.siteLookup = nil
		reference, ok := c.cache.siteRefs[siteID]
		close(call.done)
		c.cache.mu.Unlock()

		if err != nil {
			return "", err
		}
		if ok {
			return reference, nil
		}
		return "", fmt.Errorf("site %s not found", siteID)
	}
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
// the same apply must be found by the port overrides and DHCP reservations that
// reference it.
func (c *Client) forgetLegacyNetworks(siteID string) {
	c.cache.mu.Lock()
	delete(c.cache.networks, siteID)
	c.cache.networkGeneration[siteID]++
	delete(c.cache.networkPrefixes, siteID)
	c.cache.networkPrefixGeneration[siteID]++
	delete(c.cache.prefixLookups, siteID)
	c.cache.mu.Unlock()
}

// cachedNetworkPrefixes returns the site's IPv4 network prefixes, fetching
// ListNetworks and GetNetwork once per site (coalescing concurrent lookups)
// until invalidated by a network write via forgetLegacyNetworks.
func (c *Client) cachedNetworkPrefixes(ctx context.Context, siteID string) ([]networkPrefixEntry, error) {
	for {
		c.cache.mu.Lock()
		if entries, ok := c.cache.networkPrefixes[siteID]; ok {
			c.cache.mu.Unlock()
			return entries, nil
		}
		if call := c.cache.prefixLookups[siteID]; call != nil {
			c.cache.mu.Unlock()
			select {
			case <-call.done:
				if call.err != nil {
					if shouldRetryCoalescedLookup(call.err, ctx.Err()) {
						continue
					}
					return nil, call.err
				}
				return call.entries, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		generation := c.cache.networkPrefixGeneration[siteID]
		call := &networkPrefixLookupCall{done: make(chan struct{})}
		c.cache.prefixLookups[siteID] = call
		c.cache.mu.Unlock()

		entries, err := c.fetchNetworkPrefixes(ctx, siteID)

		c.cache.mu.Lock()
		call.entries = entries
		call.err = err
		if err == nil && c.cache.networkPrefixGeneration[siteID] == generation {
			c.cache.networkPrefixes[siteID] = entries
		}
		if c.cache.prefixLookups[siteID] == call {
			delete(c.cache.prefixLookups, siteID)
		}
		close(call.done)
		c.cache.mu.Unlock()

		return entries, err
	}
}

func (c *Client) fetchNetworkPrefixes(ctx context.Context, siteID string) ([]networkPrefixEntry, error) {
	networks, err := c.ListNetworks(ctx, siteID)
	if err != nil {
		return nil, fmt.Errorf("list dhcp reservation networks: %w", err)
	}

	entries := make([]networkPrefixEntry, 0, len(networks))
	for _, network := range networks {
		detailedNetwork, err := c.GetNetwork(ctx, siteID, network.ID)
		if err != nil {
			return nil, fmt.Errorf("get dhcp reservation network %q: %w", network.ID, err)
		}

		prefix, ok := ipv4Prefix(detailedNetwork.IPv4Configuration)
		if !ok {
			continue
		}
		entries = append(entries, networkPrefixEntry{
			networkID: detailedNetwork.ID,
			prefix:    prefix,
		})
	}

	return entries, nil
}
