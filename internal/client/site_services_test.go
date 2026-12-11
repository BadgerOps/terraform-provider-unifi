package client

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
)

func TestDNSPolicyCRUD(t *testing.T) {
	t.Parallel()

	domain := "app.example.internal"
	ip := "192.0.2.25"
	sample := DNSPolicy{
		ID:          testResourceID,
		Type:        "A_RECORD",
		Enabled:     true,
		Domain:      &domain,
		IPv4Address: &ip,
	}

	t.Run("CreateDNSPolicy happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/dns/policies" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			var body DNSPolicy
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if body.Type != "A_RECORD" || body.Domain == nil || *body.Domain != domain {
				t.Errorf("request body = %#v", body)
			}
			writeJSON(t, w, http.StatusCreated, sample)
		})
		got, err := c.CreateDNSPolicy(context.Background(), testSiteID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("CreateDNSPolicy() = %#v, %v; want %#v", got, err, sample)
		}
	})

	t.Run("GetDNSPolicy happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/dns/policies/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, sample)
		})
		got, err := c.GetDNSPolicy(context.Background(), testSiteID, testResourceID)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("GetDNSPolicy() = %#v, %v; want %#v", got, err, sample)
		}
	})

	t.Run("UpdateDNSPolicy happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/dns/policies/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, sample)
		})
		got, err := c.UpdateDNSPolicy(context.Background(), testSiteID, testResourceID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("UpdateDNSPolicy() = %#v, %v; want %#v", got, err, sample)
		}
	})

	t.Run("DeleteDNSPolicy 200 and 204", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusOK, http.StatusNoContent} {
			status := status
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/dns/policies/"+testResourceID {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(status)
			})
			if err := c.DeleteDNSPolicy(context.Background(), testSiteID, testResourceID); err != nil {
				t.Fatalf("DeleteDNSPolicy(%d) error = %v", status, err)
			}
		}
	})

	t.Run("ListDNSPolicies happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/dns/policies" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []DNSPolicy{sample}})
		})
		got, err := c.ListDNSPolicies(context.Background(), testSiteID)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], sample) {
			t.Fatalf("ListDNSPolicies() = %#v, %v", got, err)
		}
	})

	t.Run("error cases", func(t *testing.T) {
		t.Parallel()
		errCases := []struct {
			name string
			fn   func(c *Client) error
		}{
			{"create invalid site", func(c *Client) error {
				_, err := c.CreateDNSPolicy(context.Background(), testInvalidUUID, sample)
				return err
			}},
			{"get invalid site", func(c *Client) error {
				_, err := c.GetDNSPolicy(context.Background(), testInvalidUUID, testResourceID)
				return err
			}},
			{"get invalid id", func(c *Client) error {
				_, err := c.GetDNSPolicy(context.Background(), testSiteID, testInvalidUUID)
				return err
			}},
			{"update invalid site", func(c *Client) error {
				_, err := c.UpdateDNSPolicy(context.Background(), testInvalidUUID, testResourceID, sample)
				return err
			}},
			{"update invalid id", func(c *Client) error {
				_, err := c.UpdateDNSPolicy(context.Background(), testSiteID, testInvalidUUID, sample)
				return err
			}},
			{"delete invalid site", func(c *Client) error { return c.DeleteDNSPolicy(context.Background(), testInvalidUUID, testResourceID) }},
			{"delete invalid id", func(c *Client) error { return c.DeleteDNSPolicy(context.Background(), testSiteID, testInvalidUUID) }},
			{"list invalid site", func(c *Client) error { _, err := c.ListDNSPolicies(context.Background(), testInvalidUUID); return err }},
		}
		for _, tc := range errCases {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
					t.Error("unexpected HTTP request for invalid UUID")
					w.WriteHeader(http.StatusInternalServerError)
				})
				if err := tc.fn(c); err == nil {
					t.Fatal("expected error, got nil")
				}
			})
		}

		for _, status := range []int{http.StatusBadRequest, http.StatusOK} {
			status := status
			name := "http error"
			body := `{"code":"ERR","message":"bad"}`
			if status == http.StatusOK {
				name = "decode error"
				body = "not-json"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)
					_, _ = w.Write([]byte(body))
				})
				if _, err := c.CreateDNSPolicy(context.Background(), testSiteID, sample); err == nil {
					t.Fatal("CreateDNSPolicy() error = nil")
				}
				if _, err := c.GetDNSPolicy(context.Background(), testSiteID, testResourceID); err == nil {
					t.Fatal("GetDNSPolicy() error = nil")
				}
				if _, err := c.UpdateDNSPolicy(context.Background(), testSiteID, testResourceID, sample); err == nil {
					t.Fatal("UpdateDNSPolicy() error = nil")
				}
				if _, err := c.ListDNSPolicies(context.Background(), testSiteID); err == nil {
					t.Fatal("ListDNSPolicies() error = nil")
				}
				if status != http.StatusOK {
					if err := c.DeleteDNSPolicy(context.Background(), testSiteID, testResourceID); err == nil {
						t.Fatal("DeleteDNSPolicy() error = nil")
					}
				}
			})
		}
	})
}

func TestACLRuleCRUD(t *testing.T) {
	t.Parallel()

	sample := ACLRule{
		ID:      testResourceID,
		Type:    "IPV4",
		Enabled: true,
		Name:    "Allow DNS",
		Action:  "ALLOW",
	}

	t.Run("CreateACLRule happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusCreated, sample)
		})
		got, err := c.CreateACLRule(context.Background(), testSiteID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("CreateACLRule() = %#v, %v", got, err)
		}
	})

	t.Run("GetACLRule happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, sample)
		})
		got, err := c.GetACLRule(context.Background(), testSiteID, testResourceID)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("GetACLRule() = %#v, %v", got, err)
		}
	})

	t.Run("UpdateACLRule happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules/"+testResourceID {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, sample)
		})
		got, err := c.UpdateACLRule(context.Background(), testSiteID, testResourceID, sample)
		if err != nil || !reflect.DeepEqual(*got, sample) {
			t.Fatalf("UpdateACLRule() = %#v, %v", got, err)
		}
	})

	t.Run("DeleteACLRule 200 and 204", func(t *testing.T) {
		t.Parallel()
		for _, status := range []int{http.StatusOK, http.StatusNoContent} {
			status := status
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules/"+testResourceID {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
				}
				w.WriteHeader(status)
			})
			if err := c.DeleteACLRule(context.Background(), testSiteID, testResourceID); err != nil {
				t.Fatalf("DeleteACLRule(%d) error = %v", status, err)
			}
		}
	})

	t.Run("ListACLRules happy path", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/acl-rules" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{"totalCount": 1, "data": []ACLRule{sample}})
		})
		got, err := c.ListACLRules(context.Background(), testSiteID)
		if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], sample) {
			t.Fatalf("ListACLRules() = %#v, %v", got, err)
		}
	})

	t.Run("error cases", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(t, w, http.StatusInternalServerError, map[string]any{"message": "boom"})
		})
		if _, err := c.CreateACLRule(context.Background(), testInvalidUUID, sample); err == nil {
			t.Fatal("CreateACLRule(invalid site) error = nil")
		}
		if _, err := c.GetACLRule(context.Background(), testInvalidUUID, testResourceID); err == nil {
			t.Fatal("GetACLRule(invalid site) error = nil")
		}
		if _, err := c.GetACLRule(context.Background(), testSiteID, testInvalidUUID); err == nil {
			t.Fatal("GetACLRule(invalid id) error = nil")
		}
		if _, err := c.UpdateACLRule(context.Background(), testInvalidUUID, testResourceID, sample); err == nil {
			t.Fatal("UpdateACLRule(invalid site) error = nil")
		}
		if _, err := c.UpdateACLRule(context.Background(), testSiteID, testInvalidUUID, sample); err == nil {
			t.Fatal("UpdateACLRule(invalid id) error = nil")
		}
		if err := c.DeleteACLRule(context.Background(), testInvalidUUID, testResourceID); err == nil {
			t.Fatal("DeleteACLRule(invalid site) error = nil")
		}
		if err := c.DeleteACLRule(context.Background(), testSiteID, testInvalidUUID); err == nil {
			t.Fatal("DeleteACLRule(invalid id) error = nil")
		}
		if _, err := c.ListACLRules(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListACLRules(invalid site) error = nil")
		}

		if _, err := c.CreateACLRule(context.Background(), testSiteID, sample); err == nil {
			t.Fatal("CreateACLRule(500) error = nil")
		}
		if _, err := c.GetACLRule(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("GetACLRule(500) error = nil")
		}
		if _, err := c.UpdateACLRule(context.Background(), testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateACLRule(500) error = nil")
		}
		if err := c.DeleteACLRule(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("DeleteACLRule(500) error = nil")
		}
		if _, err := c.ListACLRules(context.Background(), testSiteID); err == nil {
			t.Fatal("ListACLRules(500) error = nil")
		}

		badJSON := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusCreated)
			} else {
				w.WriteHeader(http.StatusOK)
			}
			_, _ = w.Write([]byte("not-json"))
		})
		if _, err := badJSON.CreateACLRule(context.Background(), testSiteID, sample); err == nil {
			t.Fatal("CreateACLRule(bad json) error = nil")
		}
		if _, err := badJSON.GetACLRule(context.Background(), testSiteID, testResourceID); err == nil {
			t.Fatal("GetACLRule(bad json) error = nil")
		}
		if _, err := badJSON.UpdateACLRule(context.Background(), testSiteID, testResourceID, sample); err == nil {
			t.Fatal("UpdateACLRule(bad json) error = nil")
		}
		if _, err := badJSON.ListACLRules(context.Background(), testSiteID); err == nil {
			t.Fatal("ListACLRules(bad json) error = nil")
		}
	})
}

func TestSiteServiceReferences(t *testing.T) {
	t.Parallel()

	t.Run("ListRadiusProfiles", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/radius/profiles" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data":       []map[string]any{{"id": testResourceID, "name": "Default RADIUS"}},
			})
		})
		got, err := c.ListRadiusProfiles(context.Background(), testSiteID)
		if err != nil || len(got) != 1 || got[0].ID != testResourceID || got[0].Name != "Default RADIUS" {
			t.Fatalf("ListRadiusProfiles() = %#v, %v", got, err)
		}
		if _, err := c.ListRadiusProfiles(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListRadiusProfiles(invalid) error = nil")
		}
	})

	t.Run("ListDeviceTags", func(t *testing.T) {
		t.Parallel()
		c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet || r.URL.Path != "/integration/v1/sites/"+testSiteID+"/device-tags" {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			writeJSON(t, w, http.StatusOK, map[string]any{
				"totalCount": 1,
				"data": []map[string]any{
					{"id": testResourceID, "name": "AP-Floor1", "deviceIds": []string{testZoneID1}},
				},
			})
		})
		got, err := c.ListDeviceTags(context.Background(), testSiteID)
		if err != nil || len(got) != 1 || got[0].ID != testResourceID || !reflect.DeepEqual(got[0].DeviceIDs, []string{testZoneID1}) {
			t.Fatalf("ListDeviceTags() = %#v, %v", got, err)
		}
		if _, err := c.ListDeviceTags(context.Background(), testInvalidUUID); err == nil {
			t.Fatal("ListDeviceTags(invalid) error = nil")
		}
	})
}
