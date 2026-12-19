package core

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/AvitalTamir/jsonpath"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type relationshipResource struct {
	object, metadata map[string]interface{}
	namespace        string
	fields           []interface{}
}

// A reference's name, namespace, kind and UID must come from the same list item.
func (c MatchCriterion) isObjectReference() bool {
	return c.ComparisonType == ExactMatch && c.FieldB == "$.metadata.name" &&
		c.FieldA != "$.metadata.name" && strings.HasSuffix(c.FieldA, ".name")
}

// Compile each path once, and look it up once per resource instead of once per pair.
func prepareRelationshipResources(resources []map[string]interface{}, criteria []MatchCriterion, source bool) []relationshipResource {
	out := make([]relationshipResource, len(resources))
	for i, obj := range resources {
		meta, _ := getResourceMetadata(obj)
		ns, _ := meta["namespace"].(string)
		out[i] = relationshipResource{obj, meta, ns, make([]interface{}, len(criteria))}
	}
	for i, c := range criteria {
		path := c.FieldB
		if source {
			path = c.FieldA
			if c.isObjectReference() {
				path = strings.TrimSuffix(path, ".name")
			}
		}
		if path == "" {
			continue
		}
		compiled, err := jsonpath.Compile(strings.ReplaceAll(path, "[]", ""))
		if err != nil {
			continue
		}
		compiled = fixCompiledPath(compiled)
		for j, obj := range resources {
			out[j].fields[i], _ = compiled.Lookup(obj)
		}
	}
	return out
}

func matchReference(value interface{}, namespace string, target relationshipResource) bool {
	switch ref := value.(type) {
	case []interface{}:
		for _, item := range ref {
			if matchReference(item, namespace, target) {
				return true
			}
		}
	case map[string]interface{}:
		if name, _ := ref["name"].(string); name == "" || name != target.metadata["name"] {
			return false
		}
		if ns, _ := ref["namespace"].(string); ns != "" {
			if ns != target.namespace {
				return false
			}
		} else if namespace != "" && target.namespace != "" && namespace != target.namespace {
			return false
		}
		if kind, _ := ref["kind"].(string); kind != "" && kind != target.object["kind"] {
			return false
		}
		if uid, _ := ref["uid"].(string); uid != "" && target.metadata["uid"] != nil && uid != target.metadata["uid"] {
			return false
		}
		// Different API versions of the same group can describe the same object.
		version, _ := ref["apiVersion"].(string)
		targetVersion, _ := target.object["apiVersion"].(string)
		return version == "" || targetVersion == "" ||
			schema.FromAPIVersionAndKind(version, "").Group == schema.FromAPIVersionAndKind(targetVersion, "").Group
	}
	return false
}

func matchRelationshipFields(a, b relationshipResource, criterion MatchCriterion, i int) bool {
	fieldA, fieldB := a.fields[i], b.fields[i]
	if fieldA == nil || fieldB == nil {
		return false
	}
	if criterion.isObjectReference() {
		return matchReference(fieldA, a.namespace, b)
	}
	if a.namespace != "" && b.namespace != "" && a.namespace != b.namespace {
		return false
	}
	switch criterion.ComparisonType {
	case ContainsAll:
		labels, _ := fieldA.(map[string]interface{})
		selector, _ := fieldB.(map[string]interface{})
		return matchContainsAll(labels, selector)
	case ExactMatch:
		return matchFields(fieldA, fieldB)
	case StringContains:
		return strings.Contains(fmt.Sprint(fieldA), fmt.Sprint(fieldB))
	}
	return false
}

func matchFields(fieldA, fieldB interface{}) bool {
	switch value := fieldA.(type) {
	case []interface{}:
		for _, element := range value {
			if matchFields(element, fieldB) {
				return true
			}
		}
	case map[string]interface{}:
		for _, element := range value {
			if matchFields(element, fieldB) {
				return true
			}
		}
	default:
		return fieldA == fieldB
	}
	return false
}

func matchContainsAll(labels, selector map[string]interface{}) bool {
	if len(selector) == 0 || len(labels) == 0 {
		return false
	}
	// validate all labels in the selector exist on the labels and match
	for key, value := range selector {
		if !reflect.ValueOf(value).Comparable() || labels[key] != value {
			return false
		}
	}
	return true
}

// Show only the matched reference or selector, never the entire object.
func (p relationshipPair) evidence() string {
	a, b := p.Left, p.Right
	if p.Reversed {
		a, b = b, a
	}
	c := p.Criterion
	left := fmt.Sprint(a["kind"]) + strings.TrimPrefix(c.FieldA, "$")
	right := fmt.Sprint(b["kind"]) + strings.TrimPrefix(c.FieldB, "$")
	switch c.ComparisonType {
	case ContainsAll:
		selector := navigateJSONPath(b, strings.TrimPrefix(c.FieldB, "$."))
		return fmt.Sprintf("%s contains %s %v", left, right, selector)
	case ExactMatch:
		if c.FieldB == "$.metadata.name" {
			meta, _ := getResourceMetadata(b)
			return fmt.Sprintf("%s matches %s (%s)", left, right, meta["name"])
		}
	}
	return fmt.Sprintf("%s %s %s", left, c.ComparisonType, right)
}
