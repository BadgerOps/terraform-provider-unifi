package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const cacheTestNetwork = "22222222-2222-2222-2222-222222222222"

// cacheTestAPI counts requests per path and serves one switch whose port 1
// override changes with every PUT, so a stale read is visible.
type cacheTestAPI struct {
	mu       sync.Mutex
	requests map[string]int
	portName string
	mgmt     string
}

func newCacheTestClient(t *testing.T) (*Client, *cacheTestAPI) {
	t.Helper()
	api := &cacheTestAPI{requests: map[string]int{}, portName: "before", mgmt: "net-a"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		api.mu.Lock()
		defer api.mu.Unlock()
		api.requests[r.Method+" "+r.URL.Path]++
		switch {
		case r.URL.Path == "/integration/v1/sites":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"data":[{"id":"`+ipsSuppressionTestSite+`","internalReference":"default","name":"Default"}],"totalCount":1}`)
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/stat/device":
			_, _ = fmt.Fprintf(w, `{"meta":{"rc":"ok"},"data":[{"_id":"d1","mac":"0c:ea:14:00:00:01","mgmt_network_id":%q,"port_overrides":[{"port_idx":1,"name":%q}]}]}`, api.mgmt, api.portName)
		case r.Method == http.MethodPut && r.URL.Path == "/proxy/network/api/s/default/rest/device/d1":
			api.portName = "after"
			api.mgmt = "net-b"
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[]}`)
		case r.Method == http.MethodGet && r.URL.Path == "/proxy/network/api/s/default/rest/networkconf":
			_, _ = fmt.Fprint(w, `{"meta":{"rc":"ok"},"data":[{"_id":"legacy-1","external_id":"`+cacheTestNetwork+`"}]}`)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/integration/v1/sites/"+ipsSuppressionTestSite+"/networks/"):
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	c, err := New(Config{BaseURL: server.URL, APIKey: "fake-api-key"})
	if err != nil {
		t.Fatal(err)
	}
	return c, api
}

func (api *cacheTestAPI) count(request string) int {
	api.mu.Lock()
	defer api.mu.Unlock()
	return api.requests[request]
}

// Reads of several ports and the management network share one site lookup
// and one device list.
func TestLegacyReadsAreCached(t *testing.T) {
	c, api := newCacheTestClient(t)
	ctx := context.Background()
	for range 3 {
		if _, err := c.GetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01", 1); err != nil {
			t.Fatal(err)
		}
		if _, err := c.GetDeviceManagementNetwork(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01"); err != nil {
			t.Fatal(err)
		}
	}
	if got := api.count("GET /integration/v1/sites"); got != 1 {
		t.Errorf("site list fetched %d times, want 1", got)
	}
	if got := api.count("GET /proxy/network/api/s/default/stat/device"); got != 1 {
		t.Errorf("device list fetched %d times, want 1", got)
	}
}

// A write reads the device fresh, not from the cache, and the read after it
// sees the stored change.
func TestLegacyWritesReadFreshAndInvalidate(t *testing.T) {
	c, api := newCacheTestClient(t)
	ctx := context.Background()
	if _, err := c.GetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01", 1); err != nil {
		t.Fatal(err)
	}
	stored, err := c.SetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01", PortOverride{PortIdx: 1, Name: stringPtr("after")})
	if err != nil {
		t.Fatal(err)
	}
	if stored.Name == nil || *stored.Name != "after" {
		t.Fatalf("read after write returned %v, want the stored %q", stored.Name, "after")
	}
	// The cached read, the write's own fresh read, and the read back after the PUT.
	if got := api.count("GET /proxy/network/api/s/default/stat/device"); got != 3 {
		t.Errorf("device list fetched %d times, want 3", got)
	}
	network, err := c.SetDeviceManagementNetwork(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01", "net-b")
	if err != nil {
		t.Fatal(err)
	}
	if network != "net-b" {
		t.Fatalf("management network read back as %q", network)
	}
	if got := api.count("GET /proxy/network/api/s/default/stat/device"); got != 5 {
		t.Errorf("device list fetched %d times, want 5", got)
	}
}

// The network map is cached, callers get their own copy, and a network
// write clears it, so a network made in the same apply is found.
func TestLegacyNetworkIDsCache(t *testing.T) {
	c, api := newCacheTestClient(t)
	ctx := context.Background()
	ids, err := c.LegacyNetworkIDs(ctx, ipsSuppressionTestSite)
	if err != nil {
		t.Fatal(err)
	}
	if ids[cacheTestNetwork] != "legacy-1" {
		t.Fatalf("unexpected map %v", ids)
	}
	ids[cacheTestNetwork] = "changed by the caller"
	again, err := c.LegacyNetworkIDs(ctx, ipsSuppressionTestSite)
	if err != nil {
		t.Fatal(err)
	}
	if again[cacheTestNetwork] != "legacy-1" {
		t.Fatal("a caller's change leaked into the cache")
	}
	if got := api.count("GET /proxy/network/api/s/default/rest/networkconf"); got != 1 {
		t.Fatalf("networks fetched %d times, want 1", got)
	}
	if err := c.DeleteNetwork(ctx, ipsSuppressionTestSite, cacheTestNetwork); err != nil {
		t.Fatal(err)
	}
	if _, err := c.LegacyNetworkIDs(ctx, ipsSuppressionTestSite); err != nil {
		t.Fatal(err)
	}
	if got := api.count("GET /proxy/network/api/s/default/rest/networkconf"); got != 2 {
		t.Fatalf("networks fetched %d times after a network write, want 2", got)
	}
}

func TestLegacySiteReferenceUnknownSite(t *testing.T) {
	c, api := newCacheTestClient(t)
	for range 2 {
		if _, err := c.resolveLegacySiteReference(context.Background(), "no-such-site"); err == nil || !strings.Contains(err.Error(), "not found") {
			t.Fatalf("expected an unknown site error, got %v", err)
		}
	}
	// An unknown site is looked up again, in case it was created since.
	if got := api.count("GET /integration/v1/sites"); got != 2 {
		t.Errorf("site list fetched %d times, want 2", got)
	}
}

func TestLegacySiteReferenceConcurrentCallsExecuteOneListSites(t *testing.T) {
	t.Parallel()

	var siteCalls sync.Mutex
	var listSitesCount int
	release := make(chan struct{})
	started := make(chan struct{}, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/integration/v1/sites" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		siteCalls.Lock()
		listSitesCount++
		first := listSitesCount == 1
		siteCalls.Unlock()
		if first {
			started <- struct{}{}
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":[{"id":"`+ipsSuppressionTestSite+`","internalReference":"default","name":"Default"}],"totalCount":1}`)
	}))
	t.Cleanup(server.Close)

	c, err := New(Config{BaseURL: server.URL, APIKey: "fake-api-key"})
	if err != nil {
		t.Fatal(err)
	}

	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	refs := make(chan string, workers)

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ref, err := c.resolveLegacySiteReference(context.Background(), ipsSuppressionTestSite)
			if err != nil {
				errs <- err
				return
			}
			refs <- ref
		}()
	}

	<-started
	close(release)
	wg.Wait()
	close(errs)
	close(refs)

	for err := range errs {
		t.Fatalf("resolveLegacySiteReference() error = %v", err)
	}
	count := 0
	for ref := range refs {
		if ref != "default" {
			t.Fatalf("ref = %q, want default", ref)
		}
		count++
	}
	if count != workers {
		t.Fatalf("resolved %d refs, want %d", count, workers)
	}

	siteCalls.Lock()
	gotCalls := listSitesCount
	siteCalls.Unlock()
	if gotCalls != 1 {
		t.Fatalf("ListSites called %d times under %d concurrent callers, want 1", gotCalls, workers)
	}
}

// A read that was in flight while a write cleared the cache doesn't store its
// result: the next read fetches again.
func TestLegacyCacheDropsStaleReads(t *testing.T) {
	c, api := newCacheTestClient(t)
	ctx := context.Background()
	c.cache.mu.Lock()
	generation := c.cache.deviceGeneration["default"]
	c.cache.mu.Unlock()
	c.forgetLegacyDevices("default")
	c.cache.mu.Lock()
	if c.cache.deviceGeneration["default"] == generation {
		t.Fatal("forget must bump the generation")
	}
	c.cache.mu.Unlock()

	_, networkGeneration, _ := c.cachedLegacyNetworkIDs(ipsSuppressionTestSite)
	c.forgetLegacyNetworks(ipsSuppressionTestSite)
	c.storeLegacyNetworkIDs(ipsSuppressionTestSite, networkGeneration, map[string]string{"stale": "x"})
	if _, _, ok := c.cachedLegacyNetworkIDs(ipsSuppressionTestSite); ok {
		t.Fatal("a network map fetched before the write must not be stored")
	}
	if _, err := c.LegacyNetworkIDs(ctx, ipsSuppressionTestSite); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := c.cachedLegacyNetworkIDs(ipsSuppressionTestSite); !ok {
		t.Fatal("a current fetch must be stored")
	}
	if got := api.count("GET /proxy/network/api/s/default/rest/networkconf"); got != 1 {
		t.Fatalf("networks fetched %d times, want 1", got)
	}
}

func TestLegacyDeviceReadErrors(t *testing.T) {
	ctx := context.Background()
	t.Run("unknown site", func(t *testing.T) {
		c, _ := newCacheTestClient(t)
		if _, err := c.GetDevicePortOverride(ctx, "no-such-site", "0c:ea:14:00:00:01", 1); err == nil {
			t.Fatal("expected an error")
		}
		if _, err := c.GetDeviceManagementNetwork(ctx, "no-such-site", "0c:ea:14:00:00:01"); err == nil {
			t.Fatal("expected an error")
		}
		if _, err := c.LegacyNetworkIDs(ctx, "no-such-site"); err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("undecodable device list", func(t *testing.T) {
		c, _ := newCacheTestClient(t)
		// A cached device list that doesn't decode is reported, not read as empty.
		c.cache.mu.Lock()
		c.cache.devices["default"] = []byte(`{"not":"a list"}`)
		c.cache.mu.Unlock()
		if _, err := c.GetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01", 1); err == nil || !strings.Contains(err.Error(), "list devices") {
			t.Fatalf("expected a decode error, got %v", err)
		}
		if _, err := c.GetDeviceManagementNetwork(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01"); err == nil || !strings.Contains(err.Error(), "list devices") {
			t.Fatalf("expected a decode error, got %v", err)
		}
	})
	t.Run("unknown device and port", func(t *testing.T) {
		c, _ := newCacheTestClient(t)
		if _, err := c.GetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:99", 1); !IsNotFound(err) {
			t.Fatalf("expected not found, got %v", err)
		}
		if _, err := c.GetDevicePortOverride(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:01", 7); !IsNotFound(err) {
			t.Fatalf("expected not found, got %v", err)
		}
		if _, err := c.GetDeviceManagementNetwork(ctx, ipsSuppressionTestSite, "0c:ea:14:00:00:99"); !IsNotFound(err) {
			t.Fatalf("expected not found, got %v", err)
		}
	})
}

// Regression test: forgetLegacyNetworks must drop any in-flight prefix lookup
// so callers arriving after a network write start a fresh lookup instead of
// joining the pre-write lookup and receiving stale prefixes.
func TestCachedNetworkPrefixesInvalidationDropsInFlightLookup(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var listNetworksCalls int
	firstStarted := make(chan struct{}, 1)
	releaseFirst := make(chan struct{})
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() { close(releaseFirst) })
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+ipsSuppressionTestSite+"/networks":
			mu.Lock()
			listNetworksCalls++
			callNum := listNetworksCalls
			mu.Unlock()
			if callNum == 1 {
				firstStarted <- struct{}{}
				<-releaseFirst
				_, _ = fmt.Fprint(w, `{"data":[],"totalCount":0}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"data":[{"id":"`+cacheTestNetwork+`","name":"NewNet"}],"totalCount":1}`)
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+ipsSuppressionTestSite+"/networks/"+cacheTestNetwork:
			_, _ = fmt.Fprint(w, `{"id":"`+cacheTestNetwork+`","name":"NewNet","ipv4Configuration":{"hostIpAddress":"10.20.30.1","prefixLength":24}}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(release)

	zeroRetries := 0
	c, err := New(Config{BaseURL: server.URL, APIKey: "fake-api-key", MaxRetries: &zeroRetries})
	if err != nil {
		t.Fatal(err)
	}

	type lookupResult struct {
		entries []networkPrefixEntry
		err     error
	}
	firstDone := make(chan lookupResult, 1)
	go func() {
		entries, err := c.cachedNetworkPrefixes(context.Background(), ipsSuppressionTestSite)
		firstDone <- lookupResult{entries: entries, err: err}
	}()

	// Wait until the pre-write lookup is in flight, then invalidate (standing in for CreateNetwork).
	<-firstStarted
	c.forgetLegacyNetworks(ipsSuppressionTestSite)

	// A post-write lookup started while the first is still in flight must not join
	// the stale lookup; it must issue a fresh ListNetworks call and see cacheTestNetwork.
	postWriteEntries, err := c.cachedNetworkPrefixes(context.Background(), ipsSuppressionTestSite)
	if err != nil {
		t.Fatalf("post-write cachedNetworkPrefixes() error = %v", err)
	}
	if len(postWriteEntries) != 1 || postWriteEntries[0].networkID != cacheTestNetwork {
		t.Fatalf("post-write entries = %+v, want 1 entry for %s", postWriteEntries, cacheTestNetwork)
	}

	// Release the pre-write lookup and verify it neither errors nor overwrites the cache.
	release()
	firstRes := <-firstDone
	if firstRes.err != nil {
		t.Fatalf("pre-write cachedNetworkPrefixes() error = %v", firstRes.err)
	}
	if len(firstRes.entries) != 0 {
		t.Fatalf("pre-write entries = %+v, want 0", firstRes.entries)
	}

	// Subsequent read must hit the post-write cache with no additional ListNetworks call.
	cachedEntries, err := c.cachedNetworkPrefixes(context.Background(), ipsSuppressionTestSite)
	if err != nil {
		t.Fatalf("cached cachedNetworkPrefixes() error = %v", err)
	}
	if len(cachedEntries) != 1 || cachedEntries[0].networkID != cacheTestNetwork {
		t.Fatalf("cached entries = %+v, want 1 entry for %s", cachedEntries, cacheTestNetwork)
	}

	mu.Lock()
	gotCalls := listNetworksCalls
	mu.Unlock()
	if gotCalls != 2 {
		t.Fatalf("ListNetworks called %d times, want 2", gotCalls)
	}
}

func TestLegacySiteReferenceFollowerRetriesOnLeaderDeadlineExceeded(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var listSitesCalls int
	firstStarted := make(chan struct{}, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/integration/v1/sites" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mu.Lock()
		listSitesCalls++
		callNum := listSitesCalls
		mu.Unlock()
		if callNum == 1 {
			firstStarted <- struct{}{}
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"data":[{"id":"`+ipsSuppressionTestSite+`","internalReference":"default","name":"Default"}],"totalCount":1}`)
	}))
	t.Cleanup(server.Close)

	zeroRetries := 0
	c, err := New(Config{BaseURL: server.URL, APIKey: "fake-api-key", MaxRetries: &zeroRetries})
	if err != nil {
		t.Fatal(err)
	}

	leaderCtx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	leaderErrCh := make(chan error, 1)
	go func() {
		_, err := c.resolveLegacySiteReference(leaderCtx, ipsSuppressionTestSite)
		leaderErrCh <- err
	}()

	<-firstStarted

	followerRef, followerErr := c.resolveLegacySiteReference(context.Background(), ipsSuppressionTestSite)
	leaderErr := <-leaderErrCh

	if !errors.Is(leaderErr, context.DeadlineExceeded) {
		t.Fatalf("leader error = %v, want context.DeadlineExceeded", leaderErr)
	}
	if followerErr != nil {
		t.Fatalf("follower error = %v, want nil", followerErr)
	}
	if followerRef != "default" {
		t.Fatalf("follower ref = %q, want default", followerRef)
	}

	mu.Lock()
	gotCalls := listSitesCalls
	mu.Unlock()
	if gotCalls != 2 {
		t.Fatalf("ListSites called %d times, want 2", gotCalls)
	}
}

func TestCachedNetworkPrefixesFollowerRetriesOnLeaderDeadlineExceeded(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var listNetworksCalls int
	firstStarted := make(chan struct{}, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+ipsSuppressionTestSite+"/networks":
			mu.Lock()
			listNetworksCalls++
			callNum := listNetworksCalls
			mu.Unlock()
			if callNum == 1 {
				firstStarted <- struct{}{}
				<-r.Context().Done()
				return
			}
			_, _ = fmt.Fprint(w, `{"data":[{"id":"`+cacheTestNetwork+`","name":"Main"}],"totalCount":1}`)
		case r.Method == http.MethodGet && r.URL.Path == "/integration/v1/sites/"+ipsSuppressionTestSite+"/networks/"+cacheTestNetwork:
			_, _ = fmt.Fprint(w, `{"id":"`+cacheTestNetwork+`","name":"Main","ipv4Configuration":{"hostIpAddress":"192.168.10.1","prefixLength":24}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	zeroRetries := 0
	c, err := New(Config{BaseURL: server.URL, APIKey: "fake-api-key", MaxRetries: &zeroRetries})
	if err != nil {
		t.Fatal(err)
	}

	leaderCtx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	leaderErrCh := make(chan error, 1)
	go func() {
		_, err := c.cachedNetworkPrefixes(leaderCtx, ipsSuppressionTestSite)
		leaderErrCh <- err
	}()

	<-firstStarted

	followerEntries, followerErr := c.cachedNetworkPrefixes(context.Background(), ipsSuppressionTestSite)
	leaderErr := <-leaderErrCh

	if !errors.Is(leaderErr, context.DeadlineExceeded) {
		t.Fatalf("leader error = %v, want context.DeadlineExceeded", leaderErr)
	}
	if followerErr != nil {
		t.Fatalf("follower error = %v, want nil", followerErr)
	}
	if len(followerEntries) != 1 || followerEntries[0].networkID != cacheTestNetwork {
		t.Fatalf("follower entries = %+v, want 1 entry for %s", followerEntries, cacheTestNetwork)
	}

	mu.Lock()
	gotCalls := listNetworksCalls
	mu.Unlock()
	if gotCalls != 2 {
		t.Fatalf("ListNetworks called %d times, want 2", gotCalls)
	}
}
