package client

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestACLRuleOrdering(t *testing.T) {
	t.Parallel()

	t.Run("GetACLRuleOrdering happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules/ordering" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, ACLRuleOrdering{
				OrderedACLRuleIDs: []string{testResourceID, testResourceID2},
			})
		})

		got, err := c.GetACLRuleOrdering(context.Background(), testSiteID)
		if err != nil {
			t.Fatalf("GetACLRuleOrdering() error = %v", err)
		}
		want := []string{testResourceID, testResourceID2}
		if !reflect.DeepEqual(got.OrderedACLRuleIDs, want) {
			t.Fatalf("OrderedACLRuleIDs = %v, want %v", got.OrderedACLRuleIDs, want)
		}
	})

	t.Run("UpdateACLRuleOrdering happy path", func(t *testing.T) {
		t.Parallel()
		reqBody := ACLRuleOrdering{OrderedACLRuleIDs: []string{testResourceID2, testResourceID}}
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules/ordering" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			var decoded ACLRuleOrdering
			if err := json.NewDecoder(r.Body).Decode(&decoded); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if !reflect.DeepEqual(decoded, reqBody) {
				t.Errorf("request body = %#v, want %#v", decoded, reqBody)
			}
			writeJSON(t, w, http.StatusOK, reqBody)
		})

		got, err := c.UpdateACLRuleOrdering(context.Background(), testSiteID, reqBody)
		if err != nil {
			t.Fatalf("UpdateACLRuleOrdering() error = %v", err)
		}
		if !reflect.DeepEqual(*got, reqBody) {
			t.Fatalf("UpdateACLRuleOrdering() = %#v, want %#v", *got, reqBody)
		}
	})

	errorCases := []struct {
		name   string
		siteID string
		status int
		body   string
	}{
		{name: "invalid site uuid", siteID: testInvalidUUID},
		{name: "http 500", siteID: testSiteID, status: http.StatusInternalServerError, body: `{"message":"fail"}`},
		{name: "decode failure", siteID: testSiteID, status: http.StatusOK, body: `not-json`},
		{name: "empty body", siteID: testSiteID, status: http.StatusOK, body: ``},
	}

	for _, tc := range errorCases {
		tc := tc
		t.Run("GetACLRuleOrdering "+tc.name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			if _, err := c.GetACLRuleOrdering(context.Background(), tc.siteID); err == nil {
				t.Fatal("GetACLRuleOrdering() error = nil, want error")
			}
		})

		t.Run("UpdateACLRuleOrdering "+tc.name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			if _, err := c.UpdateACLRuleOrdering(context.Background(), tc.siteID, ACLRuleOrdering{}); err == nil {
				t.Fatal("UpdateACLRuleOrdering() error = nil, want error")
			}
		})
	}
}

func TestFirewallPolicyOrdering(t *testing.T) {
	t.Parallel()

	expectedOrdering := FirewallPolicyOrdering{
		OrderedFirewallPolicyIDs: FirewallPolicyOrderedIDs{
			BeforeSystemDefined: []string{testResourceID},
			AfterSystemDefined:  []string{testResourceID2},
		},
	}

	t.Run("GetFirewallPolicyOrdering happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/firewall/policies/ordering" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			if got := r.URL.Query().Get("sourceFirewallZoneId"); got != testZoneID1 {
				t.Errorf("sourceFirewallZoneId = %q, want %q", got, testZoneID1)
			}
			if got := r.URL.Query().Get("destinationFirewallZoneId"); got != testZoneID2 {
				t.Errorf("destinationFirewallZoneId = %q, want %q", got, testZoneID2)
			}
			writeJSON(t, w, http.StatusOK, expectedOrdering)
		})

		got, err := c.GetFirewallPolicyOrdering(context.Background(), testSiteID, testZoneID1, testZoneID2)
		if err != nil {
			t.Fatalf("GetFirewallPolicyOrdering() error = %v", err)
		}
		if !reflect.DeepEqual(*got, expectedOrdering) {
			t.Fatalf("GetFirewallPolicyOrdering() = %#v, want %#v", *got, expectedOrdering)
		}
	})

	t.Run("UpdateFirewallPolicyOrdering happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/firewall/policies/ordering" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			if got := r.URL.Query().Get("sourceFirewallZoneId"); got != testZoneID1 {
				t.Errorf("sourceFirewallZoneId = %q, want %q", got, testZoneID1)
			}
			if got := r.URL.Query().Get("destinationFirewallZoneId"); got != testZoneID2 {
				t.Errorf("destinationFirewallZoneId = %q, want %q", got, testZoneID2)
			}
			var decoded FirewallPolicyOrdering
			if err := json.NewDecoder(r.Body).Decode(&decoded); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if !reflect.DeepEqual(decoded, expectedOrdering) {
				t.Errorf("request body = %#v, want %#v", decoded, expectedOrdering)
			}
			writeJSON(t, w, http.StatusOK, expectedOrdering)
		})

		got, err := c.UpdateFirewallPolicyOrdering(context.Background(), testSiteID, testZoneID1, testZoneID2, expectedOrdering)
		if err != nil {
			t.Fatalf("UpdateFirewallPolicyOrdering() error = %v", err)
		}
		if !reflect.DeepEqual(*got, expectedOrdering) {
			t.Fatalf("UpdateFirewallPolicyOrdering() = %#v, want %#v", *got, expectedOrdering)
		}
	})

	errorCases := []struct {
		name   string
		siteID string
		srcID  string
		dstID  string
		status int
		body   string
	}{
		{name: "invalid site uuid", siteID: testInvalidUUID, srcID: testZoneID1, dstID: testZoneID2},
		{name: "invalid source zone uuid", siteID: testSiteID, srcID: testInvalidUUID, dstID: testZoneID2},
		{name: "invalid dest zone uuid", siteID: testSiteID, srcID: testZoneID1, dstID: testInvalidUUID},
		{name: "http 404", siteID: testSiteID, srcID: testZoneID1, dstID: testZoneID2, status: http.StatusNotFound, body: `{"message":"not found"}`},
		{name: "decode failure", siteID: testSiteID, srcID: testZoneID1, dstID: testZoneID2, status: http.StatusOK, body: `not-json`},
	}

	for _, tc := range errorCases {
		tc := tc
		t.Run("GetFirewallPolicyOrdering "+tc.name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			if _, err := c.GetFirewallPolicyOrdering(context.Background(), tc.siteID, tc.srcID, tc.dstID); err == nil {
				t.Fatal("GetFirewallPolicyOrdering() error = nil, want error")
			}
		})

		t.Run("UpdateFirewallPolicyOrdering "+tc.name, func(t *testing.T) {
			t.Parallel()
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			if _, err := c.UpdateFirewallPolicyOrdering(context.Background(), tc.siteID, tc.srcID, tc.dstID, expectedOrdering); err == nil {
				t.Fatal("UpdateFirewallPolicyOrdering() error = nil, want error")
			}
		})
	}
}
