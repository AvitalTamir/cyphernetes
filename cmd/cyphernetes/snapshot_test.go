package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type snapshotProvider struct {
	provider.Provider
	reads []string
}

func (p *snapshotProvider) FindGVR(kind string) (schema.GroupVersionResource, error) {
	resource := map[string]string{"po": "pods", "pod": "pods", "sec": "secrets", "core.secrets": "secrets", "svc": "services"}[kind]
	if resource == "" {
		return schema.GroupVersionResource{}, fmt.Errorf("unknown kind %q", kind)
	}
	return schema.GroupVersionResource{Resource: resource, Version: "v1"}, nil
}

func (p *snapshotProvider) GetK8sResources(kind, _, _, namespace string) (any, error) {
	p.reads = append(p.reads, kind+"/"+namespace)
	if kind == "svc" {
		return nil, fmt.Errorf("forbidden")
	}
	return []map[string]any{{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"name": "api", "namespace": namespace, "managedFields": []any{}},
	}}, nil
}

func TestSnapshot(t *testing.T) {
	var out bytes.Buffer
	p := &snapshotProvider{}
	if err := writeSnapshot(&out, p, "Pod, po", "shop"); err != nil {
		t.Fatal(err)
	}
	var list struct {
		APIVersion, Kind string
		Items            []map[string]any
	}
	if err := json.Unmarshal(out.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.APIVersion != "v1" || list.Kind != "List" || len(list.Items) != 1 || list.Items[0]["kind"] != "Pod" || strings.Contains(out.String(), "managedFields") {
		t.Fatalf("unexpected list %s", out.String())
	}
	if len(p.reads) != 1 || p.reads[0] != "pod/shop" {
		t.Fatalf("unexpected reads: %v", p.reads)
	}
}

func TestSnapshotFailsWithoutPartialOutput(t *testing.T) {
	for _, kind := range []string{"sec", "core.Secrets", "svc", "unknown", ""} {
		var out bytes.Buffer
		p := &snapshotProvider{}
		if err := writeSnapshot(&out, p, "po,"+kind, ""); err == nil || out.Len() > 0 {
			t.Fatalf("snapshot po,%s: err=%v output=%q", kind, err, out.String())
		}
		if kind != "svc" && len(p.reads) != 1 {
			t.Fatalf("unexpected reads: %v", p.reads)
		}
	}
}
