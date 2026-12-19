package main

import (
	"fmt"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/core"
)

func mergeGraphs(graph core.Graph, newGraph core.Graph) core.Graph {
	graph.Nodes = append(graph.Nodes, newGraph.Nodes...)
	graph.Edges = append(graph.Edges, newGraph.Edges...)
	return graph
}

// Render locally so the cluster's resource names and relationships stay private.
func drawGraph(graph core.Graph, leftToRight bool) string {
	var out strings.Builder
	nodes := make(map[string]bool)
	for _, node := range graph.Nodes {
		nodes[node.Key()] = true
	}

	// A macro may include the same nodes and edges in multiple statements.
	connected := make(map[string]bool)
	seen := make(map[[3]string]bool)
	for _, edge := range graph.Edges {
		key := [3]string{edge.From, edge.To, edge.Type}
		if !nodes[edge.From] || !nodes[edge.To] || seen[key] {
			continue
		}
		seen[key] = true
		connected[edge.From], connected[edge.To] = true, true
		if leftToRight {
			fmt.Fprintf(&out, "%s --[%s]--> %s\n", edge.From, edge.Type, edge.To)
		} else {
			fmt.Fprintf(&out, "%s\n  | %s\n  v\n%s\n\n", edge.From, edge.Type, edge.To)
		}
	}
	for _, node := range graph.Nodes {
		key := node.Key()
		if !connected[key] {
			fmt.Fprintln(&out, key)
			connected[key] = true
		}
	}
	return out.String()
}
