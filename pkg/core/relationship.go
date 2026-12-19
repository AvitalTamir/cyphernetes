package core

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/gobwas/glob"
	"gopkg.in/yaml.v2"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	relationshipsMutex  sync.RWMutex
	relationships       = make(map[string][]string)
	potentialKindsCache = make(map[string][]string) // kind -> potential kinds
	potentialKindsMutex sync.RWMutex
)

func AddRelationshipRule(rule RelationshipRule) {
	relationshipsMutex.Lock()
	defer relationshipsMutex.Unlock()
	relationshipRules = append(relationshipRules, rule)
}

func GetRelationshipRules() []RelationshipRule {
	relationshipsMutex.RLock()
	defer relationshipsMutex.RUnlock()
	return relationshipRules
}

func findRuleByRelationshipType(relType RelationshipType) (RelationshipRule, error) {
	for _, rule := range GetRelationshipRules() {
		if rule.Relationship == relType {
			return rule, nil
		}
	}
	return RelationshipRule{}, fmt.Errorf("no rule found for relationship type: %s", relType)
}

type relationshipPair struct {
	Left, Right map[string]interface{}
	Criterion   MatchCriterion
	Reversed    bool
}

// Keep the original endpoints together. A resource can participate in many matches.
func matchRelationshipPairs(resourcesA, resourcesB []map[string]interface{}, rule RelationshipRule, direction Direction) []relationshipPair {
	if len(resourcesA) == 0 || len(resourcesB) == 0 {
		return nil
	}
	a := prepareRelationshipResources(resourcesA, rule.MatchCriteria, true)
	b := prepareRelationshipResources(resourcesB, rule.MatchCriteria, false)
	var pairs []relationshipPair
	for _, source := range a {
		for _, target := range b {
			if pair, ok := matchPair(source, target, rule, direction == Left); ok {
				pairs = append(pairs, pair)
			}
		}
	}
	return pairs
}

func matchPair(a, b relationshipResource, rule RelationshipRule, reversed bool) (relationshipPair, bool) {
	for i, criterion := range rule.MatchCriteria {
		if matchRelationshipFields(a, b, criterion, i) {
			if reversed {
				a, b = b, a
			}
			return relationshipPair{Left: a.object, Right: b.object, Criterion: criterion, Reversed: reversed}, true
		}
	}
	return relationshipPair{}, false
}

func InitializeRelationships(specs map[string][]string, p provider.Provider) {
	loadUserRules(p)
	rules, kinds := indexRelationships(specs, p, GetRelationshipRules())
	relationshipsMutex.Lock()
	relationshipRules = rules
	relationshipsMutex.Unlock()
	potentialKindsMutex.Lock()
	potentialKindsCache = kinds
	potentialKindsMutex.Unlock()
}

func loadUserRules(p provider.Provider) {
	var kinds []string
	if source, ok := p.(interface{ GetKnownResourceKinds() []string }); ok {
		kinds = source.GetKnownResourceKinds()
	}
	if _, err := loadCustomRelationships(kinds); err != nil && !CleanOutput {
		fmt.Fprintln(os.Stderr, "Error loading custom relationships:", err)
	}
}

// Only a kindless query or an explicit request for all rules needs the full
// index. Build it off to the side so readers never see a partial rule set.
func indexRelationships(specs map[string][]string, p provider.Provider, base []RelationshipRule) ([]RelationshipRule, map[string][]string) {
	rules := inferRelationships(specs, p, base)
	kinds := make(map[string][]string)
	for _, rule := range rules {
		a, err := tryResolveGVR(p, rule.KindA)
		if err != nil {
			continue
		}
		b, err := tryResolveGVR(p, rule.KindB)
		if err != nil {
			continue
		}
		left, right := qualifiedResource(a), qualifiedResource(b)
		kinds[left] = append(kinds[left], right)
		kinds[right] = append(kinds[right], left)
	}
	for kind, list := range kinds {
		slices.Sort(list)
		kinds[kind] = slices.Compact(list)
	}
	return rules, kinds
}

// A CRD can reuse a built-in Kind or plural. Keep its API group in
// graph keys and rule lookups so it never inherits the built-in edges.
var builtinGroups = func() map[string]string {
	groups := make(map[string]string)
	for key, plural := range builtinKinds {
		kind, group, _ := strings.Cut(key, ".")
		groups[kind], groups[plural] = group, group
	}
	return groups
}()

func ruleResource(gvr schema.GroupVersionResource) string {
	if group, ok := builtinGroups[gvr.Resource]; ok && group != gvr.Group {
		return qualifiedResource(gvr)
	}
	return gvr.Resource
}

func qualifiedResource(gvr schema.GroupVersionResource) string {
	if gvr.Group == "" {
		return "core." + gvr.Resource
	}
	return gvr.Resource + "." + gvr.Group
}

var referenceField = regexp.MustCompile(`(\w+?)(Name|KeyRef|Ref)$`)

// Recognize the same name and reference fields for both scoped and full
// discovery. Cache failed lookups too, since many schemas share field names.
func inferRelationships(specs map[string][]string, p provider.Provider, base []RelationshipRule) []RelationshipRule {
	rules := slices.Clone(base)
	for i := range rules {
		rules[i].MatchCriteria = slices.Clip(rules[i].MatchCriteria)
	}
	resolved := map[string]string{}
	resolve := func(kind string) string {
		if v, ok := resolved[kind]; ok {
			return v
		}
		gvr, _ := tryResolveGVR(p, kind)
		resolved[kind] = ruleResource(gvr)
		return resolved[kind]
	}
	for schemaName, fields := range specs {
		kind := extractKindFromSchemaName(schemaName)
		a := resolve(kind)
		if a == "" {
			continue
		}
		for _, field := range fields {
			parts := strings.Split(field, ".")
			name := parts[len(parts)-1]
			var related string
			parent := name == "name" && len(parts) > 1
			if parent {
				related = resolve(parts[len(parts)-2])
			} else if m := referenceField.FindStringSubmatch(name); m != nil {
				related = m[1]
				if m[2] != "Name" {
					field += ".name"
				}
			} else {
				continue
			}
			if related == "" {
				continue
			}
			b := resolve(related)
			if b == "" {
				continue
			}
			typ := RelationshipType(strings.ToUpper(related + "_INSPEC_" + kind))
			idx := slices.IndexFunc(rules, func(r RelationshipRule) bool {
				return r.KindA == a && r.KindB == b && (parent || r.Relationship == typ)
			})
			if idx < 0 {
				idx = len(rules)
				rules = append(rules, RelationshipRule{KindA: a, KindB: b, Relationship: typ})
			}
			criterion := MatchCriterion{FieldA: "$." + field, FieldB: "$.metadata.name", ComparisonType: ExactMatch}
			if parent && slices.ContainsFunc(rules[idx].MatchCriteria, func(c MatchCriterion) bool {
				return c.FieldA == criterion.FieldA && c.FieldB == criterion.FieldB && c.ComparisonType == criterion.ComparisonType
			}) {
				continue
			}
			rules[idx].MatchCriteria = append(rules[idx].MatchCriteria, criterion)
		}
	}
	return rules
}

// Helper function to try resolving GVR with core prefix if ambiguous
func tryResolveGVR(provider provider.Provider, kind string) (schema.GroupVersionResource, error) {
	gvr, err := provider.FindGVR(kind)
	if err != nil {
		if strings.Contains(err.Error(), "ambiguous") {
			// Try with core. prefix
			gvr, err = provider.FindGVR("core." + kind)
			if err == nil {
				return gvr, nil
			}
			// If that fails, try extracting the core option from the ambiguous error
			options := strings.Split(err.Error(), "\n")
			for _, option := range options {
				if strings.HasPrefix(option, "core.") {
					return provider.FindGVR(option)
				}
			}
		}
		return schema.GroupVersionResource{}, err
	}
	return gvr, nil
}

func loadCustomRelationships(knownResourceKinds []string) (int, error) {
	counter := 0
	// Get user's home directory
	home, err := os.UserHomeDir()
	if err != nil {
		return 0, fmt.Errorf("error getting home directory: %v", err)
	}

	// Check if .cyphernetes/relationships.yaml exists
	relationshipsPath := filepath.Join(home, ".cyphernetes", "relationships.yaml")
	if _, err := os.Stat(relationshipsPath); os.IsNotExist(err) {
		return 0, nil
	}

	// Read and parse relationships.yaml
	data, err := os.ReadFile(relationshipsPath)
	if err != nil {
		return 0, fmt.Errorf("error reading relationships file: %v", err)
	}

	type CustomRelationships struct {
		Relationships []RelationshipRule `yaml:"relationships"`
	}

	var customRels CustomRelationships
	if err := yaml.Unmarshal(data, &customRels); err != nil {
		return 0, fmt.Errorf("error parsing relationships file: %v", err)
	}

	// Validate and add custom relationships
	for _, rule := range customRels.Relationships {
		// Validate required fields
		if rule.KindA == "" || rule.KindB == "" {
			return 0, fmt.Errorf("invalid relationship rule: kindA, kindB and relationship are required: %+v", rule)
		}
		if len(rule.MatchCriteria) == 0 {
			return 0, fmt.Errorf("invalid relationship rule: at least one match criterion is required: %+v", rule)
		}

		// Validate each criterion
		for _, criterion := range rule.MatchCriteria {
			if criterion.FieldA == "" || criterion.FieldB == "" {
				return 0, fmt.Errorf("invalid match criterion: fieldA and fieldB are required: %+v", criterion)
			}
			if criterion.ComparisonType != ExactMatch &&
				criterion.ComparisonType != ContainsAll &&
				criterion.ComparisonType != StringContains {
				return 0, fmt.Errorf("invalid comparison type: must be ExactMatch, ContainsAll, or StringContains: %v", criterion.ComparisonType)
			}
		}

		// if there is any glob pattern in the rule's kind, evaluate the glob pattern and
		// find matching resource kinds that is available in the cluster.
		if strings.ContainsAny(rule.KindA, "*?[]{}") {
			globA, err := glob.Compile(rule.KindA)
			if err != nil {
				return 0, err
			}
			for _, gvrName := range knownResourceKinds {
				if !globA.Match(strings.ToLower(gvrName)) {
					continue
				}
				regexRule := RelationshipRule{
					KindA:         strings.ToLower(gvrName),
					KindB:         rule.KindB,
					MatchCriteria: append([]MatchCriterion{}, rule.MatchCriteria...),
					Relationship:  RelationshipType(fmt.Sprintf("%s_%s", rule.Relationship, strings.ToUpper(gvrName))),
				}
				counter++
				AddRelationshipRule(regexRule)
			}
			continue
		}
		// Add to global relationships
		counter++
		AddRelationshipRule(rule)
	}

	return counter, nil
}

func GetRelationships() map[string][]string {
	relationshipsMutex.RLock()
	defer relationshipsMutex.RUnlock()

	return relationships
}

func findRelationshipRulesBetweenKinds(kindA, kindB string) []RelationshipRule {
	return matchingRulesFor(GetRelationshipRules(), kindA, kindB)
}

func matchingRulesFor(rules []RelationshipRule, kindA, kindB string) []RelationshipRule {
	var matchingRules []RelationshipRule
	for _, rule := range rules {
		// Check direct match (order matters)
		if strings.EqualFold(rule.KindA, kindA) && strings.EqualFold(rule.KindB, kindB) {
			matchingRules = append(matchingRules, rule)
		}
		// Check reverse match (order matters)
		if strings.EqualFold(rule.KindA, kindB) && strings.EqualFold(rule.KindB, kindA) {
			matchingRules = append(matchingRules, rule)
		}
	}

	// Sort rules by priority:
	// 1. Hardcoded/special relationships first (those not ending with _BY_PARENT_FIELD)
	// 2. Dynamically discovered relationships last
	slices.SortFunc(matchingRules, func(a, b RelationshipRule) int {
		aIsDynamic := strings.HasSuffix(string(a.Relationship), "_BY_PARENT_FIELD")
		bIsDynamic := strings.HasSuffix(string(b.Relationship), "_BY_PARENT_FIELD")

		if aIsDynamic && !bIsDynamic {
			return 1 // a comes after b
		}
		if !aIsDynamic && bIsDynamic {
			return -1 // a comes before b
		}
		return 0 // maintain relative order
	})

	return matchingRules
}

// Helper function to check if two relationship rules relate to the same resources
// without requiring exact type name matching
func areRelatedRules(ruleA, ruleB RelationshipRule, provider provider.Provider) bool {
	// If the kinds and direction are the same, they are related
	if (strings.EqualFold(ruleA.KindA, ruleB.KindA) && strings.EqualFold(ruleA.KindB, ruleB.KindB)) ||
		(strings.EqualFold(ruleA.KindA, ruleB.KindB) && strings.EqualFold(ruleA.KindB, ruleB.KindA)) {
		return true
	}

	// Try to resolve the GVRs for both rules
	// This will handle cases where one rule uses "configmap" and another uses "configmaps"
	// since the Kubernetes API will resolve both to the same GVR
	kindA1, _ := provider.FindGVR(ruleA.KindA)
	kindB1, _ := provider.FindGVR(ruleA.KindB)
	kindA2, _ := provider.FindGVR(ruleB.KindA)
	kindB2, _ := provider.FindGVR(ruleB.KindB)

	// If the resolved GVRs match in any direction, the rules are related
	return (kindA1 == kindA2 && kindB1 == kindB2) || (kindA1 == kindB2 && kindB1 == kindA2)
}

// Consolidate matching criteria from multiple rules into a single rule
func consolidateMatchingRules(rules []RelationshipRule, provider provider.Provider) RelationshipRule {
	if len(rules) == 0 {
		return RelationshipRule{}
	}

	// Start with the first rule (highest priority one)
	consolidated := rules[0]
	consolidated.MatchCriteria = slices.Clip(consolidated.MatchCriteria)

	// For each additional rule, check if it relates to the same resources
	for i := 1; i < len(rules); i++ {
		// Use the provider to determine if the rules connect the same resources
		if areRelatedRules(consolidated, rules[i], provider) {
			// Add each criterion from the similar rule if it's not already present
			for _, crit := range rules[i].MatchCriteria {
				alreadyExists := false
				for _, existingCrit := range consolidated.MatchCriteria {
					if existingCrit.FieldA == crit.FieldA &&
						existingCrit.FieldB == crit.FieldB &&
						existingCrit.ComparisonType == crit.ComparisonType {
						alreadyExists = true
						break
					}
				}
				if !alreadyExists {
					consolidated.MatchCriteria = append(consolidated.MatchCriteria, crit)
				}
			}
		}
	}

	return consolidated
}

func (q *QueryExecutor) relationshipRule(left, right string) (RelationshipRule, error) {
	if left == "namespaces" || right == "namespaces" {
		return findRuleByRelationshipType(NamespaceHasResource)
	}
	rules, err := q.rulesForPair(left, right)
	if err != nil {
		return RelationshipRule{}, err
	}
	if len(rules) == 0 {
		return RelationshipRule{}, fmt.Errorf("relationship type not found between %s and %s", left, right)
	}
	return consolidateMatchingRules(rules, q.provider), nil
}

func (q *QueryExecutor) matchRelationship(rel *Relationship, state *executionState) ([]relationshipPair, RelationshipType, error) {
	left, right := rel.LeftNode.ResourceProperties, rel.RightNode.ResourceProperties
	a, err := q.findGVR(left.Kind)
	if err != nil {
		return nil, "", err
	}
	b, err := q.findGVR(right.Kind)
	if err != nil {
		return nil, "", err
	}
	rule, err := q.relationshipRule(ruleResource(a), ruleResource(b))
	if err != nil {
		return nil, "", err
	}

	l, _ := state.getResources(left.Name)
	r, _ := state.getResources(right.Name)
	if rule.KindA == ruleResource(b) {
		return matchRelationshipPairs(r, l, rule, Left), rule.Relationship, nil
	}
	return matchRelationshipPairs(l, r, rule, Right), rule.Relationship, nil
}

// Move findExistingRelationshipRule to use a cache of GVR resolutions
func findExistingRelationshipRule(kindA, kindB string, gvrCache map[string]schema.GroupVersionResource) (int, bool) {
	// Get GVRs from cache instead of making API calls
	kindAGVR, okA := gvrCache[kindA]
	kindBGVR, okB := gvrCache[kindB]

	if !okA || !okB {
		return -1, false
	}

	for i, rule := range GetRelationshipRules() {
		// Skip special rules like NAMESPACE_HAS_RESOURCE
		if rule.Relationship == NamespaceHasResource {
			continue
		}

		// Get rule GVRs from cache
		ruleKindAGVR, okRA := gvrCache[rule.KindA]
		ruleKindBGVR, okRB := gvrCache[rule.KindB]

		if !okRA || !okRB {
			continue
		}

		// Check if this rule connects the same resource kinds (in same order)
		if ruleKindAGVR == kindAGVR && ruleKindBGVR == kindBGVR {
			return i, true
		}
	}

	return -1, false
}
