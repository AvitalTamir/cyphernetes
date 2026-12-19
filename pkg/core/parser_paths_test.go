package core

import "testing"

func TestParseOptionalPaths(t *testing.T) {
	ast, err := ParseQuery(`
		MATCH (s:Service {namespace: "shop"}) WHERE s.metadata.name = "checkout"
		optional match (s)->(p:Pod {tier: "web"})->(r:ReplicaSet)
		OPTIONAL MATCH (p)->(c:ConfigMap)
		RETURN s, p.spec.containers[*].envFrom[*].configMapRef.optional, r, c`)
	if err != nil {
		t.Fatal(err)
	}
	m := ast.Clauses[0].(*MatchClause)
	if len(m.Nodes) != 1 || len(m.ExtraFilters) != 1 || len(m.Optional) != 2 {
		t.Fatalf("unexpected MATCH %+v", m)
	}
	first, second := m.Optional[0], m.Optional[1]
	if len(first.Relationships) != 2 || first.Nodes[0].ResourceProperties.Kind != "Service" ||
		first.Nodes[0].ResourceProperties.Properties != nil || first.Nodes[1].ResourceProperties.Properties == nil ||
		second.Relationships[0].LeftNode.ResourceProperties.Kind != "Pod" {
		t.Fatalf("unexpected optional paths %+v, %+v", first, second)
	}
}

func TestParseBoundedPaths(t *testing.T) {
	for _, tc := range []struct {
		arrow     string
		low, high int
		direction Direction
	}{
		{"-[*1..3]->", 1, 3, Right},
		{"-[*2]->", 2, 2, Right},
		{"<-[*1..5]-", 1, 5, Left},
		{"->", 0, 0, Right},
	} {
		ast, err := ParseQuery("MATCH (i:Ingress)" + tc.arrow + "(d:Deployment) RETURN d")
		if err != nil {
			t.Fatal(err)
		}
		r := ast.Clauses[0].(*MatchClause).Relationships[0]
		if r.MinHops != tc.low || r.MaxHops != tc.high || r.Direction != tc.direction {
			t.Errorf("%s parsed as %+v", tc.arrow, r)
		}
	}
}

func TestRejectInvalidPaths(t *testing.T) {
	for _, bounds := range []string{"*", "*0", "*6", "*0..2", "*2..1", "*1..6", "*..3", "*2..", "*1.2", "*1..2..3"} {
		if _, err := ParseQuery("MATCH (a:Pod)-[" + bounds + "]->(b:Service) RETURN b"); err == nil {
			t.Errorf("accepted invalid bounds %q", bounds)
		}
	}
	for _, query := range []string{
		"MATCH (s:Service)->(aggregate) RETURN COUNT{aggregate} AS neighbors",
		"MATCH (s:Service)->(aggregate) RETURN aggregate.metadata.name, COUNT{s}",
		"MATCH (s:Service) OPTIONAL MATCH (s) RETURN s",
		"MATCH (s:Service) OPTIONAL MATCH (x)->(p:Pod) RETURN p",
		"MATCH (s:Service) OPTIONAL MATCH (s:Service)->(p:Pod) RETURN p",
		"MATCH (s:Service) OPTIONAL MATCH (s)->(p) RETURN p",
		"MATCH (s:Service) OPTIONAL MATCH (s)->(s:Pod) RETURN s",
		"MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod)->(p:Pod) RETURN p",
		"MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod), (x:Pod) RETURN p",
		"MATCH (s:Service)->(x) OPTIONAL MATCH (s)->(p:Pod) RETURN p",
		`MATCH (s:Service) WHERE p.metadata.name = "missing" OPTIONAL MATCH (s)->(p:Pod) RETURN s, p`,
		"MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod) WHERE p.spec.replicas = 1 RETURN p",
		"MATCH (s:Service) OPTIONAL MATCH (s)->(p:Pod) DELETE p",
		"MATCH (s:Service) OPTIONAL MATCH (s)-[*2]->(p:Pod) RETURN p",
		"MATCH (s:Service)-[*2]->(p:Pod) OPTIONAL MATCH (p)->(c:ConfigMap) RETURN p",
		"MATCH (s:Service)-[*2]->(p) RETURN p",
		"MATCH (s:Service)-[*2]->(p:Pod)->(c:ConfigMap) RETURN c",
		"MATCH (s:Service)-[*2]->(p:Pod), (d:Deployment) RETURN d",
		"MATCH (s:Service)-[*2]->(p:Pod) SET p.spec.replicas = 1 RETURN p",
		"MATCH (s:Service) WHERE NOT (s)-[*2]->(:Pod) RETURN s",
		"CREATE (s:Service)-[*2]->(p:Pod)",
	} {
		if _, err := ParseQuery(query); err == nil {
			t.Errorf("accepted invalid path %s", query)
		}
	}
}
