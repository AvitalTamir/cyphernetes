package core

import (
	"errors"
	"slices"
	"sync"
	"testing"
)

type discoveryCounter struct {
	*hardeningProvider
	kinds []string
	full  int
	fail  bool
}

func (p *discoveryCounter) GetOpenAPIResourceSpecsForKind(kind string) (map[string][]string, error) {
	p.kinds = append(p.kinds, kind)
	if p.fail {
		return nil, errors.New("unavailable")
	}
	return map[string][]string{"io.k8s.api.core.v1.Pod": {"spec.secretName"}}, nil
}
func (p *discoveryCounter) GetOpenAPIResourceSpecs() (map[string][]string, error) {
	p.full++
	if p.fail {
		return nil, errors.New("unavailable")
	}
	return map[string][]string{"io.k8s.api.core.v1.Pod": {"spec.secretName"}}, nil
}

func TestLazyDiscovery(t *testing.T) {
	oldRules, oldKinds := relationshipRules, potentialKindsCache
	defer func() { relationshipRules, potentialKindsCache = oldRules, oldKinds }()
	p := &discoveryCounter{hardeningProvider: newHardeningProvider(), fail: true}
	q, _ := NewQueryExecutor(p)
	q.discovery = &discovery{base: GetRelationshipRules()}
	executeTestQuery(t, q, "MATCH (s:Service) WHERE NOT (s)->(:Pod) RETURN s.metadata.name")
	executeTestQuery(t, q, "MATCH (s:Service)->(p:Pod) RETURN p.metadata.name")
	if p.full != 0 || len(p.kinds) != 0 {
		t.Fatal("built-in queries fetched OpenAPI")
	}
	if _, err := q.relationshipRule("pods", "secrets"); err == nil {
		t.Fatal("schema error hidden")
	}
	p.fail = false
	p.kinds = nil
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rule, err := q.relationshipRule("secrets", "pods")
			if err != nil || rule.MatchCriteria[0].FieldA != "$.spec.secretName" {
				t.Errorf("rule=%+v err=%v", rule, err)
			}
		}()
	}
	wg.Wait()
	if _, err := q.relationshipRule("pods", "secrets"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.kinds, []string{"pods", "secrets"}) || p.full != 0 {
		t.Fatalf("calls %v, full %d", p.kinds, p.full)
	}
	if _, err := q.Describe("Pod"); err != nil || p.full != 0 {
		t.Fatalf("describe: %v, full calls %d", err, p.full)
	}
	p.fail = true
	if err := q.EnsureRelationships(); err == nil {
		t.Fatal("expected failed discovery")
	}
	p.fail = false
	for range 2 {
		if err := q.EnsureRelationships(); err != nil {
			t.Fatal(err)
		}
	}
	if p.full != 2 {
		t.Fatalf("full discovery attempted %d times", p.full)
	}
	if _, err := q.relationshipRule("pods", "secrets"); err != nil {
		t.Fatal(err)
	}
}
