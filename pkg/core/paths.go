package core

import (
	"fmt"
	"slices"
	"strings"
)

// routes[n][kind] lists the possible next kinds for reaching the target
// in exactly n hops. Use registered rules only, without OpenAPI discovery.
func (q *QueryExecutor) pathRoutes(target string, maxHops int) []map[string][]string {
	rules := GetRelationshipRules()
	if q.discovery != nil {
		rules = q.discovery.base
	}
	var available map[string]bool
	if p, ok := q.provider.(interface{ GetKnownResourceKinds() []string }); ok {
		available = make(map[string]bool)
		for _, kind := range p.GetKnownResourceKinds() {
			available[kind] = true
		}
	}
	routes := make([]map[string][]string, maxHops+1)
	routes[0] = map[string][]string{target: nil}
	for n := 1; n <= maxHops; n++ {
		next := make(map[string][]string)
		add := func(a, b string) {
			if _, ok := routes[n-1][b]; ok && (available == nil || available[a]) && !slices.Contains(next[a], b) {
				next[a] = append(next[a], b)
			}
		}
		for _, rule := range rules {
			a, b := strings.ToLower(rule.KindA), strings.ToLower(rule.KindB)
			if a == "*" || b == "*" {
				continue
			}
			add(a, b)
			add(b, a)
		}
		routes[n] = next
	}
	return routes
}

// Bound the work even when no complete paths reach the destination.
const maxPathSteps = 50_000

// Unordered pages only need the first SKIP + LIMIT paths. Sorting and
// aggregates require the complete set of matches.
func pathPageSize(ret *ReturnClause) int {
	if ret == nil || ret.Limit == nil || len(ret.OrderBy) > 0 || slices.ContainsFunc(ret.Items, func(item *ReturnItem) bool { return item.Aggregate != "" }) {
		return -1
	}
	if ret.Skip != nil && *ret.Limit > 0 {
		return *ret.Skip + *ret.Limit
	}
	return *ret.Limit
}

type pathLink struct {
	node *binding
	edge Edge
}

type pathTargets struct {
	rule     RelationshipRule
	reversed bool
	targets  []relationshipResource
	links    map[string][]pathLink
}

func (q *QueryExecutor) variablePaths(rel *Relationship, state *executionState, objects map[Node]*binding) ([]matchRow, error) {
	left, right := rel.LeftNode.ResourceProperties, rel.RightNode.ResourceProperties
	starts, _ := state.getResources(left.Name)
	ends, _ := state.getResources(right.Name)
	pageSize := pathPageSize(state.pathPage)
	if pageSize == 0 || len(starts) == 0 || len(ends) == 0 || left.Name == right.Name {
		return nil, nil
	}
	start, err := q.findGVR(left.Kind)
	if err != nil {
		return nil, err
	}
	end, err := q.findGVR(right.Kind)
	if err != nil {
		return nil, err
	}
	routes := q.pathRoutes(ruleResource(end), rel.MaxHops)

	// Intermediate lists are unfiltered, even when the same kind also
	// appears as a filtered endpoint. Keep lists and links local to this query.
	intermediate := make(map[string]*NodePattern)
	matches := make(map[[2]*NodePattern]*pathTargets)
	var rows []matchRow
	steps := 0
	var walk func(*NodePattern, string, int, []*binding, []Edge) error
	walk = func(from *NodePattern, kind string, hops int, trail []*binding, edges []Edge) error {
		if hops == 0 {
			nodes := make(map[string]*binding, len(trail))
			for _, b := range trail {
				nodes[b.Id] = b
			}
			rows = append(rows, matchRow{nodes: nodes, edges: slices.Clone(edges)})
			return nil
		}
		for _, next := range routes[hops][kind] {
			to := rel.RightNode
			if hops > 1 {
				to = intermediate[next]
				if to == nil {
					to = &NodePattern{ResourceProperties: &ResourceProperties{Name: "@" + next, Kind: next}}
					if err := getNodeResources(to, q, nil, state); err != nil {
						return fmt.Errorf("reading %s for path: %w", next, err)
					}
					intermediate[next] = to
				}
			}
			key := [2]*NodePattern{from, to}
			if matches[key] == nil {
				rule, err := q.relationshipRule(kind, next)
				if err != nil {
					return err
				}
				resources, _ := state.getResources(to.ResourceProperties.Name)
				reversed := rule.KindA == next
				matches[key] = &pathTargets{
					rule: rule, reversed: reversed, links: make(map[string][]pathLink),
					targets: prepareRelationshipResources(resources, rule.MatchCriteria, reversed),
				}
			}
			links, err := matches[key].neighbors(trail[len(trail)-1], to.ResourceProperties.Name, objects, state.evidence)
			if err != nil {
				return err
			}
			for _, link := range links {
				steps++
				if steps > maxPathSteps {
					return fmt.Errorf("path traversal exceeded %d steps, narrow the endpoints or hop range", maxPathSteps)
				}
				if slices.ContainsFunc(trail, func(b *binding) bool { return b.Key() == link.edge.From }) {
					continue
				}
				if err := walk(to, next, hops-1, append(trail, link.node), append(edges, link.edge)); err != nil || len(rows) == pageSize {
					return err
				}
			}
		}
		return nil
	}
	for hops := rel.MinHops; hops <= rel.MaxHops; hops++ {
		for _, resource := range starts {
			node, _ := resourceNode(left.Name, resource)
			if err := walk(rel.LeftNode, ruleResource(start), hops, []*binding{objects[node]}, nil); err != nil {
				return nil, err
			}
			if len(rows) == pageSize {
				return rows, nil
			}
		}
	}
	return rows, nil
}

// Only expand sources reached by the walk. A dense layer can contain
// millions of valid pairs even when LIMIT needs just one path.
func (m *pathTargets) neighbors(from *binding, to string, objects map[Node]*binding, evidence bool) ([]pathLink, error) {
	key := from.Key()
	if links, ok := m.links[key]; ok {
		return links, nil
	}
	source := prepareRelationshipResources([]map[string]interface{}{from.resource}, m.rule.MatchCriteria, !m.reversed)[0]
	var links []pathLink
	for _, candidate := range m.targets {
		a, b := source, candidate
		if m.reversed {
			a, b = b, a
		}
		pair, ok := matchPair(a, b, m.rule, m.reversed)
		if !ok {
			continue
		}
		node, err := resourceNode(to, pair.Right)
		if err != nil {
			return nil, err
		}
		edge := Edge{From: node.Key(), To: key, Type: string(m.rule.Relationship)}
		if evidence {
			edge.Evidence = pair.evidence()
		}
		target := objects[node]
		if target == nil {
			// Intermediate nodes only appear in the graph, never in RETURN.
			node.Id = edge.From
			target = &binding{Node: node, resource: pair.Right}
		}
		links = append(links, pathLink{target, edge})
		if len(links) > maxPathSteps {
			break // The walk will either fill its page or hit the step limit.
		}
	}
	m.links[key] = links
	return links, nil
}
