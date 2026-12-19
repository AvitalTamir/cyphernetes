package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

type readCounter struct {
	*hardeningProvider
	reads int
}

func (p *readCounter) GetK8sResources(kind, field, label, namespace string) (interface{}, error) {
	p.reads++
	return p.hardeningProvider.GetK8sResources(kind, field, label, namespace)
}

func TestMissingPodsAcrossNamespaces(t *testing.T) {
	p := &readCounter{hardeningProvider: newHardeningProvider()}
	p.resources["Service"] = nil
	for i := 0; i < 100; i++ {
		p.resources["Service"] = append(p.resources["Service"], testService(fmt.Sprintf("web-%d", i), "prod", "web"))
	}
	p.resources["Pod"] = []map[string]interface{}{testPod("web-1", "dev", "web", 1)}
	q, _ := NewQueryExecutor(p)
	ast, err := ParseQuery("MATCH (s:Service) WHERE NOT (s)->(:Pod) RETURN s.metadata.name LIMIT 1")
	if err != nil {
		t.Fatal(err)
	}
	result, err := q.Execute(ast, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.reads != 2 || len(result.Graph.Nodes) != 1 || result.Graph.Nodes[0].Key() != "Service/prod/web-0" {
		t.Fatalf("expected one prod service and two reads, got %v and %d reads", result, p.reads)
	}
}

func TestMatchPagesFollowEdges(t *testing.T) {
	p := newHardeningProvider()
	p.resources["Pod"] = []map[string]interface{}{
		testPod("web-1", "default", "a", 1), testPod("web-2", "default", "a", 2), testPod("db-1", "default", "b", 3),
	}
	q, _ := NewQueryExecutor(p)
	query := "MATCH (d:Deployment)->(s:Service)->(pod:Pod) RETURN d.metadata.name AS deploy, pod.metadata.name AS backend "
	for _, paging := range []string{"SKIP 1 LIMIT 1", "ORDER BY backend DESC LIMIT 1", "ORDER BY pod.metadata.name DESC LIMIT 1"} {
		result := executeTestQuery(t, q, query+paging)
		assertFirstValue(t, result, "d", "deploy", "deploy-a")
		assertFirstValue(t, result, "pod", "backend", "web-2")
		if len(result.Graph.Edges) != 2 || len(result.Graph.Nodes) != 3 ||
			result.Graph.Edges[1].From != "Pod/default/web-2" || result.Graph.Edges[1].To != "Service/default/svc-a" {
			t.Fatalf("expected only the selected path, got %#v", result.Graph)
		}
	}
	result := executeTestQuery(t, q, query+"LIMIT 0")
	if len(result.Graph.Nodes) != 0 || len(result.Graph.Edges) != 0 || len(result.Data["pod"].([]interface{})) != 0 {
		t.Fatalf("LIMIT 0 returned %v", result)
	}
	executeTestQuery(t, q, "MATCH (s:Service)->(pod:Pod) DELETE s")
	if len(p.deletes) != 2 {
		t.Fatalf("expected each matched Service once, got %v", p.deletes)
	}
}

func TestIncompletePathDoesNotLeakEdges(t *testing.T) {
	p := newHardeningProvider()
	p.resources["Pod"] = nil
	q, _ := NewQueryExecutor(p)
	result := executeTestQuery(t, q, "MATCH (d:Deployment)->(s:Service)->(p:Pod) RETURN d, s, p")
	if len(result.Graph.Nodes)+len(result.Graph.Edges) != 0 {
		t.Fatalf("incomplete path in graph: %v", result.Graph)
	}
}

func TestRepeatedVariableSelector(t *testing.T) {
	p := newHardeningProvider()
	q, _ := NewQueryExecutor(p)
	const match = `MATCH (s:Service)->(p:Pod), (s:Service {name: "svc-b"})->(d:Deployment) `
	ast, err := ParseReadOnly(match + "RETURN s")
	if err != nil {
		t.Fatal(err)
	}
	if plan, err := q.Explain(ast); err != nil || plan.Steps[0].Nodes[0].FieldSelector != "metadata.name=svc-b" {
		t.Fatalf("plan %v, err %v", plan, err)
	}
	executeTestQuery(t, q, match+"DELETE s")
	if len(p.deletes) != 1 || p.deletes[0] != "Service/default/svc-b" {
		t.Fatalf("unexpected deletes %v", p.deletes)
	}
}

func TestRejectConflictingKindsBeforeExpansion(t *testing.T) {
	p := newHardeningProvider()
	q, _ := NewQueryExecutor(p)
	const pattern = "MATCH (s:Service)->(x), (s:Deployment) "
	for _, clause := range []string{"RETURN x", "DELETE x"} {
		ast, err := ParseQuery(pattern + clause)
		if err != nil {
			t.Fatal(err)
		}
		if clause == "RETURN x" {
			if _, err := q.Explain(ast); err == nil || !strings.Contains(err.Error(), "conflicting kinds") {
				t.Fatalf("expected conflicting kinds in plan, got %v", err)
			}
		}
		if _, err := q.Execute(ast, "default"); err == nil || !strings.Contains(err.Error(), "conflicting kinds") || len(p.deletes) > 0 {
			t.Fatalf("expected conflict before execution, got %v, deletes %v", err, p.deletes)
		}
	}
}

func TestStableWatchResults(t *testing.T) {
	p, err := manifest.Load("../../docs/static/playground/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	for _, query := range []string{
		"MATCH (s:Service)->(p:Pod)->(s2:Service) RETURN s.metadata.name",
		"MATCH (s:Service)->(other) RETURN other.metadata.name",
	} {
		ast, err := ParseReadOnly(query)
		if err != nil {
			t.Fatal(err)
		}
		want, err := q.Execute(ast, "shop")
		if err != nil || len(want.Graph.Edges) == 0 {
			t.Fatalf("empty query result %v, err %v", want, err)
		}
		for range 10 {
			if got, err := q.Execute(ast, "shop"); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("unchanged query %q returned %v then %v, err %v", query, want, got, err)
			}
		}
	}
}

type recordCustomCreate struct {
	*manifest.Provider
	created string
}

func (p *recordCustomCreate) CreateK8sResource(kind, name, _ string, _ any, _ bool) error {
	p.created = kind + "/" + name
	return nil
}

func TestGraphKeepsSameKindInDifferentGroups(t *testing.T) {
	p, err := manifest.Parse([]byte(`
apiVersion: foo.example/v1
kind: Policy
metadata: {name: gate}
---
apiVersion: bar.example/v1
kind: Policy
metadata: {name: gate}
`))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	result := executeTestQuery(t, q, "MATCH (a:policies.foo.example), (b:policies.bar.example) RETURN a, b")
	if len(result.Graph.Nodes) != 2 || result.Graph.Nodes[0].Key() != "Policy.bar.example/default/gate" || result.Graph.Nodes[1].Key() != "Policy.foo.example/default/gate" {
		t.Fatalf("expected two distinct policies, got %v", result.Graph)
	}
}

func TestServiceInCustomGroup(t *testing.T) {
	p, err := manifest.Parse([]byte(`
apiVersion: v1
kind: Service
metadata: {name: web}
---
apiVersion: foo.example/v1
kind: Service
metadata: {name: web}
spec: {selector: {app: web}}
---
apiVersion: v1
kind: Pod
metadata: {name: backend, labels: {app: web}}
`))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	result := executeTestQuery(t, q, "MATCH (s:services.foo.example)-[*1]->(p:Pod) RETURN p")
	if len(result.Graph.Edges) != 0 {
		t.Fatalf("custom Service inherited core edges %v", result.Graph)
	}
	result = executeTestQuery(t, q, "MATCH (s:services.foo.example), (c:core.services) RETURN s, c")
	if len(result.Graph.Nodes) != 2 {
		t.Fatalf("expected both Services, got %v", result.Graph)
	}

	result = executeTestQuery(t, q, `MATCH (s:Service), (s:svc {name: "web", namespace: "default"}), (s:core.services {namespace: "default", name: "web"}) RETURN s`)
	if len(result.Graph.Nodes) != 1 || result.Graph.Nodes[0].Kind != "Service" {
		t.Fatalf("aliases did not resolve to one Service: %v", result.Graph)
	}
	ast, err := ParseQuery("MATCH (s:core.services), (s:services.foo.example) DELETE s")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Execute(ast, "default"); err == nil || !strings.Contains(err.Error(), "conflicting kinds") {
		t.Fatalf("expected conflicting kinds, got %v", err)
	}

	recorder := &recordCustomCreate{Provider: p}
	q, _ = NewQueryExecutor(recorder)
	q.discovery.base = []RelationshipRule{{
		KindA: "services.foo.example", KindB: "pods", Relationship: "CUSTOM",
		MatchCriteria: []MatchCriterion{{FieldA: "$.metadata.name", FieldB: "$.metadata.name", ComparisonType: ExactMatch}},
	}}
	executeTestQuery(t, q, "MATCH (p:Pod) CREATE (p)->(s:services.foo.example)")
	if recorder.created != "services.foo.example/backend" {
		t.Fatal(recorder.created)
	}
	executeTestQuery(t, q, "MATCH (s:services.foo.example) CREATE (s)->(p:Pod)")
	if recorder.created != "Pod/web" {
		t.Fatal(recorder.created)
	}
}
