package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

type metadataOnly struct{ *hardeningProvider }

func (*metadataOnly) GetK8sResources(string, string, string, string) (any, error) {
	panic("planning must not list resources")
}

func TestExplainReadOnly(t *testing.T) {
	q, _ := NewQueryExecutor(&metadataOnly{newHardeningProvider()})
	ast, err := ParseReadOnly(`MATCH (s:Service {name: "api", namespace: "shop"})->(d:Deployment {track: "stable"})
		WHERE d.spec.replicas > 1 AND NOT (s)->(:Pod)
		RETURN d.metadata.name AS workload ORDER BY workload DESC SKIP 1 LIMIT 3`)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := q.Explain(ast)
	if err != nil || len(plan.Steps) != 4 {
		t.Fatalf("plan = %+v, err = %v", plan, err)
	}
	match, where, sub, ret := plan.Steps[0], plan.Steps[1], plan.Steps[2], plan.Steps[3]
	if match.Clause != "MATCH" || len(match.Nodes) != 2 || match.Nodes[0].Namespace != "shop" ||
		match.Nodes[0].FieldSelector != "metadata.name=api" || match.Nodes[1].LabelSelector != "track=stable" ||
		match.Nodes[1].APIVersion != "apps/v1" || match.Nodes[1].Resource != "deployments" ||
		match.Relationships[0].Criteria[0] != "d.spec.template.metadata.labels ContainsAll s.spec.selector" {
		t.Fatalf("unexpected match %+v", match)
	}
	if where.Filter.Key != "d.spec.replicas" || where.Filter.Operator != "GREATER_THAN" || where.Filter.Value != 1 ||
		sub.Clause != "WHERE NOT" || len(sub.Nodes) != 1 || sub.Relationships[0].Type != ServiceExposePod {
		t.Fatalf("unexpected filters %+v %+v", where, sub)
	}
	if ret.Items[0].Alias != "workload" || ret.OrderBy[0].Direction != "DESC" || *ret.Skip != 1 || *ret.Limit != 3 {
		t.Fatalf("unexpected return %+v", ret)
	}
	raw, err := json.Marshal(plan)
	if err != nil || !strings.Contains(string(raw), `"path":"d.metadata.name"`) {
		t.Fatalf("invalid JSON plan %s: %v", raw, err)
	}
}

func TestExplainRejectsInvalidQueries(t *testing.T) {
	q, _ := NewQueryExecutor(&metadataOnly{newHardeningProvider()})
	for _, query := range []string{
		`IN west MATCH (p:Pod) RETURN p`,
		`MATCH (p:Pod) DELETE p`,
		`MATCH (p:Missing) RETURN p`,
		`MATCH (p:Pod)->(d:Deployment) RETURN d`,
		`MATCH (p:Pod) WHERE NOT (p)->(:Missing) RETURN p`,
		`MATCH (p:Pod {namespace: 3}) RETURN p`,
		`MATCH (p:Pod {namespace: "dev", "metadata.namespace": "prod"}) RETURN p`,
		`MATCH (p:Pod {name: "web", app: "api"}) RETURN p`,
		`MATCH (p:Pod) WHERE x.metadata.name = "web" RETURN p`,
		`MATCH (p:Pod) WHERE p.metadata.name =~ "[" RETURN p`,
		`MATCH (p:Pod) RETURN x`,
		`MATCH (p:Pod) RETURN p ORDER BY x.metadata.name`,
	} {
		ast, err := ParseQuery(query)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		if _, err := q.Explain(ast); err == nil {
			t.Errorf("accepted invalid query %s", query)
		}
	}
}

func TestDescribeUsesCurrentProvider(t *testing.T) {
	q, _ := NewQueryExecutor(&metadataOnly{newHardeningProvider()})
	d, err := q.Describe("Deployment")
	if err != nil || !slices.Equal(d.Fields, []string{"metadata", "spec"}) || d.APIVersion != "apps/v1" {
		t.Fatalf("unexpected API description %+v: %v", d, err)
	}
	if !slices.ContainsFunc(d.Relationships, func(r PlannedRelationship) bool {
		return r.Type == ServiceExposeDeployment && r.Criteria[0] == "deployments.spec.template.metadata.labels ContainsAll services.spec.selector"
	}) {
		t.Fatalf("missing Service selector in %+v", d.Relationships)
	}
	p, err := manifest.Parse([]byte("apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: web}\n"))
	if err != nil {
		t.Fatal(err)
	}
	q, _ = NewQueryExecutor(p)
	d, err = q.Describe("deploy")
	if err != nil || !slices.Equal(d.Fields, []string{"apiVersion", "kind", "metadata", "metadata.name", "metadata.namespace"}) {
		t.Fatalf("unexpected manifest description %+v: %v", d, err)
	}
	if _, err := q.Describe("Unknown"); err == nil {
		t.Fatal("accepted unknown kind")
	}
}
