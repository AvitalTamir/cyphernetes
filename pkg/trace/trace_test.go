package trace

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

func assertFinding(t *testing.T, r Report, resource, status, message string) {
	t.Helper()
	if !slices.ContainsFunc(r.Findings, func(f Finding) bool {
		return f.Resource == resource && f.Status == status && strings.Contains(f.Message, message)
	}) {
		t.Errorf("missing %s %s %q in %+v", resource, status, message, r.Findings)
	}
}

func TestTraceShop(t *testing.T) {
	p, err := manifest.Load("../../examples/trace/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Run(p, "production", "ingress/shop")
	if err != nil {
		t.Fatal(err)
	}
	assertFinding(t, r, "Ingress/production/shop", "ok", "/offers")
	assertFinding(t, r, "Service/production/missing", "warning", "not found")
	assertFinding(t, r, "Service/production/checkout", "ok", "app=checkout")
	assertFinding(t, r, "EndpointSlice/production/checkout-abcd", "warning", "0 ready endpoints")
	assertFinding(t, r, "Pod/production/checkout-1", "warning", "Ready=False")
	assertFinding(t, r, "Pod/production/checkout-1", "warning", "503")
	if len(r.Graph.Nodes) != 6 || len(r.Graph.Edges) != 6 {
		t.Fatalf("incomplete graph %+v", r.Graph)
	}
	for _, edge := range r.Graph.Edges {
		if edge.Evidence == "" || !strings.Contains(edge.From, "/production/") || !strings.Contains(edge.To, "/production/") {
			t.Errorf("missing evidence or namespace %+v", edge)
		}
	}
	ast, err := core.ParseReadOnly(r.Query)
	if err != nil {
		t.Fatal(err)
	}
	q, _ := core.NewQueryExecutor(p)
	result, err := q.Execute(ast, "other")
	if err != nil || len(result.Graph.Nodes) != 4 {
		t.Fatalf("editable query %q produced %+v: %v", r.Query, result.Graph, err)
	}
}

type restricted struct {
	*manifest.Provider
	denied   string
	podReads int
}

func (p *restricted) GetK8sResources(kind, fields, labels, namespace string) (any, error) {
	if kind == "Pod" {
		p.podReads++
	}
	if kind == p.denied {
		return nil, fmt.Errorf("forbidden")
	}
	return p.Provider.GetK8sResources(kind, fields, labels, namespace)
}

func TestTraceUnavailableReads(t *testing.T) {
	p, err := manifest.Load("../../examples/trace/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, denied := range []string{"Service", "EndpointSlice", "Pod", "core.events"} {
		r, err := Run(&restricted{Provider: p, denied: denied}, "production", "service/checkout")
		if err != nil {
			t.Fatal(err)
		}
		assertFinding(t, r, "Service/production/checkout", "unknown", "forbidden")
		if denied == "EndpointSlice" {
			assertFinding(t, r, "Pod/production/checkout-1", "warning", "503")
		}
		if denied == "Pod" {
			assertFinding(t, r, "EndpointSlice/production/checkout-abcd", "warning", "0 ready")
		}
	}
}

func TestTraceIndependentBackends(t *testing.T) {
	p, err := manifest.Parse([]byte(`
apiVersion: v1
kind: List
items:
- apiVersion: networking.k8s.io/v1
  kind: Ingress
  metadata: {name: web}
  spec:
    defaultBackend: {service: {name: external}}
    rules:
    - http:
        paths:
        - {path: /api, backend: {service: {name: api}}}
        - {path: /api-two, backend: {service: {name: api}}}
        - {path: /old, backend: {service: {name: old}}}
- {apiVersion: v1, kind: Service, metadata: {name: external}}
- {apiVersion: v1, kind: Service, metadata: {name: api}, spec: {selector: {app: api}}}
- {apiVersion: v1, kind: Service, metadata: {name: old}, spec: {selector: {app: old}}}
- apiVersion: discovery.k8s.io/v1
  kind: EndpointSlice
  metadata: {name: outside, labels: {kubernetes.io/service-name: external}}
  endpoints: [{conditions: {ready: true}, targetRef: {kind: Pod, name: web, uid: current}}]
- apiVersion: discovery.k8s.io/v1
  kind: EndpointSlice
  metadata: {name: inside, labels: {kubernetes.io/service-name: api}}
  endpoints: [{conditions: {}}]
- apiVersion: v1
  kind: Pod
  metadata: {name: web, uid: current, labels: {app: api}}
  status: {conditions: [{type: Ready, status: "True"}]}
- apiVersion: v1
  kind: Pod
  metadata: {name: old, namespace: other, labels: {app: old}}
- apiVersion: v1
  kind: Event
  metadata: {name: stale}
  involvedObject: {kind: Pod, name: web, uid: old}
  type: Warning
`))
	if err != nil {
		t.Fatal(err)
	}
	reader := &restricted{Provider: p}
	r, err := Run(reader, "default", "ingress/web")
	if err != nil {
		t.Fatal(err)
	}
	assertFinding(t, r, "Ingress/default/web", "ok", "defaultBackend")
	assertFinding(t, r, "Service/default/external", "unknown", "no selector")
	assertFinding(t, r, "EndpointSlice/default/outside", "ok", "1 ready")
	assertFinding(t, r, "EndpointSlice/default/inside", "unknown", "1 unknown")
	assertFinding(t, r, "Service/default/old", "warning", "no Pods")
	assertFinding(t, r, "Pod/default/web", "ok", "Ready=True")
	if !slices.ContainsFunc(r.Graph.Edges, func(e core.Edge) bool {
		return e.From == "EndpointSlice/default/outside" && e.To == "Pod/default/web"
	}) {
		t.Fatal("missing endpoint link to a Pod selected by a later backend")
	}
	if reader.podReads != 2 || slices.ContainsFunc(r.Graph.Nodes, func(n core.Node) bool { return n.Kind == "Event" }) {
		t.Fatal("unexpected duplicate or unscoped reads, or stale event")
	}
}

func TestTraceInvalidTarget(t *testing.T) {
	for _, target := range []string{"pod/web", "service/", "ingress", "service/web/other", "service/a,b"} {
		if _, err := Run(&restricted{}, "default", target); err == nil {
			t.Errorf("accepted invalid target %q", target)
		}
	}
}
