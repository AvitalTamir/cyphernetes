package mcpserver

import (
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDescribeNamespace(t *testing.T) {
	p, err := manifest.Load("../../examples/checks/after")
	if err != nil {
		t.Fatal(err)
	}
	specs, err := (reader{Provider: p, namespace: "other"}).GetOpenAPIResourceSpecsForKind("Deployment")
	if err != nil || len(specs["Deployment"]) > 0 {
		t.Fatalf("unexpected fields from shop: %v, %v", specs["Deployment"], err)
	}
}

func testSession(t *testing.T, after provider.Provider, before *manifest.Provider) *mcp.ClientSession {
	t.Helper()
	server, err := New(after, "shop", before)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "dev"}, nil)
	session, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func TestQueryGuide(t *testing.T) {
	p, err := manifest.Load("../../examples/checks/after")
	if err != nil {
		t.Fatal(err)
	}
	session := testSession(t, p, nil)
	if !strings.Contains(session.InitializeResult().Instructions, guideURI) {
		t.Fatal("missing guide in server instructions")
	}
	list, err := session.ListResources(t.Context(), nil)
	if err != nil || len(list.Resources) != 1 || list.Resources[0].URI != guideURI {
		t.Fatalf("resources: %v, %v", list, err)
	}
	guide, err := session.ReadResource(t.Context(), &mcp.ReadResourceParams{URI: guideURI})
	if err != nil || len(guide.Contents) != 1 {
		t.Fatalf("guide: %v, %v", guide, err)
	}
	if c := guide.Contents[0]; c.MIMEType != "text/markdown" || !strings.Contains(c.Text, "query_batch") {
		t.Errorf("unexpected guide content: %v", c)
	}
}

func TestTools(t *testing.T) {
	after, err := manifest.Load("../../examples/checks/after")
	if err != nil {
		t.Fatal(err)
	}
	before, err := manifest.Load("../../examples/checks/before")
	if err != nil {
		t.Fatal(err)
	}
	session := testSession(t, after, before)
	ctx := t.Context()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 6 {
		t.Fatalf("tools: %v, %v", tools, err)
	}
	for _, tool := range tools.Tools {
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Errorf("%s missing read-only hint", tool.Name)
		}
	}
	const path = "MATCH (i:Ingress)->(s:Service)->(d:Deployment) RETURN d.metadata.name"
	for _, tc := range []struct {
		name, input, want string
		reject            bool
	}{
		{"query", path, "catalog-preview", false},
		{"validate", path, "services", false},
		{"describe", "Service", "spec.selector", false},
		{"explain_relationship", path, "track:preview", false},
		{"diff", "", "catalog-stable", false},
		{"query", "MATCH (p:Pod) DELETE p", "read-only", true},
		{"query", "MATCH (p:Pod) SET p.spec.foo = 1 RETURN p", "read-only", true},
		{"query", "IN other MATCH (p:Pod) RETURN p", "IN cannot", true},
		{"query", "MATCH (s:core.secrets) RETURN s", "Secrets", true},
		{"query", `MATCH (s:Service {namespace: "other"}) RETURN s`, "namespace is fixed", true},
		{"validate", `MATCH (s:Service {namespace: "other"}) RETURN s`, "namespace is fixed", true},
		{"validate", "MATCH (s:Imaginary) RETURN s", "Imaginary", true},
		{"validate", "MATCH (s:Service) DELETE s", "read-only", true},
		{"query", path, "catalog-preview", false},
	} {
		args := map[string]any{}
		if tc.name == "describe" {
			args["kind"] = tc.input
		} else if tc.input != "" {
			args["query"] = tc.input
		}
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.name, Arguments: args})
		if err != nil {
			t.Errorf("%s %s: %v", tc.name, tc.input, err)
			continue
		}
		text := result.Content[0].(*mcp.TextContent).Text
		if result.IsError != tc.reject || !strings.Contains(text, tc.want) {
			t.Errorf("%s %s got %q, wanted %q", tc.name, tc.input, text, tc.want)
		}
	}
}

func TestQueryBatch(t *testing.T) {
	p, err := manifest.Parse([]byte("apiVersion: v1\nkind: ConfigMap\nmetadata: {name: settings, namespace: shop}\ndata:\n  text: " + strings.Repeat("x", 140<<10)))
	if err != nil {
		t.Fatal(err)
	}
	session := testSession(t, p, nil)
	const name = "MATCH (c:ConfigMap) RETURN c.metadata.name AS name"
	const absent = "MATCH (p:Pod) RETURN p.metadata.name"
	const large = "MATCH (c:ConfigMap) RETURN c.data.text"
	for _, tc := range []struct {
		queries []string
		want    string
		reject  bool
	}{
		{[]string{name, absent}, `[{"c":[{"name":"settings"}]},{"p":[]}]`, false},
		{[]string{}, "1 to 8", true},
		{make([]string, 9), "1 to 8", true},
		{[]string{name, "MATCH (p:Pod) DELETE p"}, "query 2: read-only", true},
		{[]string{name, "MATCH (s:Secret) RETURN s"}, "Secrets", true},
		{[]string{name, `MATCH (s:Service {namespace: "other"}) RETURN s`}, "namespace is fixed", true},
		{[]string{large, large}, "256 KiB", true},
	} {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "query_batch", Arguments: batchInput{Queries: tc.queries}})
		if err != nil {
			t.Fatal(err)
		}
		text := result.Content[0].(*mcp.TextContent).Text
		if result.IsError != tc.reject || !strings.Contains(text, tc.want) || tc.reject && strings.Contains(text, "settings") {
			t.Errorf("batch %v got %.180q, wanted %q", tc.queries, text, tc.want)
		}
	}
}

type countingProvider struct {
	provider.Provider
	reads int
}

func (p *countingProvider) GetK8sResources(kind, field, label, ns string) (any, error) {
	p.reads++
	return p.Provider.GetK8sResources(kind, field, label, ns)
}

func TestBatchReusesOnlyIdenticalReadsWithinOneCall(t *testing.T) {
	shop, err := manifest.Load("../../examples/checks/after")
	if err != nil {
		t.Fatal(err)
	}
	p := &countingProvider{Provider: shop}
	session := testSession(t, p, nil)
	args := batchInput{Queries: []string{
		"MATCH (s:Service) RETURN s.spec.selector AS metadata, s.metadata.name",
		"MATCH (a:Service) RETURN a.spec.selector",
		`MATCH (b:Service {name: "absent"}) RETURN b.metadata.name`,
	}}
	for i := 1; i <= 2; i++ {
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "query_batch", Arguments: args})
		if err != nil || result.IsError || p.reads != 2*i {
			t.Fatalf("batch %d: %d reads, %v, %v", i, p.reads, result, err)
		}
		if text := result.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, `"selector":{"app":"catalog","track":"preview"}`) {
			t.Fatalf("projection changed the cached selector: %s", text)
		}
	}
}
