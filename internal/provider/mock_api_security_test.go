package provider

import (
	"net/http"
	"sort"

	"github.com/badgerops/terraform-provider-unifi/internal/client"
)

func firewallPolicyOrderingKey(sourceZoneID, destinationZoneID string) string {
	return sourceZoneID + "/" + destinationZoneID
}

func removeString(values []string, target string) []string {
	output := make([]string, 0, len(values))
	for _, value := range values {
		if value != target {
			output = append(output, value)
		}
	}

	return output
}

func appendMissingIDs(existing []string, candidates []string) []string {
	allowed := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		allowed[candidate] = struct{}{}
	}

	seen := make(map[string]struct{}, len(existing))
	output := make([]string, 0, len(candidates))
	for _, value := range existing {
		if _, ok := allowed[value]; !ok {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		output = append(output, value)
		seen[value] = struct{}{}
	}

	for _, candidate := range candidates {
		if _, ok := seen[candidate]; ok {
			continue
		}
		output = append(output, candidate)
		seen[candidate] = struct{}{}
	}

	return output
}

func (api *mockUniFiAPI) orderedACLRuleIDs(siteID string) []string {
	var remaining []client.ACLRule
	for _, rule := range api.aclRules[siteID] {
		remaining = append(remaining, rule)
	}
	sort.Slice(remaining, func(i, j int) bool {
		if remaining[i].Index == remaining[j].Index {
			return remaining[i].ID < remaining[j].ID
		}
		return remaining[i].Index < remaining[j].Index
	})

	candidates := make([]string, 0, len(remaining))
	for _, rule := range remaining {
		candidates = append(candidates, rule.ID)
	}

	return appendMissingIDs(api.aclRuleOrderings[siteID].OrderedACLRuleIDs, candidates)
}

func (api *mockUniFiAPI) reindexACLRules(siteID string) {
	orderedIDs := api.orderedACLRuleIDs(siteID)
	api.aclRuleOrderings[siteID] = client.ACLRuleOrdering{
		OrderedACLRuleIDs: orderedIDs,
	}

	for index, ruleID := range orderedIDs {
		rule, ok := api.aclRules[siteID][ruleID]
		if !ok {
			continue
		}
		rule.Index = int64(index)
		api.aclRules[siteID][ruleID] = rule
	}
}

func (api *mockUniFiAPI) firewallPolicyPairIDs(siteID, sourceZoneID, destinationZoneID string) []string {
	var policies []client.FirewallPolicy
	for _, policy := range api.firewallPolicies[siteID] {
		if policy.Source == nil || policy.Destination == nil {
			continue
		}
		if policy.Source.ZoneID != sourceZoneID || policy.Destination.ZoneID != destinationZoneID {
			continue
		}
		policies = append(policies, policy)
	}
	sort.Slice(policies, func(i, j int) bool {
		if policies[i].Index == policies[j].Index {
			return policies[i].ID < policies[j].ID
		}
		return policies[i].Index < policies[j].Index
	})

	ids := make([]string, 0, len(policies))
	for _, policy := range policies {
		ids = append(ids, policy.ID)
	}

	return ids
}

func (api *mockUniFiAPI) firewallPolicyOrdering(siteID, sourceZoneID, destinationZoneID string) client.FirewallPolicyOrdering {
	key := firewallPolicyOrderingKey(sourceZoneID, destinationZoneID)
	ordering := api.firewallPolicyOrderings[siteID][key]
	pairIDs := api.firewallPolicyPairIDs(siteID, sourceZoneID, destinationZoneID)
	if len(ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined) == 0 && len(ordering.OrderedFirewallPolicyIDs.AfterSystemDefined) == 0 {
		return client.FirewallPolicyOrdering{
			OrderedFirewallPolicyIDs: client.FirewallPolicyOrderedIDs{
				BeforeSystemDefined: pairIDs,
			},
		}
	}

	allowed := make(map[string]struct{}, len(pairIDs))
	for _, id := range pairIDs {
		allowed[id] = struct{}{}
	}

	var beforeIDs []string
	for _, id := range ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined {
		if _, ok := allowed[id]; ok {
			beforeIDs = append(beforeIDs, id)
		}
	}

	var afterIDs []string
	for _, id := range ordering.OrderedFirewallPolicyIDs.AfterSystemDefined {
		if _, ok := allowed[id]; ok {
			afterIDs = append(afterIDs, id)
		}
	}

	used := make(map[string]struct{}, len(beforeIDs)+len(afterIDs))
	for _, id := range beforeIDs {
		used[id] = struct{}{}
	}
	for _, id := range afterIDs {
		used[id] = struct{}{}
	}

	for _, id := range pairIDs {
		if _, ok := used[id]; ok {
			continue
		}
		beforeIDs = append(beforeIDs, id)
	}

	return client.FirewallPolicyOrdering{
		OrderedFirewallPolicyIDs: client.FirewallPolicyOrderedIDs{
			BeforeSystemDefined: beforeIDs,
			AfterSystemDefined:  afterIDs,
		},
	}
}

func (api *mockUniFiAPI) reindexFirewallPolicies(siteID, sourceZoneID, destinationZoneID string) {
	key := firewallPolicyOrderingKey(sourceZoneID, destinationZoneID)
	ordering := api.firewallPolicyOrdering(siteID, sourceZoneID, destinationZoneID)
	api.firewallPolicyOrderings[siteID][key] = ordering

	index := 0
	for _, policyID := range ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined {
		policy, ok := api.firewallPolicies[siteID][policyID]
		if !ok {
			continue
		}
		policy.Index = int64(index)
		api.firewallPolicies[siteID][policyID] = policy
		index++
	}
	for _, policyID := range ordering.OrderedFirewallPolicyIDs.AfterSystemDefined {
		policy, ok := api.firewallPolicies[siteID][policyID]
		if !ok {
			continue
		}
		policy.Index = int64(index)
		api.firewallPolicies[siteID][policyID] = policy
		index++
	}
}

func (api *mockUniFiAPI) handleFirewallZones(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var zones []client.FirewallZone
		for _, zone := range api.firewallZones[siteID] {
			zones = append(zones, zone)
		}
		sort.Slice(zones, func(i, j int) bool {
			return zones[i].ID < zones[j].ID
		})
		writePage(writer, request, zones)
	case http.MethodPost:
		var zone client.FirewallZone
		api.decodeRequest(writer, request, &zone)
		zone.ID = api.newID()
		api.firewallZones[siteID][zone.ID] = zone
		api.writeJSON(writer, http.StatusCreated, zone)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleFirewallZone(writer http.ResponseWriter, request *http.Request, siteID, zoneID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	zone, ok := api.firewallZones[siteID][zoneID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, zone)
	case http.MethodPut:
		var updated client.FirewallZone
		api.decodeRequest(writer, request, &updated)
		updated.ID = zoneID
		api.firewallZones[siteID][zoneID] = updated
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.firewallZones[siteID], zoneID)
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleFirewallPolicies(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var policies []client.FirewallPolicy
		for _, policy := range api.firewallPolicies[siteID] {
			policies = append(policies, policy)
		}
		sort.Slice(policies, func(i, j int) bool {
			if policies[i].Index == policies[j].Index {
				return policies[i].ID < policies[j].ID
			}
			return policies[i].Index < policies[j].Index
		})
		writePage(writer, request, policies)
	case http.MethodPost:
		var policy client.FirewallPolicy
		api.decodeRequest(writer, request, &policy)
		policy.ID = api.newID()
		api.firewallPolicies[siteID][policy.ID] = policy
		if policy.Source != nil && policy.Destination != nil {
			key := firewallPolicyOrderingKey(policy.Source.ZoneID, policy.Destination.ZoneID)
			ordering := api.firewallPolicyOrderings[siteID][key]
			ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined = append(ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined, policy.ID)
			api.firewallPolicyOrderings[siteID][key] = ordering
			api.reindexFirewallPolicies(siteID, policy.Source.ZoneID, policy.Destination.ZoneID)
		}
		api.writeJSON(writer, http.StatusCreated, policy)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleFirewallPolicy(writer http.ResponseWriter, request *http.Request, siteID, policyID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	policy, ok := api.firewallPolicies[siteID][policyID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, policy)
	case http.MethodPut:
		var updated client.FirewallPolicy
		api.decodeRequest(writer, request, &updated)
		oldSourceZoneID := ""
		oldDestinationZoneID := ""
		if policy.Source != nil {
			oldSourceZoneID = policy.Source.ZoneID
		}
		if policy.Destination != nil {
			oldDestinationZoneID = policy.Destination.ZoneID
		}
		newSourceZoneID := ""
		newDestinationZoneID := ""
		if updated.Source != nil {
			newSourceZoneID = updated.Source.ZoneID
		}
		if updated.Destination != nil {
			newDestinationZoneID = updated.Destination.ZoneID
		}
		updated.ID = policyID
		api.firewallPolicies[siteID][policyID] = updated
		if oldSourceZoneID != "" && oldDestinationZoneID != "" && (oldSourceZoneID != newSourceZoneID || oldDestinationZoneID != newDestinationZoneID) {
			key := firewallPolicyOrderingKey(oldSourceZoneID, oldDestinationZoneID)
			ordering := api.firewallPolicyOrderings[siteID][key]
			ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined = removeString(ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined, policyID)
			ordering.OrderedFirewallPolicyIDs.AfterSystemDefined = removeString(ordering.OrderedFirewallPolicyIDs.AfterSystemDefined, policyID)
			api.firewallPolicyOrderings[siteID][key] = ordering
			api.reindexFirewallPolicies(siteID, oldSourceZoneID, oldDestinationZoneID)
		}
		if newSourceZoneID != "" && newDestinationZoneID != "" {
			key := firewallPolicyOrderingKey(newSourceZoneID, newDestinationZoneID)
			ordering := api.firewallPolicyOrderings[siteID][key]
			if oldSourceZoneID != newSourceZoneID || oldDestinationZoneID != newDestinationZoneID {
				ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined = append(ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined, policyID)
			}
			api.firewallPolicyOrderings[siteID][key] = ordering
			api.reindexFirewallPolicies(siteID, newSourceZoneID, newDestinationZoneID)
			updated = api.firewallPolicies[siteID][policyID]
		}
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.firewallPolicies[siteID], policyID)
		if policy.Source != nil && policy.Destination != nil {
			key := firewallPolicyOrderingKey(policy.Source.ZoneID, policy.Destination.ZoneID)
			ordering := api.firewallPolicyOrderings[siteID][key]
			ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined = removeString(ordering.OrderedFirewallPolicyIDs.BeforeSystemDefined, policyID)
			ordering.OrderedFirewallPolicyIDs.AfterSystemDefined = removeString(ordering.OrderedFirewallPolicyIDs.AfterSystemDefined, policyID)
			api.firewallPolicyOrderings[siteID][key] = ordering
			api.reindexFirewallPolicies(siteID, policy.Source.ZoneID, policy.Destination.ZoneID)
		}
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleFirewallPolicyOrdering(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	sourceZoneID := request.URL.Query().Get("sourceFirewallZoneId")
	destinationZoneID := request.URL.Query().Get("destinationFirewallZoneId")
	if sourceZoneID == "" || destinationZoneID == "" {
		writer.WriteHeader(http.StatusBadRequest)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, api.firewallPolicyOrdering(siteID, sourceZoneID, destinationZoneID))
	case http.MethodPut:
		var ordering client.FirewallPolicyOrdering
		api.decodeRequest(writer, request, &ordering)
		key := firewallPolicyOrderingKey(sourceZoneID, destinationZoneID)
		api.firewallPolicyOrderings[siteID][key] = ordering
		api.reindexFirewallPolicies(siteID, sourceZoneID, destinationZoneID)
		api.writeJSON(writer, http.StatusOK, api.firewallPolicyOrderings[siteID][key])
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleTrafficMatchingLists(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var lists []client.TrafficMatchingList
		for _, list := range api.trafficMatchingLists[siteID] {
			lists = append(lists, list)
		}
		sort.Slice(lists, func(i, j int) bool {
			return lists[i].ID < lists[j].ID
		})
		writePage(writer, request, lists)
	case http.MethodPost:
		var list client.TrafficMatchingList
		api.decodeRequest(writer, request, &list)
		list.ID = api.newID()
		api.trafficMatchingLists[siteID][list.ID] = list
		api.writeJSON(writer, http.StatusCreated, list)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleTrafficMatchingList(writer http.ResponseWriter, request *http.Request, siteID, listID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	list, ok := api.trafficMatchingLists[siteID][listID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, list)
	case http.MethodPut:
		var updated client.TrafficMatchingList
		api.decodeRequest(writer, request, &updated)
		updated.ID = listID
		api.trafficMatchingLists[siteID][listID] = updated
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.trafficMatchingLists[siteID], listID)
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleACLRules(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		var rules []client.ACLRule
		for _, rule := range api.aclRules[siteID] {
			rules = append(rules, rule)
		}
		sort.Slice(rules, func(i, j int) bool {
			if rules[i].Index == rules[j].Index {
				return rules[i].ID < rules[j].ID
			}
			return rules[i].Index < rules[j].Index
		})
		writePage(writer, request, rules)
	case http.MethodPost:
		var rule client.ACLRule
		api.decodeRequest(writer, request, &rule)
		rule.ID = api.newID()
		api.aclRules[siteID][rule.ID] = rule
		ordering := api.aclRuleOrderings[siteID]
		ordering.OrderedACLRuleIDs = append(ordering.OrderedACLRuleIDs, rule.ID)
		api.aclRuleOrderings[siteID] = ordering
		api.reindexACLRules(siteID)
		rule = api.aclRules[siteID][rule.ID]
		api.writeJSON(writer, http.StatusCreated, rule)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleACLRule(writer http.ResponseWriter, request *http.Request, siteID, aclRuleID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	rule, ok := api.aclRules[siteID][aclRuleID]
	if !ok {
		writer.WriteHeader(http.StatusNotFound)
		return
	}

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, rule)
	case http.MethodPut:
		var updated client.ACLRule
		api.decodeRequest(writer, request, &updated)
		updated.ID = aclRuleID
		api.aclRules[siteID][aclRuleID] = updated
		api.reindexACLRules(siteID)
		updated = api.aclRules[siteID][aclRuleID]
		api.writeJSON(writer, http.StatusOK, updated)
	case http.MethodDelete:
		delete(api.aclRules[siteID], aclRuleID)
		ordering := api.aclRuleOrderings[siteID]
		ordering.OrderedACLRuleIDs = removeString(ordering.OrderedACLRuleIDs, aclRuleID)
		api.aclRuleOrderings[siteID] = ordering
		api.reindexACLRules(siteID)
		writer.WriteHeader(http.StatusOK)
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (api *mockUniFiAPI) handleACLRuleOrdering(writer http.ResponseWriter, request *http.Request, siteID string) {
	api.mu.Lock()
	defer api.mu.Unlock()

	switch request.Method {
	case http.MethodGet:
		api.writeJSON(writer, http.StatusOK, client.ACLRuleOrdering{
			OrderedACLRuleIDs: api.orderedACLRuleIDs(siteID),
		})
	case http.MethodPut:
		var ordering client.ACLRuleOrdering
		api.decodeRequest(writer, request, &ordering)
		api.aclRuleOrderings[siteID] = ordering
		api.reindexACLRules(siteID)
		api.writeJSON(writer, http.StatusOK, api.aclRuleOrderings[siteID])
	default:
		writer.WriteHeader(http.StatusMethodNotAllowed)
	}
}
