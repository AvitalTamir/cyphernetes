package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

func TestVariablePaths(t *testing.T) {
	p, err := manifest.Load("../../examples/trace/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	const prefix = "Ingress/production/shop -> Service/production/checkout -> "
	const short = prefix + "Pod/production/checkout-1"
	const long = prefix + "EndpointSlice/production/checkout-abcd -> Pod/production/checkout-1"
	for _, tc := range []struct {
		hops, page string
		paths      []string
		edges      int
	}{
		{"1", "", nil, 0},
		{"1..2", "", []string{short}, 2},
		{"3", "", []string{long}, 3},
		{"1..3", "", []string{short, long}, 4},
		{"1..3", "SKIP 1 LIMIT 1", []string{long}, 3},
	} {
		ast, err := ParseReadOnly("MATCH (i:Ingress)-[*" + tc.hops + "]->(p:Pod) RETURN i.metadata.name, p.metadata.name " + tc.page)
		if err != nil {
			t.Fatal(err)
		}
		var paths []string
		result, err := q.Execute(ast, "production", WithPaths(&paths), WithEvidence())
		if err != nil || !slices.Equal(paths, tc.paths) || len(result.Graph.Edges) != tc.edges {
			t.Fatalf("%s %s: paths %v graph %v err %v", tc.hops, tc.page, paths, result.Graph, err)
		}
		if len(result.Data) != 2 || len(result.Data["p"].([]any)) != min(1, len(paths)) {
			t.Fatalf("expected distinct endpoints only: %v", result.Data)
		}
		for _, edge := range result.Graph.Edges {
			if edge.Evidence == "" {
				t.Fatal(edge)
			}
		}
		if tc.edges >= 3 && (len(result.Graph.Nodes) != 4 || result.Graph.Nodes[0].Kind != "EndpointSlice") {
			t.Fatalf("missing intermediate nodes: %v", result.Graph)
		}
	}
}

func TestVariablePathsRejectCycles(t *testing.T) {
	p, err := manifest.Parse([]byte(`
apiVersion: v1
kind: Service
metadata: {name: a}
spec: {selector: {app: shop}}
---
apiVersion: v1
kind: Service
metadata: {name: b}
spec: {selector: {app: shop}}
---
apiVersion: v1
kind: Pod
metadata: {name: shop, labels: {app: shop}}
`))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	result := executeTestQuery(t, q, `MATCH (s:Service {name: "a"})-[*2]->(other:Service) RETURN other.metadata.name`)
	if len(result.Data["other"].([]any)) != 1 || len(result.Graph.Nodes) != 3 {
		t.Fatal(result)
	}
	assertFirstValue(t, result, "other", "name", "b")
}

func TestVariablePathsRegisteredRules(t *testing.T) {
	p, err := manifest.Load("../../examples/trace/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	q.discovery = &discovery{base: append(slices.Clone(GetRelationshipRules()), RelationshipRule{
		KindA: "events", KindB: "pods", Relationship: "POD_EVENT",
		MatchCriteria: []MatchCriterion{{FieldA: "$.involvedObject.name", FieldB: "$.metadata.name", ComparisonType: ExactMatch}},
	})}
	ast, err := ParseReadOnly("MATCH (s:Service)-[*2]->(e:Event) RETURN e.metadata.name")
	if err != nil {
		t.Fatal(err)
	}
	result, err := q.Execute(ast, "production")
	if err != nil || len(result.Graph.Edges) != 2 || result.Graph.Edges[1].Type != "POD_EVENT" || q.discovery.full != nil {
		t.Fatalf("expected registered rule without full discovery, got %v, %v", result, err)
	}
}

type pathProvider struct {
	*manifest.Provider
	reads map[string]int
	deny  string
}

func (p *pathProvider) GetK8sResources(kind, field, label, namespace string) (any, error) {
	gvr, err := p.FindGVR(kind)
	if err != nil {
		return nil, err
	}
	p.reads[gvr.Resource]++
	if namespace != "production" || gvr.Resource == p.deny {
		return nil, fmt.Errorf("forbidden %s in %s", kind, namespace)
	}
	return p.Provider.GetK8sResources(kind, field, label, namespace)
}

func TestVariablePathReads(t *testing.T) {
	fixture, err := manifest.Load("../../examples/trace/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := &pathProvider{Provider: fixture, reads: make(map[string]int)}
	q, _ := NewQueryExecutor(p)
	ast, err := ParseReadOnly("MATCH (i:Ingress)-[*1..3]->(p:Pod) RETURN p")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Execute(ast, "production"); err != nil {
		t.Fatal(err)
	}
	if p.reads["services"] != 1 || p.reads["endpointslices"] != 1 || p.reads["namespaces"]+p.reads["secrets"]+p.reads["jobs"] != 0 {
		t.Fatalf("unexpected reads: %v", p.reads)
	}
	p.deny = "endpointslices"
	if _, err := q.Execute(ast, "production"); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("expected denied list instead of a partial path result, got %v", err)
	}
}

func densePathExecutor(t *testing.T, services, pods int) *QueryExecutor {
	t.Helper()
	var docs strings.Builder
	for i := range services {
		fmt.Fprintf(&docs, "---\napiVersion: v1\nkind: Service\nmetadata: {name: s%d}\nspec: {selector: {app: shop}}\n", i)
	}
	for i := range pods {
		fmt.Fprintf(&docs, "---\napiVersion: v1\nkind: Pod\nmetadata: {name: p%02d, labels: {app: shop}}\n", i)
	}
	p, err := manifest.Parse([]byte(docs.String()))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	return q
}

func TestVariablePathDensePage(t *testing.T) {
	// One million potential pairs, but a single source fills the page.
	q := densePathExecutor(t, 1000, 1000)
	result := executeTestQuery(t, q, "MATCH (s:Service)-[*1]->(p:Pod) RETURN p.metadata.name LIMIT 1")
	if len(result.Graph.Edges) != 1 {
		t.Fatal("expected one path")
	}
}

func TestVariablePathLimit(t *testing.T) {
	// Four Services selecting the same 15 Pods produce 65,520 five-hop paths.
	q := densePathExecutor(t, 4, 15)
	const deep = "MATCH (s:Service)-[*5]->(p:Pod) RETURN p.metadata.name AS name"
	result := executeTestQuery(t, q, deep+" SKIP 1 LIMIT 1")
	if len(result.Graph.Edges) != 5 {
		t.Fatalf("expected one path, got %v", result.Graph)
	}
	ast, err := ParseReadOnly(deep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Execute(ast, "default"); err == nil || !strings.Contains(err.Error(), "path traversal exceeded") {
		t.Fatalf("expected a traversal error, got %v", err)
	}

	const short = "MATCH (s:Service)-[*1]->(p:Pod) RETURN "
	result = executeTestQuery(t, q, short+"p.metadata.name AS name ORDER BY name DESC LIMIT 1")
	assertFirstValue(t, result, "p", "name", "p14")
	result = executeTestQuery(t, q, short+"COUNT {p} AS total LIMIT 1")
	if result.Data["aggregate"].(map[string]any)["total"] != 15 {
		t.Fatalf("LIMIT truncated aggregate: %v", result.Data)
	}
}
