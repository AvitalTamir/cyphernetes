package core

import (
	"reflect"
	"testing"
)

func TestRelationshipPairsKeepScopeAndEvidence(t *testing.T) {
	rule, err := findRuleByRelationshipType(ServiceExposePod)
	if err != nil {
		t.Fatal(err)
	}
	prod := testService("web", "prod", "web")
	dev := testService("web", "dev", "web")
	a, b := testPod("web-a", "prod", "web", 1), testPod("web-b", "prod", "web", 1)
	c := testPod("web-a", "dev", "web", 1)
	pairs := matchRelationshipPairs([]map[string]interface{}{a, b, c}, []map[string]interface{}{prod, dev}, rule, Left)
	want := []relationshipPair{
		{Left: prod, Right: a, Criterion: rule.MatchCriteria[0], Reversed: true},
		{Left: prod, Right: b, Criterion: rule.MatchCriteria[0], Reversed: true},
		{Left: dev, Right: c, Criterion: rule.MatchCriteria[0], Reversed: true},
	}
	if !reflect.DeepEqual(pairs, want) {
		t.Fatalf("unexpected Service/Pod pairs: %#v", pairs)
	}
}

func TestRelationshipReferenceScope(t *testing.T) {
	type object = map[string]interface{}
	matches := func(relationship RelationshipType, a, b object) bool {
		t.Helper()
		rule, err := findRuleByRelationshipType(relationship)
		if err != nil {
			t.Fatal(err)
		}
		return len(matchRelationshipPairs([]object{a}, []object{b}, rule, Right)) == 1
	}
	pod := testPod("web-1", "prod", "web", 1)
	pod["metadata"].(object)["ownerReferences"] = []interface{}{
		object{"name": "web", "kind": "ReplicaSet", "uid": "old", "apiVersion": "apps/v1beta1"},
		object{"name": "web", "kind": "Job", "uid": "new"},
	}
	meta := object{"name": "web", "namespace": "prod", "uid": "new"}
	owner := object{"kind": "ReplicaSet", "apiVersion": "apps/v1", "metadata": meta}
	if matches(ReplicasetOwnPod, pod, owner) {
		t.Fatal("a replacement ReplicaSet or different owner kind should not match")
	}
	meta["uid"] = "old"
	if !matches(ReplicasetOwnPod, pod, owner) {
		t.Fatal("owner from another version in the same API group should match")
	}
	meta["namespace"] = "dev"
	if matches(ReplicasetOwnPod, pod, owner) {
		t.Fatal("a namespaced owner must be in the same namespace")
	}
	meta["namespace"] = "prod"
	owner["apiVersion"] = "other/v1"
	if matches(ReplicasetOwnPod, pod, owner) {
		t.Fatal("owner with the same kind from another API group should not match")
	}

	pod["spec"] = object{"ephemeralContainers": []any{object{
		"envFrom": []any{object{"configMapRef": object{"name": "settings"}}},
		"env":     []any{object{"valueFrom": object{"configMapKeyRef": object{"name": "flags"}}}},
	}}}
	for _, name := range []string{"settings", "flags"} {
		config := object{"metadata": object{"name": name, "namespace": "prod"}}
		if !matches("CONFIGMAP_INSPEC_PODS", pod, config) {
			t.Errorf("missing ephemeral container reference to ConfigMap %q", name)
		}
	}

	hook := object{"webhooks": []interface{}{
		object{"clientConfig": object{"service": object{"name": "web", "namespace": "prod"}}},
		object{"clientConfig": object{"service": object{"name": "other", "namespace": "dev"}}},
	}}
	if !matches(MutatingWebhookTargetService, hook, testService("web", "prod", "web")) ||
		matches(MutatingWebhookTargetService, hook, testService("web", "dev", "web")) {
		t.Fatal("webhook must use the name and namespace from one service reference")
	}

	ref := object{"metadata": object{"namespace": "prod"}, "spec": object{"targetRef": object{"name": "web", "namespace": "dev"}}}
	criterion := MatchCriterion{FieldA: "$.spec.targetRef.name", FieldB: "$.metadata.name", ComparisonType: ExactMatch}
	if !matchByCriterion(ref, testService("web", "dev", "web"), criterion) ||
		matchByCriterion(ref, testService("web", "prod", "web"), criterion) {
		t.Fatal("an explicit reference namespace must override the source namespace")
	}

	claim := object{"metadata": object{"namespace": "prod"}, "spec": object{"volumeName": "disk"}}
	if !matches(PVCToPV, claim, object{"metadata": object{"name": "disk"}}) {
		t.Fatal("namespaced PVC should match its cluster-scoped volume")
	}
}

type captureServiceProvider struct {
	*hardeningProvider
	body map[string]interface{}
}

func (p *captureServiceProvider) CreateK8sResource(_, _, _ string, body interface{}, _ bool) error {
	p.body = body.(map[string]interface{})
	return nil
}

func TestDeploymentServiceUsesTemplateLabels(t *testing.T) {
	type object = map[string]interface{}
	provider := &captureServiceProvider{hardeningProvider: newHardeningProvider()}
	deploy := provider.resources["Deployment"][0]
	spec := deploy["spec"].(object)
	labels := spec["template"].(object)["metadata"].(object)["labels"].(object)
	labels["track"] = "stable"
	provider.resources["Service"][0]["spec"].(object)["selector"] = object{"track": "stable"}
	executor, _ := NewQueryExecutor(provider)
	result := executeTestQuery(t, executor, `MATCH (d:Deployment {name: "deploy-a"})->(s:Service) RETURN s.metadata.name AS name`)
	assertFirstValue(t, result, "s", "name", "svc-a")

	executeTestQuery(t, executor, `MATCH (d:Deployment {name: "deploy-a"}) CREATE (d)->(s:Service)`)
	want := object{"selector": labels, "ports": []interface{}{object{"port": 80}}}
	if !reflect.DeepEqual(provider.body["spec"], want) {
		t.Fatalf("service spec = %#v, want %#v", provider.body["spec"], want)
	}
}
