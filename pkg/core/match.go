package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Keep the objects in a path together until sorting and pagination are done.
// Different paths can share a binding (one Service can select many Pods).
type binding struct {
	Node
	resource map[string]interface{}
	index    int // position in the projected data for this variable
}

type matchRow struct {
	nodes map[string]*binding
	edges []Edge
}

func (row matchRow) path() string {
	var path strings.Builder
	last := ""
	for _, edge := range row.edges {
		if last != edge.To {
			if path.Len() > 0 {
				path.WriteString(", ")
			}
			path.WriteString(edge.To)
		}
		path.WriteString(" -> ")
		path.WriteString(edge.From)
		last = edge.From
	}
	if path.Len() == 0 {
		for _, node := range row.nodes {
			return node.Key()
		}
	}
	return path.String()
}

func (q *QueryExecutor) validateMatchKinds(c *MatchClause) error {
	kinds := make(map[string]string)
	for _, node := range c.Nodes {
		props := node.ResourceProperties
		if first, ok := kinds[props.Name]; ok && first != props.Kind {
			a, err := q.findGVR(first)
			if err != nil {
				return err
			}
			b, err := q.findGVR(props.Kind)
			if err != nil {
				return err
			}
			if a != b {
				return fmt.Errorf("variable %q has conflicting kinds", props.Name)
			}
		}
		kinds[props.Name] = props.Kind
	}
	return nil
}

func (q *QueryExecutor) match(c *MatchClause, state *executionState) error {
	if err := q.validateMatchKinds(c); err != nil {
		return err
	}
	state.matchNodes = c.Nodes
	objects := make(map[Node]*binding)
	visited := make(map[string]bool)
	for _, pattern := range c.Nodes {
		props := pattern.ResourceProperties
		if props.Kind == "" {
			kinds, err := q.potentialKinds(c.Relationships)
			if err != nil || len(kinds) != 1 {
				return fmt.Errorf("unable to determine kind for node %q", props.Name)
			}
			props.Kind = kinds[0]
		}
		if _, ok := state.getResources(props.Name); !ok {
			if err := getNodeResources(pattern, q, c.ExtraFilters, state); err != nil {
				return fmt.Errorf("error getting node resources: %w", err)
			}
		}
		resources, _ := state.getResources(props.Name)
		for _, resource := range resources {
			node, err := resourceNode(props.Name, resource)
			if err != nil {
				return err
			}
			objects[node] = &binding{Node: node, resource: resource, index: -1}
		}
	}

	if len(c.Relationships) == 1 && c.Relationships[0].MaxHops > 0 {
		rows, err := q.variablePaths(c.Relationships[0], state, objects)
		if err != nil {
			return err
		}
		state.rows = rows
		state.project(c.Nodes)
		return nil
	}

	// Separate patterns have independent rows. Within each connected pattern,
	// extend the rows by joining on the already bound end of each relationship.
	pending := slices.Clone(c.Relationships)
	for _, pattern := range c.Nodes {
		start := pattern.ResourceProperties.Name
		if visited[start] {
			continue
		}
		visited[start] = true
		var rows []matchRow
		resources, _ := state.getResources(start)
		for _, resource := range resources {
			n, _ := resourceNode(start, resource)
			rows = append(rows, matchRow{nodes: map[string]*binding{start: objects[n]}})
		}
		for {
			i := slices.IndexFunc(pending, func(rel *Relationship) bool {
				return visited[rel.LeftNode.ResourceProperties.Name] || visited[rel.RightNode.ResourceProperties.Name]
			})
			if i < 0 {
				break
			}
			rel := pending[i]
			pending = slices.Delete(pending, i, i+1)
			pairs, typ, err := q.matchRelationship(rel, state)
			if err != nil {
				return err
			}
			l, r := rel.LeftNode.ResourceProperties.Name, rel.RightNode.ResourceProperties.Name
			anchor := l
			if !visited[l] {
				anchor = r
			}
			byAnchor := make(map[*binding][]matchRow)
			for _, pair := range pairs {
				ln, _ := resourceNode(l, pair.Left)
				rn, _ := resourceNode(r, pair.Right)
				if l == r && ln != rn {
					continue
				}
				edge := Edge{From: rn.Key(), To: ln.Key(), Type: string(typ)}
				if state.evidence {
					edge.Evidence = pair.evidence()
				}
				link := matchRow{
					nodes: map[string]*binding{l: objects[ln], r: objects[rn]},
					edges: []Edge{edge},
				}
				key := link.nodes[anchor]
				byAnchor[key] = append(byAnchor[key], link)
			}
			// The last join can fill an unordered page without materializing every path.
			limit := -1
			if len(pending) == 0 && len(c.Optional) == 0 {
				limit = pathPageSize(state.pathPage)
			}
			var joined []matchRow
		join:
			for _, row := range rows {
				for _, link := range byAnchor[row.nodes[anchor]] {
					if len(joined) == limit {
						break join
					}
					if visited[l] && row.nodes[l] != link.nodes[l] || visited[r] && row.nodes[r] != link.nodes[r] {
						continue
					}
					nodes := maps.Clone(row.nodes)
					maps.Copy(nodes, link.nodes)
					joined = append(joined, matchRow{nodes: nodes, edges: append(slices.Clip(row.edges), link.edges...)})
				}
			}
			rows = joined
			visited[l], visited[r] = true, true
		}
		state.rows = append(state.rows, rows...)
	}

	state.project(c.Nodes)
	for _, extra := range c.Optional {
		if err := q.optionalMatch(extra, state); err != nil {
			return err
		}
	}
	return nil
}

// Project each resource once, even for SET and DELETE on a shared node.
func (state *executionState) project(patterns []*NodePattern) {
	selected := make(map[string][]map[string]interface{})
	for _, row := range state.rows {
		for id, b := range row.nodes {
			if b.index == -1 {
				b.index = len(selected[id])
				selected[id] = append(selected[id], b.resource)
			}
		}
	}
	for _, pattern := range patterns {
		id := pattern.ResourceProperties.Name
		state.setResources(id, selected[id])
	}
}

// Join whole paths. A failed second hop must not leave a partial match
// or drop the row that supplied the anchor.
func (q *QueryExecutor) optionalMatch(c *MatchClause, state *executionState) error {
	state.optional = true
	anchor := c.Nodes[0].ResourceProperties.Name
	resources, _ := state.getResources(anchor)
	sub := newExecutionState()
	sub.namespace, sub.evidence = state.namespace, state.evidence
	sub.setResources(anchor, resources)
	if len(resources) > 0 {
		if err := q.match(c, sub); err != nil {
			return err
		}
	}
	for _, n := range c.Nodes[1:] {
		id := n.ResourceProperties.Name
		found, _ := sub.getResources(id)
		state.setResources(id, found)
	}
	paths := make(map[Node][]matchRow)
	for _, path := range sub.rows {
		node := path.nodes[anchor].Node
		delete(path.nodes, anchor)
		paths[node] = append(paths[node], path)
	}
	var joined []matchRow
	for _, row := range state.rows {
		b := row.nodes[anchor]
		if b == nil || len(paths[b.Node]) == 0 {
			joined = append(joined, row)
			continue
		}
		for _, path := range paths[b.Node] {
			nodes := maps.Clone(row.nodes)
			maps.Copy(nodes, path.nodes)
			joined = append(joined, matchRow{nodes: nodes, edges: append(slices.Clip(row.edges), path.edges...)})
		}
	}
	state.rows = joined
	return nil
}

func originalVariable(id string) string {
	if i := strings.LastIndex(id, "__exp__"); i >= 0 {
		return id[:i]
	}
	return id
}

// Share one binding per resource across kindless branches so projection,
// aggregates and pagination all see the same resources.
func (s *executionState) mergeBranches(patterns []*NodePattern) {
	bindings := make(map[Node]*binding)
	for i, row := range s.rows {
		s.rows[i].nodes = make(map[string]*binding, len(row.nodes))
		for id, b := range row.nodes {
			node := b.Node
			node.Id = originalVariable(id)
			if bindings[node] == nil {
				bindings[node] = &binding{Node: node, resource: b.resource, index: -1}
			}
			s.rows[i].nodes[node.Id] = bindings[node]
		}
	}
	s.project(patterns)
}

func (s *executionState) page(c *ReturnClause, result *QueryResult, ids []string) {
	// Sort the actual paths. Projected variables may have different aliases
	// and different numbers of distinct objects.
	value := func(row matchRow, field string) interface{} {
		if name, path, ok := strings.Cut(field, "."); ok {
			if b := row.nodes[name]; b != nil {
				return navigateJSONPath(b.resource, path)
			}
		}
		for _, id := range ids {
			if b := row.nodes[id]; b != nil {
				item := result.Data[id].([]interface{})[b.index].(map[string]interface{})
				if v, ok := item[field]; ok {
					return v
				}
			}
		}
		return nil
	}
	if len(c.OrderBy) > 0 {
		slices.SortStableFunc(s.rows, func(a, b matchRow) int {
			for _, order := range c.OrderBy {
				cmp := compareOrderValues(value(a, order.Field), value(b, order.Field))
				if order.Direction == "DESC" {
					cmp = -cmp
				}
				if cmp != 0 {
					return cmp
				}
			}
			return 0
		})
	}
	if c.Skip != nil {
		s.rows = s.rows[min(*c.Skip, len(s.rows)):]
	}
	if c.Limit != nil {
		s.rows = s.rows[:min(*c.Limit, len(s.rows))]
	}

	for _, id := range ids {
		data := result.Data[id].([]interface{})
		page := []interface{}{}
		seen := make(map[int]bool)
		for _, row := range s.rows {
			b := row.nodes[id]
			if s.optional && b == nil {
				page = append(page, nil)
			} else if b != nil && (s.optional || !seen[b.index]) {
				seen[b.index] = true
				page = append(page, data[b.index])
			}
		}
		result.Data[id] = page
	}
}
