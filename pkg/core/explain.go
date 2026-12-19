package core

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Plan describes a read-only query without listing any resources.
type Plan struct {
	Steps []PlanStep `json:"steps"`
}

type PlanStep struct {
	Clause        string                `json:"clause"`
	Nodes         []PlannedNode         `json:"nodes,omitempty"`
	Relationships []PlannedRelationship `json:"relationships,omitempty"`
	Filter        *KeyValuePair         `json:"filter,omitempty"`
	Items         []*ReturnItem         `json:"items,omitempty"`
	OrderBy       []*OrderByItem        `json:"orderBy,omitempty"`
	Skip          *int                  `json:"skip,omitempty"`
	Limit         *int                  `json:"limit,omitempty"`
}

type PlannedNode struct {
	Variable   string `json:"variable"`
	Resource   string `json:"resource"`
	APIVersion string `json:"apiVersion"`
	Selectors
}

// Criteria are alternatives, written in comparison order even for reverse matches.
type PlannedRelationship struct {
	Type     RelationshipType `json:"type"`
	Left     string           `json:"left"`
	Right    string           `json:"right"`
	Criteria []string         `json:"criteria,omitempty"`
	MinHops  int              `json:"minHops,omitempty"`
	MaxHops  int              `json:"maxHops,omitempty"`
}

func plannedRelationship(rule RelationshipRule, left, right string) PlannedRelationship {
	r := PlannedRelationship{Type: rule.Relationship, Left: left, Right: right}
	for _, c := range rule.MatchCriteria {
		a := left + strings.TrimPrefix(c.FieldA, "$")
		b := right + strings.TrimPrefix(c.FieldB, "$")
		r.Criteria = append(r.Criteria, fmt.Sprintf("%s %s %s", a, c.ComparisonType, b))
	}
	return r
}

// Explain resolves kinds and relationships using the same selectors and rules as MATCH.
func (q *QueryExecutor) Explain(ast *Expression) (Plan, error) {
	if err := validateReadOnly(ast); err != nil {
		return Plan{}, err
	}
	expanded, err := q.rewriteQueryForKindlessNodes(ast)
	if err != nil {
		return Plan{}, err
	}
	if len(ast.Clauses) != 2 {
		return Plan{}, fmt.Errorf("expected MATCH and RETURN")
	}
	match, ok := ast.Clauses[0].(*MatchClause)
	ret, hasReturn := ast.Clauses[1].(*ReturnClause)
	if !ok || !hasReturn {
		return Plan{}, fmt.Errorf("expected MATCH and RETURN")
	}
	pattern := match
	if expanded != nil {
		pattern = expanded.Clauses[0].(*MatchClause)
	}

	nodes := make(map[string]PlannedNode)
	first, err := q.planPattern("MATCH", pattern.Nodes, pattern.Relationships, nodes, expanded != nil)
	if err != nil {
		return Plan{}, err
	}
	if expanded != nil {
		for _, node := range first.Nodes {
			nodes[node.Variable] = node
		}
	}
	plan := Plan{Steps: []PlanStep{first}}
	checkVariable := func(path string) error {
		name, _, _ := strings.Cut(path, ".")
		if _, found := nodes[name]; !found {
			return fmt.Errorf("variable %q is not defined in MATCH", name)
		}
		return nil
	}
	for _, filter := range match.ExtraFilters {
		step := PlanStep{Clause: "WHERE", Filter: filter.KeyValuePair}
		if sub := filter.SubMatch; sub != nil {
			if sub.IsNegated {
				step.Clause = "WHERE NOT"
			}
			step, err = q.planPattern(step.Clause, sub.Nodes, sub.Relationships, maps.Clone(nodes), false)
			if err != nil {
				return Plan{}, err
			}
		} else {
			if err := checkVariable(step.Filter.Key); err != nil {
				return Plan{}, err
			}
			if step.Filter.Operator == "REGEX_COMPARE" {
				if _, err := regexp.Compile(fmt.Sprint(step.Filter.Value)); err != nil {
					return Plan{}, err
				}
			}
		}
		plan.Steps = append(plan.Steps, step)
	}
	for _, extra := range match.Optional {
		step, err := q.planPattern("OPTIONAL MATCH", extra.Nodes, extra.Relationships, nodes, false)
		if err != nil {
			return Plan{}, err
		}
		plan.Steps = append(plan.Steps, step)
	}
	for _, item := range ret.Items {
		if err := checkVariable(item.JsonPath); err != nil {
			return Plan{}, err
		}
	}
	for _, order := range ret.OrderBy {
		if strings.Contains(order.Field, ".") {
			if err := checkVariable(order.Field); err != nil {
				return Plan{}, err
			}
		}
	}
	plan.Steps = append(plan.Steps, PlanStep{Clause: "RETURN", Items: ret.Items, OrderBy: ret.OrderBy, Skip: ret.Skip, Limit: ret.Limit})
	return plan, nil
}

func (q *QueryExecutor) planPattern(clause string, nodes []*NodePattern, rels []*Relationship, known map[string]PlannedNode, expanded bool) (PlanStep, error) {
	step := PlanStep{Clause: clause}
	for _, n := range nodes {
		props := n.ResourceProperties
		gvr, err := q.findGVR(props.Kind)
		if err != nil {
			return PlanStep{}, err
		}
		selectors, err := nodeSelectors(props.Properties, "")
		if err != nil {
			return PlanStep{}, err
		}
		node := PlannedNode{Variable: props.Name, Resource: ruleResource(gvr), APIVersion: gvr.GroupVersion().String(), Selectors: selectors}
		if expanded {
			node.Variable = originalVariable(node.Variable)
		}
		if previous, found := known[props.Name]; found {
			if previous.Resource != node.Resource || previous.APIVersion != node.APIVersion {
				return PlanStep{}, fmt.Errorf("variable %q has conflicting kinds", props.Name)
			}
			continue
		}
		known[props.Name] = node
		step.Nodes = append(step.Nodes, node)
	}
	for _, rel := range rels {
		left, right := known[rel.LeftNode.ResourceProperties.Name], known[rel.RightNode.ResourceProperties.Name]
		if rel.MaxHops > 0 {
			step.Relationships = append(step.Relationships, PlannedRelationship{Left: left.Variable, Right: right.Variable, Type: "PATH", MinHops: rel.MinHops, MaxHops: rel.MaxHops})
			continue
		}
		rule, err := q.relationshipRule(left.Resource, right.Resource)
		if err != nil {
			return PlanStep{}, err
		}
		if rule.KindA == right.Resource {
			left, right = right, left
		}
		step.Relationships = append(step.Relationships, plannedRelationship(rule, left.Variable, right.Variable))
	}
	return step, nil
}

type KindDescription struct {
	Resource      string                `json:"resource"`
	APIVersion    string                `json:"apiVersion"`
	Fields        []string              `json:"fields"`
	Relationships []PlannedRelationship `json:"relationships"`
}

// Describe reads this provider's field paths, which can differ between snapshots.
func (q *QueryExecutor) Describe(kind string) (KindDescription, error) {
	gvr, err := q.findGVR(kind)
	if err != nil {
		return KindDescription{}, err
	}
	var specs map[string][]string
	if scoped, ok := q.provider.(kindSchemas); ok {
		specs, err = scoped.GetOpenAPIResourceSpecsForKind(kind)
	} else {
		specs, err = q.GetOpenAPIResourceSpecs()
	}
	if err != nil {
		return KindDescription{}, err
	}
	d := KindDescription{Resource: gvr.Resource, APIVersion: gvr.GroupVersion().String(), Fields: []string{}, Relationships: []PlannedRelationship{}}
	for key, paths := range specs {
		name := extractKindFromSchemaName(key)
		if key != name && !strings.HasSuffix(key, "."+gvr.Version+"."+name) {
			continue
		}
		if resolved, err := q.findGVR(name); err == nil && resolved == gvr {
			d.Fields = append(d.Fields, paths...)
		}
	}
	slices.Sort(d.Fields)
	d.Fields = slices.Compact(d.Fields)
	q.eachRelationship(ruleResource(gvr), func(rule RelationshipRule, _ string) {
		d.Relationships = append(d.Relationships, plannedRelationship(rule, rule.KindA, rule.KindB))
	})
	return d, nil
}

// RelatedKinds lists known neighbors for graph expansion without full discovery.
func (q *QueryExecutor) RelatedKinds(kind string) ([]string, error) {
	gvr, err := q.findGVR(kind)
	if err != nil {
		return nil, err
	}
	kinds := []string{}
	q.eachRelationship(ruleResource(gvr), func(_ RelationshipRule, other string) {
		if other != "*" {
			kinds = append(kinds, other)
		}
	})
	slices.Sort(kinds)
	return slices.Compact(kinds), nil
}

func (q *QueryExecutor) eachRelationship(resource string, visit func(RelationshipRule, string)) {
	for _, rule := range q.knownRules() {
		other := rule.KindA
		if rule.KindA == resource {
			other = rule.KindB
		} else if rule.KindB != resource {
			continue
		}
		if other == "*" {
			visit(rule, other)
		} else if gvr, err := q.findGVR(other); err == nil {
			visit(rule, ruleResource(gvr))
		}
	}
}
