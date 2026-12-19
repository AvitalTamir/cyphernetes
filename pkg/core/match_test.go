package core

import (
	"fmt"
	"testing"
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
