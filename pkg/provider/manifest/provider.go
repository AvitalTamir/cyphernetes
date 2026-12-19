// Package manifest queries Kubernetes objects from local YAML and JSON without a cluster.
package manifest

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/yaml"
)

type object = map[string]any

type Provider struct {
	kinds   map[schema.GroupKind]resourceKind
	objects []object
	index   map[schema.GroupResource][]object
}

var _ provider.Provider = (*Provider)(nil)

// Load reads one file, a directory tree of manifests, or stdin ("-").
func Load(path string) (*Provider, error) {
	p := &Provider{kinds: builtins()}
	if path == "-" {
		if err := p.read(os.Stdin); err != nil {
			return nil, err
		}
		return p.finish()
	}
	err := filepath.WalkDir(path, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if file != path {
			ext := strings.ToLower(filepath.Ext(file))
			if !entry.Type().IsRegular() || (ext != ".yaml" && ext != ".yml" && ext != ".json") {
				return nil
			}
		}
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := p.read(f); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return p.finish()
}

// Parse reads a manifest stream in memory, including multi-document YAML.
func Parse(data []byte) (*Provider, error) {
	p := &Provider{kinds: builtins()}
	if err := p.read(bytes.NewReader(data)); err != nil {
		return nil, err
	}
	return p.finish()
}

func (p *Provider) read(r io.Reader) error {
	reader := yaml.NewYAMLReader(bufio.NewReader(r))
	for i := 1; ; i++ {
		data, err := reader.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var obj object
		if err := yaml.UnmarshalStrict(data, &obj); err != nil {
			return fmt.Errorf("document %d: %w", i, err)
		}
		if obj != nil {
			if err := p.add(obj); err != nil {
				return fmt.Errorf("document %d: %w", i, err)
			}
		}
	}
}

func (p *Provider) add(obj object) error {
	api, _ := obj["apiVersion"].(string)
	kind, _ := obj["kind"].(string)
	gv, err := schema.ParseGroupVersion(api)
	if err != nil || gv.Version == "" || gv.String() != api || kind == "" || strings.ContainsAny(api+kind, " \t\n") {
		return errors.New("expected apiVersion and kind")
	}
	if kind == "List" || (strings.HasSuffix(kind, "List") && obj["items"] != nil) {
		items, ok := obj["items"].([]any)
		if !ok {
			return fmt.Errorf("%s requires an items array", kind)
		}
		if p.objects == nil {
			p.objects = []object{}
		}
		for i, item := range items {
			child, ok := item.(object)
			if !ok {
				return fmt.Errorf("items[%d] must be an object", i)
			}
			if kind != "List" {
				expected := strings.TrimSuffix(kind, "List")
				if (child["kind"] != nil && child["kind"] != expected) || (child["apiVersion"] != nil && child["apiVersion"] != api) {
					return fmt.Errorf("items[%d] must be %s %s", i, api, expected)
				}
				child["kind"], child["apiVersion"] = expected, api
			}
			if err := p.add(child); err != nil {
				return fmt.Errorf("items[%d]: %w", i, err)
			}
		}
		return nil
	}
	meta, _ := obj["metadata"].(object)
	if name, _ := meta["name"].(string); strings.TrimSpace(name) == "" {
		return fmt.Errorf("%s requires metadata.name", kind)
	}
	if _, ok := meta["namespace"].(string); !ok && meta["namespace"] != nil {
		return fmt.Errorf("%s metadata.namespace must be a string", kind)
	}
	if meta["labels"] != nil {
		raw, ok := meta["labels"].(object)
		if !ok {
			return fmt.Errorf("%s metadata.labels must be an object", kind)
		}
		for key, value := range raw {
			if _, ok := value.(string); !ok {
				return fmt.Errorf("%s label %q must be a string", kind, key)
			}
		}
	}
	if kind == "CustomResourceDefinition" && gv.Group == "apiextensions.k8s.io" {
		if err := p.registerCRD(obj); err != nil {
			return err
		}
	}
	p.objects = append(p.objects, obj)
	return nil
}

// Resolve scope after all documents are loaded. A CRD may follow its instances.
func (p *Provider) finish() (*Provider, error) {
	if p.objects == nil {
		return nil, errors.New("no Kubernetes manifests found")
	}
	p.index = make(map[schema.GroupResource][]object)
	seen := make(map[string]bool)
	for _, obj := range p.objects {
		gvk := schema.FromAPIVersionAndKind(obj["apiVersion"].(string), obj["kind"].(string))
		def, ok := p.kinds[gvk.GroupKind()]
		if !ok {
			def.GroupVersionResource = gvk.GroupVersion().WithResource(plural(gvk.Kind))
			p.kinds[gvk.GroupKind()] = def
		}
		meta := obj["metadata"].(object)
		ns, _ := meta["namespace"].(string)
		if def.cluster {
			ns = ""
			delete(meta, "namespace")
		} else if ns == "" {
			ns = "default"
			meta["namespace"] = ns
		}
		gr := def.GroupResource()
		key := fmt.Sprintf("%s/%s/%s", gr, ns, meta["name"])
		if seen[key] {
			return nil, fmt.Errorf("duplicate resource %s", key)
		}
		seen[key] = true
		p.index[gr] = append(p.index[gr], obj)
	}
	return p, nil
}

// Resources returns a copy in file and document order.
func (p *Provider) Resources() []map[string]any {
	out := make([]object, len(p.objects))
	for i, obj := range p.objects {
		out[i] = clone(obj).(object)
	}
	return out
}

func clone(value any) any {
	switch v := value.(type) {
	case object:
		out := make(object, len(v))
		for k, child := range v {
			out[k] = clone(child)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, child := range v {
			out[i] = clone(child)
		}
		return out
	}
	return value
}

func (p *Provider) GetK8sResources(kind, fieldSelector, labelSelector, namespace string) (any, error) {
	gvr, err := p.FindGVR(kind)
	if err != nil {
		return nil, err
	}
	f, err := fields.ParseSelector(fieldSelector)
	if err != nil {
		return nil, err
	}
	l, err := labels.Parse(labelSelector)
	if err != nil {
		return nil, err
	}
	want := f.Requirements()
	var result []object
	for _, obj := range p.index[gvr.GroupResource()] {
		meta := obj["metadata"].(object)
		if ns, _ := meta["namespace"].(string); ns != "" && namespace != "" && ns != namespace {
			continue
		}
		values := fields.Set{}
		for _, req := range want {
			var value any = obj
			for _, part := range strings.Split(req.Field, ".") {
				m, _ := value.(object)
				value = m[part]
			}
			if value != nil {
				values[req.Field] = fmt.Sprint(value)
			}
		}
		if !l.Empty() {
			set := labels.Set{}
			raw, _ := meta["labels"].(object)
			for k, v := range raw {
				set[k] = v.(string)
			}
			if !l.Matches(set) {
				continue
			}
		}
		if f.Matches(values) {
			result = append(result, clone(obj).(object))
		}
	}
	return result, nil
}

// Use observed fields for relationship discovery without fetching an OpenAPI schema.
func (p *Provider) GetOpenAPIResourceSpecs() (map[string][]string, error) {
	return p.ObservedFields(""), nil
}

// ObservedFields derives field paths from resources visible in this namespace.
func (p *Provider) ObservedFields(namespace string) map[string][]string {
	observed := make(map[string]map[string]bool)
	for _, obj := range p.objects {
		if ns, _ := obj["metadata"].(object)["namespace"].(string); namespace != "" && ns != "" && ns != namespace {
			continue
		}
		kind := obj["kind"].(string)
		if observed[kind] == nil {
			observed[kind] = make(map[string]bool)
		}
		collectFields(observed[kind], "", obj)
	}
	specs := make(map[string][]string)
	for kind, paths := range observed {
		specs[kind] = slices.Sorted(maps.Keys(paths))
	}
	return specs
}

func collectFields(paths map[string]bool, path string, value any) {
	if path != "" {
		paths[path] = true
	}
	switch path {
	case "metadata.labels", "metadata.annotations", "metadata.managedFields", "data", "stringData":
		return
	}
	switch v := value.(type) {
	case object:
		for k, child := range v {
			if !strings.ContainsAny(k, ".[]/") {
				collectFields(paths, strings.TrimPrefix(path+"."+k, "."), child)
			}
		}
	case []any:
		for _, item := range v {
			collectFields(paths, path+"[]", item)
		}
	}
}

var readOnly = errors.New("manifest provider is read-only")

func (*Provider) DeleteK8sResources(string, string, string, bool) error       { return readOnly }
func (*Provider) CreateK8sResource(string, string, string, any, bool) error   { return readOnly }
func (*Provider) PatchK8sResource(string, string, string, []byte, bool) error { return readOnly }
func (*Provider) CreateProviderForContext(string) (provider.Provider, error) {
	return nil, errors.New("manifest provider does not support contexts")
}
