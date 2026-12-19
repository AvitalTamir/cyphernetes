package core

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ResourceRef identifies an object across API versions and snapshots.
type ResourceRef struct {
	Group     string `json:"group,omitempty"`
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
}

func (r ResourceRef) String() string {
	kind := schema.GroupKind{Group: r.Group, Kind: r.Kind}
	return Node{Kind: kind.String(), Namespace: r.Namespace, Name: r.Name}.Key()
}

// Change describes one resource or one relationship without exposing object contents.
type Change struct {
	Event        string           `json:"event"`
	Resource     ResourceRef      `json:"resource"`
	Relationship RelationshipType `json:"relationship,omitempty"`
	Target       ResourceRef      `json:"target,omitzero"`
}

func (c Change) String() string {
	text := c.Event + " " + c.Resource.String()
	if c.Relationship != "" {
		text += " -[" + string(c.Relationship) + "]-> " + c.Target.String()
	}
	return text
}

// Diff compares manifest resources and the relationships that exist in each set.
// Only objects can change in place. Retargeting a link removes one and adds another.
func Diff(before, after []map[string]any) ([]Change, error) {
	old, err := diffGraph(before)
	if err != nil {
		return nil, fmt.Errorf("before: %w", err)
	}
	current, err := diffGraph(after)
	if err != nil {
		return nil, fmt.Errorf("after: %w", err)
	}

	changes := []Change{}
	for key, obj := range old {
		if next, ok := current[key]; !ok {
			key.Event = "removed"
		} else if !reflect.DeepEqual(obj, next) {
			key.Event = "changed"
		} else {
			continue
		}
		changes = append(changes, key)
	}
	for key := range current {
		if _, ok := old[key]; !ok {
			key.Event = "added"
			changes = append(changes, key)
		}
	}
	slices.SortFunc(changes, func(a, b Change) int { return strings.Compare(a.String(), b.String()) })
	return changes, nil
}

// Restrict built-in rules to their Kubernetes API groups. A custom resource
// named Service, for example, should never pick up a core Service's edges.
var builtinKinds = map[string]string{
	"Pod": "pods", "Service": "services", "Endpoints": "endpoints", "Namespace": "namespaces",
	"PersistentVolume": "persistentvolumes", "PersistentVolumeClaim": "persistentvolumeclaims", "ConfigMap": "configmaps",
	"Deployment.apps": "deployments", "ReplicaSet.apps": "replicasets", "DaemonSet.apps": "daemonsets", "StatefulSet.apps": "statefulsets",
	"Job.batch": "jobs", "CronJob.batch": "cronjobs", "HorizontalPodAutoscaler.autoscaling": "horizontalpodautoscalers",
	"Ingress.networking.k8s.io": "ingresses", "NetworkPolicy.networking.k8s.io": "networkpolicies",
	"EndpointSlice.discovery.k8s.io":                              "endpointslices",
	"PodDisruptionBudget.policy":                                  "poddisruptionbudgets",
	"MutatingWebhookConfiguration.admissionregistration.k8s.io":   "mutatingwebhookconfigurations",
	"ValidatingWebhookConfiguration.admissionregistration.k8s.io": "validatingwebhookconfigurations",
}

func diffRef(obj map[string]any) (ResourceRef, error) {
	node, err := resourceNode("", obj)
	if err != nil {
		return ResourceRef{}, err
	}
	version, _ := obj["apiVersion"].(string)
	kind := obj["kind"].(string)
	group := schema.FromAPIVersionAndKind(version, kind).Group
	return ResourceRef{Group: group, Kind: kind, Namespace: node.Namespace, Name: node.Name}, nil
}

// Use Change with an empty Event as the identity. Edges carry no object data.
func diffGraph(objects []map[string]any) (map[Change]map[string]any, error) {
	graph := make(map[Change]map[string]any)
	byKind := map[string][]map[string]any{"*": objects}
	for i, obj := range objects {
		ref, err := diffRef(obj)
		if err != nil {
			return nil, fmt.Errorf("object %d: %w", i+1, err)
		}
		key := Change{Resource: ref}
		if _, ok := graph[key]; ok {
			return nil, fmt.Errorf("duplicate resource %s", ref)
		}
		kind := builtinKinds[schema.GroupKind{Group: ref.Group, Kind: ref.Kind}.String()]
		byKind[kind] = append(byKind[kind], obj)

		// Compare desired state without status or server-generated metadata.
		// Match against the originals so owner references still check UIDs.
		body := maps.Clone(obj)
		delete(body, "status")
		meta := maps.Clone(obj["metadata"].(map[string]any))
		for _, field := range []string{"managedFields", "resourceVersion", "generation", "uid", "creationTimestamp", "selfLink"} {
			delete(meta, field)
		}
		body["metadata"] = meta
		graph[key] = body
	}
	for _, rule := range GetRelationshipRules() {
		// Selector and ownership criteria have the dependent on the left.
		direction := Right
		switch rule.Relationship {
		case ServiceExposeDeployment, ServiceExposePod, ServiceExposeStatefulset, ServiceExposeDaemonset, ServiceExposeReplicaset,
			ServiceHasEndpoints, ServiceHasEndpointSlice, DeploymentOwnReplicaset, ReplicasetOwnPod, StatefulsetOwnPod,
			DaemonsetOwnPod, JobOwnPod, CronJobOwnPod, CronJobOwnJob, PVCToPod:
			direction = Left
		}
		for _, pair := range matchRelationshipPairs(byKind[rule.KindA], byKind[rule.KindB], rule, direction) {
			from, _ := diffRef(pair.Left)
			to, _ := diffRef(pair.Right)
			graph[Change{Resource: from, Relationship: rule.Relationship, Target: to}] = nil
		}
	}
	return graph, nil
}
