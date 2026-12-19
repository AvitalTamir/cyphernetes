package core

import (
	"fmt"
	"maps"
	"sync"
)

// Providers that support OpenAPI v3 can fetch one group/version at a time.
type kindSchemas interface {
	GetOpenAPIResourceSpecsForKind(string) (map[string][]string, error)
}

type discovery struct {
	mu    sync.Mutex
	base  []RelationshipRule
	pairs map[[2]string][]RelationshipRule
	full  []RelationshipRule
}

// EnsureRelationships loads every API group's rules for kindless patterns and
// explicit rule listings. A failed request may be retried on the next query.
func (q *QueryExecutor) EnsureRelationships() error {
	d := q.discovery
	if d == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.full != nil {
		return nil
	}
	specs, err := q.GetOpenAPIResourceSpecs()
	if err != nil {
		return err
	}
	d.full = indexRelationships(specs, q.provider, d.base)
	return nil
}

// Prefer explicit rules consistently, even after an unrelated wildcard query.
// For an unknown pair either side can hold the reference to the other.
func (q *QueryExecutor) rulesForPair(left, right string) ([]RelationshipRule, error) {
	d := q.discovery
	if d == nil {
		return findRelationshipRulesBetweenKinds(left, right), nil
	}
	if rules := matchingRulesFor(d.base, left, right); len(rules) > 0 {
		return rules, nil
	}
	scoped, ok := q.provider.(kindSchemas)
	if !ok {
		if err := q.EnsureRelationships(); err != nil {
			return nil, err
		}
		return matchingRulesFor(d.full, left, right), nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	// Full discovery may have skipped an unavailable group. Retry that
	// pair directly if the full index has no match.
	if rules := matchingRulesFor(d.full, left, right); len(rules) > 0 {
		return rules, nil
	}
	key := [2]string{min(left, right), max(left, right)}
	if rules, found := d.pairs[key]; found {
		return rules, nil
	}
	specs := make(map[string][]string)
	for _, kind := range key {
		group, err := scoped.GetOpenAPIResourceSpecsForKind(kind)
		if err != nil {
			return nil, fmt.Errorf("loading schema for %s: %w", kind, err)
		}
		maps.Copy(specs, group)
	}
	rules := matchingRulesFor(inferRelationships(specs, q.provider, nil), left, right)
	if d.pairs == nil {
		d.pairs = make(map[[2]string][]RelationshipRule)
	}
	d.pairs[key] = rules
	return rules, nil
}
