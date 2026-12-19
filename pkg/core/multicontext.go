package core

import (
	"fmt"
)

func ExecuteMultiContextQuery(ast *Expression, namespace string, opts ...ExecuteOption) (QueryResult, error) {
	if len(ast.Contexts) == 0 {
		return QueryResult{}, fmt.Errorf("no contexts provided for multi-context query")
	}

	// Initialize combined results
	combinedResults := QueryResult{
		Data: make(map[string]interface{}),
		Graph: Graph{
			Nodes: []Node{},
			Edges: []Edge{},
		},
	}

	// Apply the context prefix to output only. Rewriting the parsed query loses
	// subpatterns and can turn context names into invalid variable names.
	executionConfigMu.Lock()
	if AllNamespaces {
		namespace = ""
		AllNamespaces = false
	}
	executionConfigMu.Unlock()
	for _, context := range ast.Contexts {
		executor, err := GetContextQueryExecutor(context)
		if err != nil {
			return combinedResults, fmt.Errorf("error getting executor for context %s: %v", context, err)
		}

		result, err := executor.Execute(&Expression{Clauses: ast.Clauses}, namespace, opts...)
		if err != nil {
			return combinedResults, fmt.Errorf("error executing query in context %s: %v", context, err)
		}

		// Merge results
		for k, v := range result.Data {
			combinedResults.Data[context+"_"+k] = v
		}
		for i := range result.Graph.Nodes {
			result.Graph.Nodes[i].Context = context
			result.Graph.Nodes[i].Id = context + "_" + result.Graph.Nodes[i].Id
		}
		for i := range result.Graph.Edges {
			edge := &result.Graph.Edges[i]
			edge.From = context + "/" + edge.From
			edge.To = context + "/" + edge.To
		}
		combinedResults.Graph.Nodes = append(combinedResults.Graph.Nodes, result.Graph.Nodes...)
		combinedResults.Graph.Edges = append(combinedResults.Graph.Edges, result.Graph.Edges...)
	}

	return combinedResults, nil
}
