package core

import (
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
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
	p := &discoveryCounter{hardeningProvider: newHardeningProvider(), fail: true}
	q, _ := NewQueryExecutor(p)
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

func TestDiscoveryPerProvider(t *testing.T) {
	executor := func(spec string) *QueryExecutor {
		p, err := manifest.Parse([]byte("apiVersion: v1\nkind: ServiceAccount\nmetadata: {name: runner}\n---\napiVersion: v1\nkind: Pod\nmetadata: {name: job}\nspec: " + spec))
		if err != nil {
			t.Fatal(err)
		}
		q, _ := NewQueryExecutor(p)
		return q
	}
	with, without := executor("{serviceAccountName: runner}"), executor("{}")
	result := executeTestQuery(t, with, "MATCH (p:Pod)->(a:ServiceAccount) RETURN a.metadata.name")
	assertFirstValue(t, result, "a", "name", "runner")
	const query = "MATCH (p:Pod)->(other) RETURN other.metadata.name"
	for _, q := range []*QueryExecutor{with, without, with} {
		result := executeTestQuery(t, q, query)
		kinds, err := q.RelatedKinds("Pod")
		if err != nil || slices.Contains(kinds, "serviceaccounts") != (q == with) {
			t.Fatalf("neighbors %v: %v", kinds, err)
		}
		desc, err := q.Describe("Pod")
		if err != nil || slices.ContainsFunc(desc.Relationships, func(r PlannedRelationship) bool {
			return r.Right == "serviceaccounts"
		}) != (q == with) {
			t.Fatalf("description %v: %v", desc, err)
		}
		if (len(result.Graph.Edges) == 1) != (q == with) {
			t.Fatalf("unexpected discovered relationships %v", result.Graph)
		}
	}
}
