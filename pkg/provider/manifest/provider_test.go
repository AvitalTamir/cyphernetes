package manifest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mustParse(t *testing.T, input string) *Provider {
	t.Helper()
	p, err := Parse([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestQueries(t *testing.T) {
	p := mustParse(t, `
# Rendered Helm output
---
apiVersion: v1
kind: PodList
items:
- metadata: {name: shop, labels: {app: shop, track: preview}}
  status: {phase: Running}
  spec: {containers: [{name: app, envFrom: [{configMapRef: {name: config}}]}]}
- metadata: {name: shop, namespace: prod, labels: {app: shop, track: stable}}
  status: {phase: Pending}
---
{"apiVersion":"v1","kind":"List","items":[{"apiVersion":"v1","kind":"Node","metadata":{"name":"worker"}}]}
---
`)
	for _, tc := range []struct {
		kind, fields, labels, namespace string
		want                            int
	}{
		{"core.pods", "", "", "", 2},
		{"po", "metadata.name=shop,status.phase!=Pending", "app=shop,track in (preview,canary)", "default", 1},
		{"POD", "metadata.namespace=prod", "", "", 1},
		{"pod", "", "app=shop,track=stable", "default", 0},
		{"no", "", "", "prod", 1},
		{"deployment.apps", "", "", "", 0},
		{"ingresses.networking.k8s.io", "", "", "", 0},
	} {
		got, err := p.GetK8sResources(tc.kind, tc.fields, tc.labels, tc.namespace)
		if err != nil || len(got.([]object)) != tc.want {
			t.Errorf("%+v: got %v, %v", tc, got, err)
		}
	}
	for _, arg := range [][3]string{{"unknown", "", ""}, {"Pod", "bad", ""}, {"Pod", "", "app in ("}} {
		if _, err := p.GetK8sResources(arg[0], arg[1], arg[2], ""); err == nil {
			t.Fatalf("accepted invalid query %v", arg)
		}
	}
	specs, err := p.GetOpenAPIResourceSpecs()
	if err != nil || !slices.Contains(specs["Pod"], "spec.containers[].envFrom[].configMapRef.name") {
		t.Fatalf("missing observed path: %v, %v", specs, err)
	}
}

func TestDiscovery(t *testing.T) {
	p := mustParse(t, `
apiVersion: animals.example/v1
kind: Mouse
metadata: {name: jerry}
---
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: {name: mice.animals.example}
spec:
  group: animals.example
  scope: Cluster
  names: {kind: Mouse, plural: mice, singular: mouse, shortNames: [ms]}
  versions: [{name: v1alpha1}, {name: v1, storage: true}]
---
apiVersion: hardware.example/v1
kind: Mouse
metadata: {name: office}
---
apiVersion: example.io/v1
kind: Policy
metadata: {name: retry}
`)
	if _, err := p.FindGVR("mouse"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous kind, got %v", err)
	}
	for _, name := range []string{"ms", "mice", "Mouse.animals.example", "ms.animals.example"} {
		gvr, err := p.FindGVR(name)
		if err != nil || gvr.Group != "animals.example" || gvr.Resource != "mice" || gvr.Version != "v1" {
			t.Errorf("FindGVR(%s) = %v, %v", name, gvr, err)
		}
	}
	got, err := p.GetK8sResources("mice", "", "", "prod")
	if err != nil || len(got.([]object)) != 1 || got.([]object)[0]["metadata"].(object)["namespace"] != nil {
		t.Fatalf("expected cluster-scoped Mouse, got %v, %v", got, err)
	}
	if gvr, err := p.FindGVR("policies.example.io"); err != nil || gvr.Resource != "policies" {
		t.Fatalf("expected inferred plural, got %v, %v", gvr, err)
	}
	known := p.GetKnownResourceKinds()
	for _, name := range []string{"mice", "deployments", "ingresses", "pods"} {
		if !slices.Contains(known, name) {
			t.Errorf("missing known kind %s", name)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{
		"a.yaml":      "kind: Pod\napiVersion: v1\nmetadata: {name: a}",
		"child/b.yml": "kind: Pod\napiVersion: v1\nmetadata: {name: b}",
		"d.json":      `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"d"}}`,
		"README.md":   "ignored",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range p.Resources() {
		names = append(names, item["metadata"].(object)["name"].(string))
	}
	if !slices.Equal(names, []string{"a", "b", "d"}) {
		t.Fatalf("got %v", names)
	}

	file := filepath.Join(dir, "a.yaml")
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stdin := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = stdin }()
	for _, name := range []string{file, "-"} {
		single, err := Load(name)
		if err != nil || len(single.Resources()) != 1 {
			t.Fatalf("Load(%s): %v, %v", name, single, err)
		}
	}
}

func TestReadOnly(t *testing.T) {
	p := mustParse(t, "kind: Pod\napiVersion: v1\nmetadata: {name: web}")
	q, err := p.GetK8sResources("po", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	q.([]object)[0]["metadata"].(object)["name"] = "other"
	p.Resources()[0]["metadata"].(object)["name"] = "changed"
	if p.Resources()[0]["metadata"].(object)["name"] != "web" {
		t.Fatal("caller changed provider data")
	}
	if p.CreateK8sResource("Pod", "", "", nil, false) == nil || p.DeleteK8sResources("Pod", "", "", false) == nil ||
		p.PatchK8sResource("Pod", "", "", nil, true) == nil {
		t.Fatal("writes should fail")
	}
	if _, err := p.CreateProviderForContext("prod"); err == nil {
		t.Fatal("contexts should fail")
	}
}

func TestInvalidInput(t *testing.T) {
	const pod = "apiVersion: v1\nkind: Pod\nmetadata: {name: web}"
	for _, input := range []string{
		"", "kind: [", "apiVersion: v1", "kind: Pod", "apiVersion: v1\nkind: Pod",
		"apiVersion: v1\nkind: Pod\nmetadata: {name: web, namespace: 42}",
		"apiVersion: v1\nkind: Pod\nmetadata: {name: web, labels: {app: [bad]}}",
		"apiVersion: v1\nkind: PodList\nitems: [{kind: Service, metadata: {name: api}}]",
		"apiVersion: v1\nkind: List\nitems: [42]", "apiVersion: v1\nkind: List\nitems: [{}]",
		"apiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata: {name: invalid}",
		pod + "\nkind: Service", pod + "\n---\n" + pod,
	} {
		if _, err := Parse([]byte(input)); err == nil {
			t.Errorf("accepted %q", input)
		}
	}
	if len(mustParse(t, "apiVersion: v1\nkind: List\nitems: []").Resources()) != 0 {
		t.Fatal("expected empty List")
	}
}
