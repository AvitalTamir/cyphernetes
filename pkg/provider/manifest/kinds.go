package manifest

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

type resourceKind struct {
	schema.GroupVersionResource
	cluster bool
	aliases []string
}

// Without discovery, built-ins must still resolve when a manifest contains zero
// objects of that kind (for example, WHERE NOT (s)->(:Pod)).
func builtins() map[schema.GroupKind]resourceKind {
	kinds := make(map[schema.GroupKind]resourceKind)
	add := func(api string, cluster bool, names ...string) {
		for _, name := range names {
			parts := strings.Fields(name)
			gvk := schema.FromAPIVersionAndKind(api, parts[0])
			kinds[gvk.GroupKind()] = resourceKind{gvk.GroupVersion().WithResource(plural(gvk.Kind)), cluster, parts[1:]}
		}
	}
	add("v1", false, "Pod po", "Service svc", "Endpoints ep", "ConfigMap cm", "Secret", "ServiceAccount sa",
		"PersistentVolumeClaim pvc", "ReplicationController rc", "Event ev", "ResourceQuota quota", "LimitRange limits", "PodTemplate")
	add("v1", true, "Namespace ns", "Node no", "PersistentVolume pv", "ComponentStatus cs")
	add("apps/v1", false, "Deployment deploy", "StatefulSet sts", "DaemonSet ds", "ReplicaSet rs", "ControllerRevision")
	add("batch/v1", false, "Job", "CronJob cj")
	add("networking.k8s.io/v1", false, "Ingress ing", "NetworkPolicy netpol")
	add("networking.k8s.io/v1", true, "IngressClass", "IPAddress", "ServiceCIDR")
	add("discovery.k8s.io/v1", false, "EndpointSlice")
	add("autoscaling/v2", false, "HorizontalPodAutoscaler hpa")
	add("policy/v1", false, "PodDisruptionBudget pdb")
	add("rbac.authorization.k8s.io/v1", true, "ClusterRole", "ClusterRoleBinding")
	add("rbac.authorization.k8s.io/v1", false, "Role", "RoleBinding")
	add("apiextensions.k8s.io/v1", true, "CustomResourceDefinition crd crds")
	add("apiregistration.k8s.io/v1", true, "APIService")
	add("admissionregistration.k8s.io/v1", true, "MutatingWebhookConfiguration", "ValidatingWebhookConfiguration",
		"ValidatingAdmissionPolicy", "ValidatingAdmissionPolicyBinding")
	add("storage.k8s.io/v1", true, "StorageClass sc", "CSIDriver", "CSINode", "VolumeAttachment")
	add("storage.k8s.io/v1", false, "CSIStorageCapacity")
	add("certificates.k8s.io/v1", true, "CertificateSigningRequest csr")
	add("coordination.k8s.io/v1", false, "Lease")
	add("node.k8s.io/v1", true, "RuntimeClass")
	add("scheduling.k8s.io/v1", true, "PriorityClass pc")
	return kinds
}

func plural(kind string) string {
	s := strings.ToLower(kind)
	switch {
	case s == "endpoints":
		return s
	case strings.HasSuffix(s, "s"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"):
		return s + "es"
	case strings.HasSuffix(s, "y") && len(s) > 1 && !strings.ContainsRune("aeiou", rune(s[len(s)-2])):
		return s[:len(s)-1] + "ies"
	}
	return s + "s"
}

func (p *Provider) registerCRD(obj object) error {
	var spec struct {
		Group, Scope, Version string
		Names                 struct {
			Kind, Singular, Plural string
			ShortNames             []string
		}
		Versions []struct {
			Name    string
			Storage bool
		}
	}
	raw, err := json.Marshal(obj["spec"])
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		return err
	}
	for _, version := range spec.Versions {
		if version.Storage || spec.Version == "" {
			spec.Version = version.Name
		}
	}
	n := spec.Names
	if n.Kind == "" || n.Plural == "" || spec.Group == "" || spec.Version == "" || (spec.Scope != "Cluster" && spec.Scope != "Namespaced") {
		return fmt.Errorf("invalid CRD, expected group, version, scope and kind/plural names")
	}
	gv := schema.GroupVersion{Group: spec.Group, Version: spec.Version}
	if n.Singular != "" {
		n.ShortNames = append(n.ShortNames, n.Singular)
	}
	p.kinds[gv.WithKind(n.Kind).GroupKind()] = resourceKind{gv.WithResource(n.Plural), spec.Scope == "Cluster", n.ShortNames}
	return nil
}

func (p *Provider) FindGVR(kind string) (schema.GroupVersionResource, error) {
	name, group, qualified := strings.Cut(strings.ToLower(kind), ".")
	if qualified && name == "core" {
		name, group = group, ""
	}
	var result schema.GroupVersionResource
	for key, def := range p.kinds {
		if qualified && key.Group != group {
			continue
		}
		if !strings.EqualFold(key.Kind, name) && def.Resource != name && !slices.Contains(def.aliases, name) {
			continue
		}
		if !result.Empty() {
			return schema.GroupVersionResource{}, fmt.Errorf("ambiguous resource kind %q, specify its API group", kind)
		}
		result = def.GroupVersionResource
	}
	if result.Empty() {
		return result, fmt.Errorf("resource %q not found in manifests", kind)
	}
	return result, nil
}

func (p *Provider) GetKnownResourceKinds() []string {
	names := make(map[string]bool)
	for _, def := range p.kinds {
		names[def.Resource] = true
	}
	return slices.Sorted(maps.Keys(names))
}
