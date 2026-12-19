package core

import (
	"strings"
	"testing"
)

func TestOptionalMatchKeepsMissingRows(t *testing.T) {
	p := newHardeningProvider()
	p.resources["Pod"] = []map[string]any{
		testPod("first", "default", "a", 1), testPod("second", "default", "a", 1),
		testPod("elsewhere", "other", "b", 1),
	}
	q, _ := NewQueryExecutor(p)
	const query = "MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod) RETURN s.metadata.name, p.metadata.name ORDER BY s.metadata.name"
	result := executeTestQuery(t, q, query)
	services := result.Data["s"].([]any)
	pods := result.Data["p"].([]any)
	if len(services) != 3 || len(pods) != 3 || services[1].(map[string]any)["name"] != "svc-a" || pods[2] != nil || services[2].(map[string]any)["name"] != "svc-b" {
		t.Fatalf("incorrect optional rows %v", result)
	}
	if len(result.Graph.Nodes) != 4 || len(result.Graph.Edges) != 2 {
		t.Fatal(result.Graph)
	}
	ast, err := ParseReadOnly(query + " SKIP 2 LIMIT 1")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	result, err = q.Execute(ast, "", WithPaths(&paths))
	if err != nil || len(paths) != 1 || paths[0] != "Service/default/svc-b" || len(result.Graph.Edges) != 0 || result.Data["p"].([]any)[0] != nil {
		t.Fatalf("page %v paths %v err %v", result, paths, err)
	}
	plan, err := q.Explain(ast)
	if err != nil || len(plan.Steps) != 3 || plan.Steps[1].Clause != "OPTIONAL MATCH" {
		t.Fatalf("plan %v err %v", plan, err)
	}
}

func TestOptionalMatchWholePath(t *testing.T) {
	p := newHardeningProvider()
	p.resources["Pod"] = nil
	q, _ := NewQueryExecutor(p)
	for _, pattern := range []string{
		"OPTIONAL MATCH (d)->(s:Service)->(p:Pod)",
		"OPTIONAL MATCH (d)->(s:Service) OPTIONAL MATCH (s)->(p:Pod)",
	} {
		result := executeTestQuery(t, q, "MATCH (d:Deployment) "+pattern+" RETURN d.metadata.name, s.metadata.name, p.metadata.name")
		steps := strings.Count(pattern, "OPTIONAL")
		if (result.Data["s"].([]any)[0] == nil) != (steps == 1) || result.Data["p"].([]any)[0] != nil || len(result.Graph.Edges) != 2*(steps-1) {
			t.Fatalf("%s returned %v", pattern, result)
		}
	}
	p.resources["Service"] = nil
	result := executeTestQuery(t, q, "MATCH (d:Deployment) OPTIONAL MATCH (d)->(s:Service) OPTIONAL MATCH (s)->(p:Pod) RETURN d, s, p")
	if result.Data["p"].([]any)[0] != nil || len(result.Graph.Edges) != 0 {
		t.Fatal(result)
	}
}

func TestPlanBoundedPath(t *testing.T) {
	q, _ := NewQueryExecutor(&metadataOnly{newHardeningProvider()})
	ast, err := ParseReadOnly("MATCH (s:Service)-[*1..3]->(p:Pod) RETURN p")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := q.Explain(ast)
	if err != nil {
		t.Fatal(err)
	}
	path := plan.Steps[0].Relationships[0]
	if path.MinHops != 1 || path.MaxHops != 3 {
		t.Fatal(path)
	}
}
