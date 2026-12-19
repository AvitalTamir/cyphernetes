package core

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/AvitalTamir/jsonpath"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func (q *QueryExecutor) findGVR(kind string) (schema.GroupVersionResource, error) {
	return tryResolveGVR(q.provider, kind)
}

func (q *QueryExecutor) providerKind(kind string) (string, error) {
	_, err := q.provider.FindGVR(kind)
	if err == nil {
		return kind, nil
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		return "", err
	}
	gvr, err := tryResolveGVR(q.provider, kind)
	if err != nil {
		return "", err
	}
	if gvr.Group == "" {
		return "core." + gvr.Resource, nil
	}
	return gvr.Resource + "." + gvr.Group, nil
}

func getNodeResources(n *NodePattern, q *QueryExecutor, extraFilters []*Filter, state *executionState) (err error) {
	namespace := state.namespace

	// Create a copy of ResourceProperties
	resourcePropertiesCopy := &ResourceProperties{}
	if n.ResourceProperties.Properties != nil {
		resourcePropertiesCopy.Properties = &Properties{
			PropertyList: make([]*Property, len(n.ResourceProperties.Properties.PropertyList)),
		}
		copy(resourcePropertiesCopy.Properties.PropertyList, n.ResourceProperties.Properties.PropertyList)
	}

	if resourcePropertiesCopy.Properties != nil && len(resourcePropertiesCopy.Properties.PropertyList) > 0 {
		for i, prop := range resourcePropertiesCopy.Properties.PropertyList {
			if prop.Key == "namespace" || prop.Key == "metadata.namespace" {
				namespace = prop.Value.(string)
				// Remove the namespace slice from the properties
				resourcePropertiesCopy.Properties.PropertyList = append(resourcePropertiesCopy.Properties.PropertyList[:i], resourcePropertiesCopy.Properties.PropertyList[i+1:]...)
			}
		}
	}

	var fieldSelector string
	var labelSelector string
	var hasNameSelector bool
	var hasLabelSelector bool

	if resourcePropertiesCopy.Properties != nil {
		for _, prop := range resourcePropertiesCopy.Properties.PropertyList {
			if prop.Key == "name" || prop.Key == "metadata.name" || prop.Key == `"name"` || prop.Key == `"metadata.name"` {
				fieldSelector += fmt.Sprintf("metadata.name=%s,", prop.Value)
				hasNameSelector = true
			} else {
				hasLabelSelector = true
				labelSelector += fmt.Sprintf("%s=%s,", prop.Key, prop.Value)
			}
		}
		fieldSelector = strings.TrimSuffix(fieldSelector, ",")
		labelSelector = strings.TrimSuffix(labelSelector, ",")
	}
	if hasNameSelector && hasLabelSelector {
		// both name and label selectors are specified, error out
		return fmt.Errorf("the 'name' selector can be used by itself or combined with 'namespace', but not with other label selectors")
	}

	// Check if the resource has already been fetched for this exact query shape.
	cacheKey, err := q.resourceFetchKey(n, namespace, fieldSelector, labelSelector, extraFilters)
	if err != nil {
		return fmt.Errorf("error getting resource fetch key: %v", err)
	}

	if cachedResult, ok := state.cachedResources(cacheKey); !ok {
		// Get resources using the provider
		providerKind, err := q.providerKind(n.ResourceProperties.Kind)
		if err != nil {
			return fmt.Errorf("error resolving resource kind: %v", err)
		}
		resources, err := q.provider.GetK8sResources(providerKind, fieldSelector, labelSelector, namespace)
		if err != nil {
			return fmt.Errorf("error getting resources: %v", err)
		}

		// Apply extra filters from WHERE clause
		resourceList, ok := resources.([]map[string]interface{})
		if !ok {
			return fmt.Errorf("provider returned %T for %s, expected []map[string]interface{}", resources, n.ResourceProperties.Kind)
		}
		var filtered []map[string]interface{}

		// Process each resource
		for _, resource := range resourceList {
			keep := true
			// Apply extra filters
			for _, extraFilter := range extraFilters {
				if extraFilter.Type == "KeyValuePair" {
					filter := extraFilter.KeyValuePair
					// Extract node name from filter key
					var resultMapKey string
					dotIndex := strings.Index(filter.Key, ".")
					if dotIndex != -1 {
						resultMapKey = filter.Key[:dotIndex]
					} else {
						resultMapKey = filter.Key
					}

					// Handle escaped dots
					for strings.HasSuffix(resultMapKey, "\\") {
						nextDotIndex := strings.Index(filter.Key[len(resultMapKey)+1:], ".")
						if nextDotIndex == -1 {
							resultMapKey = filter.Key
							break
						}
						resultMapKey = filter.Key[:len(resultMapKey)+1+nextDotIndex]
					}

					if resultMapKey == n.ResourceProperties.Name {
						// Transform path
						path := filter.Key
						path = strings.Replace(path, resultMapKey+".", "$.", 1)

						// Compile and fix the path
						compiledPath, err := jsonpath.Compile(path)
						if err != nil {
							keep = false
							break
						}
						compiledPath = fixCompiledPath(compiledPath)

						debugLog("Looking up path: %s in resource: %+v", path, resource)

						// If path contains wildcards, we need special handling
						if strings.Contains(path, "[*]") {
							keep = evaluateWildcardPath(resource, path, filter.Value, filter.Operator)
							if filter.IsNegated {
								keep = !keep
							}
						} else {
							// Regular path handling using the fixed compiled path
							value, err := compiledPath.Lookup(resource)
							if err != nil {
								keep = false
								break
							}

							// Check if the filter value is a temporal expression
							if temporalExpr, ok := filter.Value.(*TemporalExpression); ok {
								// Convert resource value to time.Time if it's a string
								var resourceTime time.Time
								if timeStr, ok := value.(string); ok {
									resourceTime, err = time.Parse(time.RFC3339, timeStr)
									if err != nil {
										keep = false
										break
									}
								} else {
									keep = false
									break
								}

								// Use temporal handler to compare values
								temporalHandler := NewTemporalHandler()
								keep, err = temporalHandler.CompareTemporalValues(resourceTime, temporalExpr, filter.Operator)
								if err != nil {
									keep = false
									break
								}
							} else {
								// Regular value comparison
								resourceValue, filterValue, err := convertToComparableTypes(value, filter.Value)
								if err != nil {
									keep = false
									break
								}

								keep = compareValues(resourceValue, filterValue, filter.Operator)
							}

							if filter.IsNegated {
								keep = !keep
							}
						}

						if !keep {
							break
						}
					}
				}
			}

			if keep {
				filtered = append(filtered, resource)
			}
		}

		// Evaluate each pattern once, using the already filtered reference objects.
		for _, filter := range extraFilters {
			sub := filter.SubMatch
			if sub == nil || sub.ReferenceNodeName != n.ResourceProperties.Name || len(filtered) == 0 {
				continue
			}
			subState := newExecutionState()
			subState.namespace = state.namespace
			subState.setResources(sub.ReferenceNodeName, filtered)
			matched, err := q.checkSubMatch(sub, sub.ReferenceNodeName, subState)
			if err != nil {
				return fmt.Errorf("error checking submatch: %w", err)
			}
			var keep []map[string]interface{}
			for _, resource := range filtered {
				node, err := resourceNode(sub.ReferenceNodeName, resource)
				if err != nil {
					return err
				}
				if matched[node] != sub.IsNegated {
					keep = append(keep, resource)
				}
			}
			filtered = keep
		}

		state.cacheResources(cacheKey, n.ResourceProperties.Name, filtered)
	} else {
		// If we found it in cache, just copy to resultMap
		state.setResources(n.ResourceProperties.Name, cachedResult)
	}

	return nil
}

func compareValues(resourceValue, filterValue interface{}, operator string) bool {
	switch operator {
	case "EQUALS", "=", "==":
		return resourceValue == filterValue
	case "NOT_EQUALS", "!=":
		return resourceValue != filterValue
	case "GREATER_THAN", ">":
		if rv, ok := resourceValue.(float64); ok {
			if fv, ok := filterValue.(float64); ok {
				return rv > fv
			}
		}
	case "LESS_THAN", "<":
		if rv, ok := resourceValue.(float64); ok {
			if fv, ok := filterValue.(float64); ok {
				return rv < fv
			}
		}
	case "GREATER_THAN_EQUALS", ">=":
		if rv, ok := resourceValue.(float64); ok {
			if fv, ok := filterValue.(float64); ok {
				return rv >= fv
			}
		}
	case "LESS_THAN_EQUALS", "<=":
		if rv, ok := resourceValue.(float64); ok {
			if fv, ok := filterValue.(float64); ok {
				return rv <= fv
			}
		}
	case "CONTAINS":
		strA := fmt.Sprintf("%v", resourceValue)
		strB := fmt.Sprintf("%v", filterValue)
		return strings.Contains(strA, strB)
	case "REGEX_COMPARE":
		if filterValueStr, ok := filterValue.(string); ok {
			if resultValueStr, ok := resourceValue.(string); ok {
				if regex, err := regexp.Compile(filterValueStr); err == nil {
					return regex.MatchString(resultValueStr)
				}
			}
		}
	}
	return false
}

func (q *QueryExecutor) checkSubMatch(sub *SubMatch, ref string, state *executionState) (map[Node]bool, error) {
	sub = cloneSubMatch(sub)
	if err := q.match(&MatchClause{Nodes: sub.Nodes, Relationships: sub.Relationships}, state); err != nil {
		return nil, err
	}
	matched := make(map[Node]bool)
	for _, row := range state.rows {
		if binding := row.nodes[ref]; binding != nil {
			matched[binding.Node] = true
		}
	}
	return matched, nil
}

func extractKindFromSchemaName(schemaName string) string {
	parts := strings.Split(schemaName, ".")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}
