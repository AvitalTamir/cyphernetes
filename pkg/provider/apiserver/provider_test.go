package apiserver

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	openapi_v3 "github.com/google/gnostic/openapiv3"
	"google.golang.org/protobuf/proto"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/openapi"
	"k8s.io/client-go/openapi/openapitest"
)

const twoContextKubeconfig = `apiVersion: v1
kind: Config
current-context: ctx-a
clusters:
- name: cluster-a
  cluster:
    server: https://server-a.example.com
- name: cluster-b
  cluster:
    server: https://server-b.example.com
contexts:
- name: ctx-a
  context:
    cluster: cluster-a
    user: user-a
    namespace: ns-a
- name: ctx-b
  context:
    cluster: cluster-b
    user: user-b
    namespace: ns-b
users:
- name: user-a
  user:
    token: token-a
- name: user-b
  user:
    token: token-b
`

func writeTempKubeconfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(twoContextKubeconfig), 0o600); err != nil {
		t.Fatalf("failed to write temp kubeconfig: %v", err)
	}
	return path
}

func TestBuildRestConfigFromKubeconfig(t *testing.T) {
	kubeconfigPath := writeTempKubeconfig(t)
	t.Setenv("KUBECONFIG", kubeconfigPath)

	tests := []struct {
		name       string
		context    string
		wantServer string
	}{
		{
			name:       "empty context uses current-context",
			context:    "",
			wantServer: "https://server-a.example.com",
		},
		{
			name:       "explicit context overrides current-context",
			context:    "ctx-b",
			wantServer: "https://server-b.example.com",
		},
		{
			name:       "explicit current-context still resolves",
			context:    "ctx-a",
			wantServer: "https://server-a.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := buildRestConfigFromKubeconfig(tt.context)
			if err != nil {
				t.Fatalf("buildRestConfigFromKubeconfig(%q) returned error: %v", tt.context, err)
			}
			if cfg.Host != tt.wantServer {
				t.Errorf("buildRestConfigFromKubeconfig(%q) host = %q, want %q", tt.context, cfg.Host, tt.wantServer)
			}
		})
	}
}

func TestBuildRestConfigFromKubeconfigUnknownContext(t *testing.T) {
	kubeconfigPath := writeTempKubeconfig(t)
	t.Setenv("KUBECONFIG", kubeconfigPath)

	if _, err := buildRestConfigFromKubeconfig("does-not-exist"); err == nil {
		t.Fatalf("expected error for unknown context, got nil")
	}
}

type schemaClient struct {
	kubernetes.Interface
	discovery.DiscoveryInterface
	openapitest.FakeClient
}

func (c *schemaClient) Discovery() discovery.DiscoveryInterface { return c }
func (c *schemaClient) OpenAPIV3() openapi.Client               { return &c.FakeClient }
func (c *schemaClient) ServerPreferredResources() ([]*metav1.APIResourceList, error) {
	return []*metav1.APIResourceList{
		{GroupVersion: "v1", APIResources: []metav1.APIResource{
			{Name: "pods", Kind: "Pod", Namespaced: true}, {Name: "nodes", Kind: "Node"},
			{Name: "events", Kind: "Event", Namespaced: true},
		}},
		{GroupVersion: "events.k8s.io/v1", APIResources: []metav1.APIResource{
			{Name: "events", Kind: "Event", Namespaced: true},
		}},
		{GroupVersion: "metrics.k8s.io/v1beta1", APIResources: []metav1.APIResource{
			{Name: "pods", Kind: "PodMetrics", Namespaced: true},
		}},
		{GroupVersion: "apps/v1", APIResources: []metav1.APIResource{
			{Name: "deployments", Kind: "Deployment", Namespaced: true, ShortNames: []string{"deploy"}},
		}},
	}, nil
}

type countedSchema struct {
	reads atomic.Int32
	data  []byte
}

func (s *countedSchema) Schema(string) ([]byte, error) {
	s.reads.Add(1)
	return s.data, nil
}

func schemaData(t *testing.T, kind string) []byte {
	t.Helper()
	doc, err := openapi_v3.ParseDocument([]byte(`
openapi: 3.0.0
info: {title: test, version: v1}
paths: {}
components:
  schemas:
    io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta:
      type: object
      properties: {name: {type: string}}
    ` + kind + `:
      type: object
      properties:
        metadata: {allOf: [{$ref: '#/components/schemas/io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta'}]}
        primary: {$ref: '#/components/schemas/Spec'}
        others: {type: array, items: {$ref: '#/components/schemas/Spec'}}
    Spec:
      type: object
      properties: {child: {$ref: '#/components/schemas/Spec'}}
`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := proto.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestPreferredResourceScope(t *testing.T) {
	p := &APIServerProvider{clientset: &schemaClient{}}
	if err := p.initGVRCache(); err != nil {
		t.Fatal(err)
	}
	if gvr, err := p.FindGVR("core.events"); err != nil || gvr.Group != "" || gvr.Resource != "events" {
		t.Fatalf("expected core events, got %v: %v", gvr, err)
	}
	for kind, want := range map[string]bool{"core.Pod": true, "Node": false, "Deployment": true, "Deployment.apps": true} {
		gvr, err := p.FindGVR(kind)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := p.isNamespacedResource(gvr); err != nil || got != want {
			t.Fatalf("scope for %s = %t: %v", kind, got, err)
		}
	}
}

func TestOpenAPIGroups(t *testing.T) {
	const deployment, pod = "io.k8s.api.apps.v1.Deployment", "io.k8s.api.core.v1.Pod"
	apps := &countedSchema{data: schemaData(t, deployment)}
	core := &countedSchema{data: []byte("invalid")}
	c := &schemaClient{}
	c.PathsMap = map[string]openapi.GroupVersion{"apis/apps/v1": apps, "api/v1": core}
	p := &APIServerProvider{clientset: c, quietMode: true}
	if err := p.initGVRCache(); err != nil {
		t.Fatal(err)
	}
	c.ForcedErr = errors.New("unavailable")
	if _, err := p.GetOpenAPIResourceSpecsForKind("deploy"); err == nil {
		t.Fatal("expected discovery failure")
	}
	c.ForcedErr = nil
	want := []string{"metadata", "metadata.name", "primary", "primary.child", "others", "others[]", "others[].child"}
	fields, err := p.GetOpenAPIResourceSpecsForKind("deploy")
	if err != nil || !slices.Equal(fields[deployment], want) || core.reads.Load() != 0 {
		t.Fatalf("deployment fields %v, core reads %d: %v", fields[deployment], core.reads.Load(), err)
	}
	fields[deployment][0] = "edited"
	if _, err := p.GetOpenAPIResourceSpecsForKind("Pod"); err == nil {
		t.Fatal("expected malformed schema error")
	}
	if partial, err := p.GetOpenAPIResourceSpecs(); err != nil || !slices.Equal(partial[deployment], want) {
		t.Fatalf("lost successful group: %v, %v", partial, err)
	}
	core.data = schemaData(t, pod)
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var result map[string][]string
			var err error
			if i%2 == 0 {
				result, err = p.GetOpenAPIResourceSpecs()
			} else {
				result, err = p.GetOpenAPIResourceSpecsForKind("Pod")
			}
			if err != nil || !slices.Equal(result[pod], want) || (i%2 == 0) != (result[deployment] != nil) {
				t.Errorf("unexpected fields %v: %v", result, err)
			}
		}()
	}
	wg.Wait()
	if apps.reads.Load() != 1 || core.reads.Load() != 3 {
		t.Fatalf("expected one successful read per group plus two failed reads, got %d and %d", apps.reads.Load(), core.reads.Load())
	}
}

func TestOpenAPIAllGroupsFail(t *testing.T) {
	p := &APIServerProvider{openAPIGroups: map[string]*schemaGroup{
		"api/v1": {source: &countedSchema{data: []byte("invalid")}},
	}}
	if _, err := p.GetOpenAPIResourceSpecs(); err == nil {
		t.Fatal("expected an error when all groups fail")
	}
}
