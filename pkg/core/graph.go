package core

import (
	"slices"
	"strings"
)

// Key identifies a graph resource, independently of its query variable.
func (n Node) Key() string {
	key := n.Name
	if n.Namespace != "" {
		key = n.Namespace + "/" + key
	}
	key = n.Kind + "/" + key
	if n.Context != "" {
		key = n.Context + "/" + key
	}
	return key
}

func resourceNode(alias string, resource map[string]interface{}) (Node, error) {
	metadata, err := getResourceMetadata(resource)
	if err != nil {
		return Node{}, err
	}
	name, err := getResourceName(metadata)
	if err != nil {
		return Node{}, err
	}
	kind, err := getResourceKind(resource)
	if err != nil {
		return Node{}, err
	}
	if version, ok := resource["apiVersion"].(string); ok {
		if group, _, grouped := strings.Cut(version, "/"); grouped {
			if expected, builtin := builtinGroups[kind]; builtin && expected != group {
				kind += "." + group
			}
		}
	}
	ns, _ := metadata["namespace"].(string)
	return Node{Id: alias, Kind: kind, Name: name, Namespace: ns}, nil
}

func buildGraph(rows []matchRow) Graph {
	out := Graph{Nodes: []Node{}, Edges: []Edge{}}
	nodes := make(map[string]Node)
	edges := make(map[Edge]bool)
	for _, row := range rows {
		for _, binding := range row.nodes {
			key := binding.Key()
			if previous, ok := nodes[key]; !ok || binding.Id < previous.Id {
				nodes[key] = binding.Node
			}
		}
		for _, edge := range row.edges {
			if !edges[edge] {
				edges[edge] = true
				out.Edges = append(out.Edges, edge)
				edge.From, edge.To = edge.To, edge.From
				edges[edge] = true
			}
		}
	}
	for _, node := range nodes {
		out.Nodes = append(out.Nodes, node)
	}
	slices.SortFunc(out.Nodes, func(a, b Node) int { return strings.Compare(a.Key(), b.Key()) })
	return out
}

func getNamespaceName(metadata map[string]interface{}) string {
	namespace, ok := metadata["namespace"].(string)
	if !ok {
		namespace = "default"
	}
	return namespace
}

func getTargetK8sResourceName(resourceTemplate map[string]interface{}, resourceName string, foreignName string) string {
	// We'll use these in order of preference:
	// 1. The .name or .metadata.name specified in the resource template
	// 2. The name of the kubernetes resource represented by the foreign node
	// 3. The name of the node
	name := ""
	if foreignName != "" {
		name = foreignName
	} else if resourceTemplate["name"] != nil {
		name = resourceTemplate["name"].(string)
	} else if resourceTemplate["metadata"] != nil && resourceTemplate["metadata"].(map[string]interface{})["name"] != nil {
		name = resourceTemplate["metadata"].(map[string]interface{})["name"].(string)
	} else {
		name = resourceName
	}
	return name
}
