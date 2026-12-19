package mcpserver

import (
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDescribeNamespace(t *testing.T) {
	p, err := manifest.Load("../../examples/checks/after")
	if err != nil {
		t.Fatal(err)
	}
	specs, err := (reader{p, "other"}).GetOpenAPIResourceSpecsForKind("Deployment")
	if err != nil || len(specs["Deployment"]) > 0 {
		t.Fatalf("unexpected fields from shop: %v, %v", specs["Deployment"], err)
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
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "dev"}, nil)
	session, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 5 {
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
