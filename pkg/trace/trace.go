// Package trace follows Kubernetes traffic paths and retains incomplete hops.
package trace

import (
	"fmt"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
	v1 "k8s.io/api/core/v1"
	discovery "k8s.io/api/discovery/v1"
	networking "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/validation"
)

type Report struct {
	Graph    core.Graph `json:"graph"`
	Findings []Finding  `json:"findings"`
	Query    string     `json:"query"`
}

type Finding struct {
	Resource string `json:"resource"`
	Status   string `json:"status"`
	Message  string `json:"message"`
}

type trace struct {
	Report
	provider  provider.Provider
	namespace string
	nodes     map[core.Node]bool
	pods      map[string]types.UID
	services  []core.Node
}

// Run follows ingress/NAME or service/NAME in one namespace. A failed read
// produces an unknown finding so other backends can still be checked.
func Run(p provider.Provider, namespace, target string) (Report, error) {
	kind, name, _ := strings.Cut(target, "/")
	kind = strings.ToLower(kind)
	if p == nil || len(validation.IsDNS1123Label(namespace)) != 0 {
		return Report{}, fmt.Errorf("trace requires a provider and one namespace")
	}
	if (kind != "ingress" && kind != "service") || len(validation.IsDNS1123Subdomain(name)) != 0 {
		return Report{}, fmt.Errorf("expected ingress/NAME or service/NAME")
	}
	t := &trace{provider: p, namespace: namespace, nodes: map[core.Node]bool{}, pods: map[string]types.UID{}}
	t.Graph.Edges = []core.Edge{}
	pattern := fmt.Sprintf("(s:Service {name: %q, namespace: %q})", name, namespace)
	if kind == "ingress" {
		pattern = fmt.Sprintf("(i:Ingress {name: %q, namespace: %q})->(s:Service {namespace: %q})", name, namespace, namespace)
		t.ingress(name)
	} else {
		t.service(t.node("Service", name))
	}
	// An endpoint can target a Pod selected by a later Ingress backend.
	for _, service := range t.services {
		t.endpoints(service)
	}
	t.Query = fmt.Sprintf("MATCH %s->(e:EndpointSlice {namespace: %q})->(p:Pod {namespace: %q}) RETURN s.metadata.name, e.endpoints, p.metadata.name, p.status.conditions", pattern, namespace, namespace)
	if len(t.pods) != 0 {
		t.events(t.Graph.Nodes[0])
	}
	return t.Report, nil
}

func (t *trace) node(kind, name string) core.Node {
	n := core.Node{Id: strings.ToLower(kind), Kind: kind, Name: name, Namespace: t.namespace}
	if !t.nodes[n] {
		t.nodes[n] = true
		t.Graph.Nodes = append(t.Graph.Nodes, n)
	}
	return n
}

func (t *trace) note(n core.Node, status, message string) {
	t.Findings = append(t.Findings, Finding{n.Key(), status, message})
}

func (t *trace) link(a, b core.Node, relation core.RelationshipType, evidence string) {
	t.Graph.Edges = append(t.Graph.Edges, core.Edge{From: a.Key(), To: b.Key(), Type: string(relation), Evidence: evidence})
}

// Decode only the requested resource type. An unavailable API or invalid
// response is different from an empty, successful list.
func read[T any](t *trace, source core.Node, kind, field, label string) ([]T, bool) {
	raw, err := t.provider.GetK8sResources(kind, field, label, t.namespace)
	if err != nil {
		t.note(source, "unknown", fmt.Sprintf("could not read %s: %v", kind, err))
		return nil, false
	}
	items, ok := raw.([]map[string]any)
	if !ok {
		t.note(source, "unknown", fmt.Sprintf("unexpected %s response %T", kind, raw))
		return nil, false
	}
	result := make([]T, len(items))
	for i, item := range items {
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(item, &result[i]); err != nil {
			t.note(source, "unknown", fmt.Sprintf("could not decode %s: %v", kind, err))
			return nil, false
		}
	}
	return result, true
}

func (t *trace) ingress(name string) {
	n := t.node("Ingress", name)
	items, ok := read[networking.Ingress](t, n, "Ingress", "metadata.name="+name, "")
	if !ok {
		return
	}
	if len(items) == 0 {
		t.note(n, "warning", "Ingress not found")
		return
	}
	seen := map[string]bool{}
	backend := func(path string, b networking.IngressBackend) {
		if b.Service == nil || b.Service.Name == "" {
			t.note(n, "unknown", path+" does not reference a Service")
			return
		}
		s := t.node("Service", b.Service.Name)
		evidence := path + " references Service " + s.Name
		t.note(n, "ok", evidence)
		t.link(n, s, core.Route, evidence)
		if !seen[s.Name] {
			seen[s.Name] = true
			t.service(s)
		}
	}
	spec := items[0].Spec
	if spec.DefaultBackend != nil {
		backend("spec.defaultBackend", *spec.DefaultBackend)
	}
	for _, rule := range spec.Rules {
		if rule.HTTP != nil {
			for _, path := range rule.HTTP.Paths {
				backend(rule.Host+path.Path, path.Backend)
			}
		}
	}
	if len(t.Findings) == 0 {
		t.note(n, "warning", "Ingress has no backends")
	}
}

func (t *trace) service(n core.Node) {
	items, ok := read[v1.Service](t, n, "Service", "metadata.name="+n.Name, "")
	if !ok {
		return
	}
	if len(items) == 0 {
		t.note(n, "warning", "Service not found")
		return
	}
	spec := items[0].Spec
	if spec.Type == v1.ServiceTypeExternalName {
		t.note(n, "ok", "ExternalName points to "+spec.ExternalName)
		return
	}
	if len(spec.Selector) == 0 {
		t.note(n, "unknown", "Service has no selector, cannot infer Pods")
	} else {
		selector := labels.Set(spec.Selector).String()
		pods, ok := read[v1.Pod](t, n, "Pod", "", selector)
		if ok && len(pods) == 0 {
			t.note(n, "warning", "no Pods match selector "+selector)
		}
		for _, pod := range pods {
			p := t.node("Pod", pod.Name)
			t.link(n, p, core.ServiceExposePod, "spec.selector "+selector)
			t.note(n, "ok", "selector "+selector+" matches "+p.Name)
			t.pods[p.Name] = pod.UID
			t.readiness(p, pod.Status.Conditions)
		}
	}
	t.services = append(t.services, n)
}

func (t *trace) endpoints(n core.Node) {
	selector := discovery.LabelServiceName + "=" + n.Name
	slices, ok := read[discovery.EndpointSlice](t, n, "EndpointSlice", "", selector)
	if ok && len(slices) == 0 {
		t.note(n, "warning", "no EndpointSlices found for "+selector)
	}
	for _, slice := range slices {
		e := t.node("EndpointSlice", slice.Name)
		t.link(n, e, core.ServiceHasEndpointSlice, selector)
		ready, unknown := 0, 0
		for _, endpoint := range slice.Endpoints {
			if endpoint.Conditions.Ready == nil {
				unknown++
			} else if *endpoint.Conditions.Ready {
				ready++
			}
			if ref := endpoint.TargetRef; ref != nil && t.selectedPod(*ref) {
				t.link(e, t.node("Pod", ref.Name), core.EndpointSliceTargetPod, "endpoints[].targetRef.name="+ref.Name)
			}
		}
		status := "ok"
		if ready == 0 {
			status = "warning"
			if unknown > 0 {
				status = "unknown"
			}
		}
		t.note(e, status, fmt.Sprintf("%d ready endpoints out of %d (%d unknown)", ready, len(slice.Endpoints), unknown))
	}
}

func (t *trace) readiness(n core.Node, conditions []v1.PodCondition) {
	for _, c := range conditions {
		if c.Type == v1.PodReady {
			status := "unknown"
			if c.Status == v1.ConditionTrue {
				status = "ok"
			} else if c.Status == v1.ConditionFalse {
				status = "warning"
			}
			t.note(n, status, strings.TrimSpace("Ready="+string(c.Status)+" "+c.Reason+" "+c.Message))
			return
		}
	}
	t.note(n, "unknown", "Pod has no Ready condition")
}

// A Pod can be recreated under the same name after an event was recorded.
func (t *trace) selectedPod(ref v1.ObjectReference) bool {
	uid, ok := t.pods[ref.Name]
	return ok && ref.Kind == "Pod" && (ref.Namespace == "" || ref.Namespace == t.namespace) &&
		(uid == "" || ref.UID == "" || uid == ref.UID)
}

func (t *trace) events(root core.Node) {
	events, _ := read[v1.Event](t, root, "core.events", "type=Warning,involvedObject.kind=Pod", "")
	for _, event := range events {
		if event.Type != v1.EventTypeWarning || !t.selectedPod(event.InvolvedObject) {
			continue
		}
		pod := t.node("Pod", event.InvolvedObject.Name)
		t.link(pod, t.node("Event", event.Name), "POD_WARNING", "involvedObject.name="+pod.Name)
		t.note(pod, "warning", event.Reason+": "+event.Message)
	}
}
