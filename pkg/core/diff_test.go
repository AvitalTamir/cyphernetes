package core

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

func TestDiffRetargetedRouteAndSelector(t *testing.T) {
	objects := func(backend, selector string) []map[string]any {
		t.Helper()
		p, err := manifest.Parse([]byte(fmt.Sprintf(`apiVersion: v1
kind: List
items:
- apiVersion: networking.k8s.io/v1
  kind: Ingress
  metadata: {name: public}
  spec:
    rules:
    - http:
        paths:
        - backend: {service: {name: %s}}
- apiVersion: v1
  kind: Service
  metadata: {name: api}
  spec: {selector: {app: %s}}
- apiVersion: v1
  kind: Service
  metadata: {name: static}
- apiVersion: apps/v1
  kind: Deployment
  metadata: {name: blue}
  spec: {template: {metadata: {labels: {app: blue, tier: web}}}}
- apiVersion: apps/v1
  kind: Deployment
  metadata: {name: green}
  spec: {template: {metadata: {labels: {app: green}}}}
- apiVersion: apps/v1
  kind: Deployment
  metadata: {name: green, namespace: staging}
  spec: {template: {metadata: {labels: {app: green}}}}
- apiVersion: example.org/v1
  kind: Service
  metadata: {name: api}
`, backend, selector)))
		if err != nil {
			t.Fatal(err)
		}
		return p.Resources()
	}
	before, after := objects("api", "blue"), objects("static", "green")
	slices.Reverse(after)
	changes, err := Diff(before, after)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, change := range changes {
		got = append(got, change.String())
	}
	want := []string{
		"added Ingress.networking.k8s.io/default/public -[ROUTE]-> Service/default/static",
		"added Service/default/api -[SERVICE_EXPOSE_DEPLOYMENT]-> Deployment.apps/default/green",
		"changed Ingress.networking.k8s.io/default/public",
		"changed Service/default/api",
		"removed Ingress.networking.k8s.io/default/public -[ROUTE]-> Service/default/api",
		"removed Service/default/api -[SERVICE_EXPOSE_DEPLOYMENT]-> Deployment.apps/default/blue",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSelectorlessServiceEndpointSlice(t *testing.T) {
	p, err := manifest.Parse([]byte(`apiVersion: v1
kind: List
items:
- apiVersion: networking.k8s.io/v1
  kind: Ingress
  metadata: {name: public}
  spec: {defaultBackend: {service: {name: api}}}
- {apiVersion: v1, kind: Service, metadata: {name: api}}
- {apiVersion: v1, kind: Service, metadata: {name: api, namespace: staging}}
- {apiVersion: v1, kind: Pod, metadata: {name: live, uid: current}}
- {apiVersion: v1, kind: Pod, metadata: {name: other, uid: replaced}}
- apiVersion: discovery.k8s.io/v1
  kind: EndpointSlice
  metadata: {name: manual, labels: {kubernetes.io/service-name: api}}
  endpoints:
  - addresses: ["192.0.2.1"]
  - targetRef: {kind: Pod, name: other, uid: stale}
  - targetRef: {kind: Pod, name: other, namespace: staging}
  - targetRef: {kind: Pod, name: live, uid: current}
`))
	if err != nil {
		t.Fatal(err)
	}
	q, _ := NewQueryExecutor(p)
	result := executeTestQuery(t, q, "MATCH (i:Ingress)->(s:Service)->(e:EndpointSlice)->(p:Pod) RETURN p.metadata.name AS name")
	if len(result.Graph.Edges) != 3 {
		t.Fatalf("unexpected route %v", result.Graph)
	}
	assertFirstValue(t, result, "p", "name", "live")

	objects := p.Resources()
	changes, err := Diff(objects[:len(objects)-1], objects)
	if err != nil || len(changes) != 3 ||
		changes[1].String() != "added EndpointSlice.discovery.k8s.io/default/manual -[ENDPOINTSLICE_TARGET_POD]-> Pod/default/live" ||
		changes[2].String() != "added Service/default/api -[SERVICE_HAS_ENDPOINTSLICE]-> EndpointSlice.discovery.k8s.io/default/manual" {
		t.Fatalf("unexpected changes %v: %v", changes, err)
	}
}

func TestDiffIgnoresServerFieldsAndOmitsContents(t *testing.T) {
	secret := map[string]any{
		"apiVersion": "v1", "kind": "Secret",
		"metadata": map[string]any{"namespace": "prod", "name": "access"},
		"data":     map[string]any{"token": "private"},
	}
	next := cloneResourceMap(secret)
	next["status"] = map[string]any{"phase": "Ready"}
	meta := next["metadata"].(map[string]any)
	for _, field := range []string{"managedFields", "resourceVersion", "generation", "uid", "creationTimestamp", "selfLink"} {
		meta[field] = "ignored"
	}
	diff := func() []Change {
		t.Helper()
		result, err := Diff([]map[string]any{secret}, []map[string]any{next})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if changes := diff(); changes == nil || len(changes) != 0 || meta["uid"] != "ignored" || next["status"] == nil {
		t.Fatal("server fields should be ignored without modifying the input")
	}
	next["data"] = map[string]any{"token": "updated"}
	changes := diff()
	raw, err := json.Marshal(changes)
	if err != nil || string(raw) != `[{"event":"changed","resource":{"kind":"Secret","namespace":"prod","name":"access"}}]` ||
		changes[0].String() != "changed Secret/prod/access" {
		t.Fatalf("unexpected changes %s: %v", raw, err)
	}
}

func TestDiffIdentityAndErrors(t *testing.T) {
	obj := map[string]any{"apiVersion": "v1", "kind": "Namespace", "metadata": map[string]any{"name": "shop"}}
	pod := testPod("app", "shop", "web", 1)
	changes, err := Diff(nil, []map[string]any{obj, pod})
	if err != nil || len(changes) != 3 || changes[1].String() != "added Namespace/shop -[NAMESPACE_HAS_RESOURCE]-> Pod/shop/app" {
		t.Fatalf("unexpected changes %v: %v", changes, err)
	}
	if _, err := Diff([]map[string]any{obj, obj}, nil); err == nil {
		t.Fatal("expected duplicate resource error")
	}
	if _, err := Diff(nil, []map[string]any{{}}); err == nil {
		t.Fatal("expected missing metadata error")
	}
}

func TestDiffMalformedSelector(t *testing.T) {
	p, err := manifest.Parse([]byte(`
apiVersion: v1
kind: Service
metadata: {name: api}
spec: {selector: {app: {invalid: value}}}
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: api}
spec: {template: {metadata: {labels: {app: {invalid: value}}}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	if changes, err := Diff(nil, p.Resources()); err != nil || len(changes) != 2 {
		t.Fatalf("expected two objects and no link, got %v: %v", changes, err)
	}
}
