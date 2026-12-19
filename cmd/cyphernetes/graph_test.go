package main

import (
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/core"
)

func TestDrawGraph(t *testing.T) {
	graph := core.Graph{
		Nodes: []core.Node{
			{Id: "p", Kind: "Pod", Name: "api", Namespace: "dev", Context: "east"},
			{Id: "p", Kind: "Pod", Name: "api", Namespace: "prod", Context: "east"},
			{Id: "p", Kind: "Pod", Name: "api", Namespace: "dev", Context: "west"},
			{Id: "s", Kind: "Service", Name: "api", Namespace: "dev", Context: "east"},
		},
		Edges: []core.Edge{
			{From: "east/Pod/dev/api", To: "east/Service/dev/api", Type: "EXPOSE"},
			{From: "east/Pod/dev/api", To: "missing", Type: "EXPOSE"},
		},
	}
	// A macro can run overlapping queries.
	merged := mergeGraphs(graph, graph)
	const isolated = "east/Pod/prod/api\nwest/Pod/dev/api\n"
	if got := drawGraph(merged, true); got != "east/Pod/dev/api --[EXPOSE]--> east/Service/dev/api\n"+isolated {
		t.Errorf("unexpected horizontal graph:\n%s", got)
	}
	if got := drawGraph(merged, false); got != "east/Pod/dev/api\n  | EXPOSE\n  v\neast/Service/dev/api\n\n"+isolated {
		t.Errorf("unexpected vertical graph:\n%s", got)
	}
}
