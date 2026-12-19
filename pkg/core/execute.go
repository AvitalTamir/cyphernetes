package core

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/AvitalTamir/jsonpath"
)

func (q *QueryExecutor) ExecuteSingleQuery(ast *Expression, namespace string, opts ...ExecuteOption) (QueryResult, error) {
	return q.execute(ast, namespace, nil, opts...)
}

func (q *QueryExecutor) execute(ast *Expression, namespace string, original []*NodePattern, opts ...ExecuteOption) (QueryResult, error) {
	state := newExecutionState()
	options := resolveExecuteOptions(opts)
	state.dryRun = options.dryRun
	state.evidence = options.evidence
	result, err := q.executeSingleQuery(ast, namespace, state, original)
	if err == nil && options.paths != nil {
		for _, row := range state.rows {
			*options.paths = append(*options.paths, row.path())
		}
	}
	return result, err
}

func (q *QueryExecutor) executeSingleQuery(ast *Expression, namespace string, state *executionState, original []*NodePattern) (QueryResult, error) {
	if ast == nil {
		return QueryResult{}, fmt.Errorf("empty query: ast cannot be nil")
	}

	state.namespace = namespace
	if len(ast.Clauses) == 2 {
		state.pathPage, _ = ast.Clauses[1].(*ReturnClause)
	}
	executionConfigMu.Lock()
	if AllNamespaces {
		state.namespace = ""
		AllNamespaces = false // to reset value
	}
	executionConfigMu.Unlock()

	results := &QueryResult{
		Data: make(map[string]interface{}),
		Graph: Graph{
			Nodes: []Node{},
			Edges: []Edge{},
		},
	}

	// Iterate over the clauses in the AST.
	for _, clause := range ast.Clauses {
		switch c := clause.(type) {
		case *MatchClause:
			if err := q.match(c, state); err != nil {
				return *results, err
			}

		case *SetClause:
			err := q.handleSetClause(c, state)
			if err != nil {
				return *results, fmt.Errorf("error handling SET clause: %w", err)
			}

		case *DeleteClause:
			// Execute a Kubernetes delete operation based on the DeleteClause.
			for _, nodeId := range c.NodeIds {
				resources, ok := state.getResources(nodeId)
				if !ok {
					// Skip error for expanded node identifiers
					if strings.Contains(nodeId, "__exp__") {
						debugLog("skipping error trying to delete expanded node identifier %s", nodeId)
						continue
					}
					return *results, fmt.Errorf("node identifier %s not found in result map", nodeId)
				}

				for _, resource := range resources {
					metadata, err := getResourceMetadata(resource)
					if err != nil {
						return *results, fmt.Errorf("error reading resource metadata for node %s: %w", nodeId, err)
					}
					name, err := getResourceName(metadata)
					if err != nil {
						return *results, fmt.Errorf("error reading resource name for node %s: %w", nodeId, err)
					}
					namespace := getNamespaceName(metadata)

					// Find the matching node from the stored match nodes
					var nodeKind string
					for _, node := range state.matchNodes {
						if node.ResourceProperties.Name == nodeId {
							nodeKind = node.ResourceProperties.Kind
							break
						}
					}
					if nodeKind == "" {
						return *results, fmt.Errorf("could not find kind for node %s in MATCH clause", nodeId)
					}

					providerKind, err := q.providerKind(nodeKind)
					if err != nil {
						return *results, fmt.Errorf("error resolving resource kind %s: %v", nodeKind, err)
					}
					err = q.provider.DeleteK8sResources(providerKind, name, namespace, state.dryRun)
					if err != nil {
						return *results, fmt.Errorf("error deleting resource %s/%s: %v", nodeKind, name, err)
					}
				}

				state.deleteResources(nodeId)
			}

		case *CreateClause:
			// Same as in Match clauses, we'll first look at relationships, then nodes
			// we'll iterates over the replationships then nodes, and from each we'll extract a spec and create the resource
			// in relationships, we'll need to find the matching node in the nodes list, we'll then construct the spec from the node properties and from the relevant part of the spec that's defined in the relationship
			// in nodes, we'll just construct the spec from the node properties

			// Iterate over the relationships in the create clause.
			// Process Relationships
			for _, rel := range c.Relationships {
				// Determine which (if any) of the nodes in the relationship have already been fetched in a match clause, and which are new creations
				var node *NodePattern
				var foreignNode *NodePattern
				leftResources, leftExists := state.getResources(rel.LeftNode.ResourceProperties.Name)
				rightResources, rightExists := state.getResources(rel.RightNode.ResourceProperties.Name)

				// If both nodes exist in the match clause, error out
				if leftExists && rightExists {
					return *results, fmt.Errorf("both nodes '%v', '%v' of relationship in create clause already exist", rel.LeftNode.ResourceProperties.Name, rel.RightNode.ResourceProperties.Name)
				}

				// TODO: create both nodes and determine the spec from the relationship instead of this:
				// If neither node exists in the match clause, error out
				if !leftExists && !rightExists {
					return *results, fmt.Errorf("not yet supported: neither node '%s', '%s' of relationship in create clause already exist", rel.LeftNode.ResourceProperties.Name, rel.RightNode.ResourceProperties.Name)
				}

				// find out whice node exists in the match clause, then use it to construct the spec according to the relationship
				var foreignResources []map[string]interface{}
				if !leftExists {
					node = rel.LeftNode
					foreignNode = rel.RightNode
					foreignResources = rightResources
				} else {
					node = rel.RightNode
					foreignNode = rel.LeftNode
					foreignResources = leftResources
				}

				// The foreign node is currently only a name reference, we'll need to find the matching node in the result map
				if len(foreignResources) == 0 {
					return *results, fmt.Errorf("no resources found for foreign node %s", foreignNode.ResourceProperties.Name)
				}
				foreignKind, err := getResourceKind(foreignResources[0])
				if err != nil {
					return *results, fmt.Errorf("error reading kind for foreign node %s: %w", foreignNode.ResourceProperties.Name, err)
				}
				foreignNode.ResourceProperties.Kind = foreignKind

				var rule RelationshipRule
				targetGVR, err := q.findGVR(node.ResourceProperties.Kind)
				if err != nil {
					return *results, fmt.Errorf("error finding API resource >> %s", err)
				}
				// Find the matching node from stored match nodes to get the kind
				var foreignNodeKind string
				for _, matchNode := range state.matchNodes {
					if matchNode.ResourceProperties.Name == foreignNode.ResourceProperties.Name {
						foreignNodeKind = matchNode.ResourceProperties.Kind
						break
					}
				}
				foreignGVR, err := q.findGVR(foreignNodeKind)
				if err != nil {
					return *results, fmt.Errorf("error finding API resource >> %s", err)
				}

				rules, err := q.RelationshipRules()
				if err != nil {
					return *results, err
				}
				target, foreign := ruleResource(targetGVR), ruleResource(foreignGVR)
				for _, resourceRelationship := range rules {
					if (strings.EqualFold(target, resourceRelationship.KindA) && strings.EqualFold(foreign, resourceRelationship.KindB)) ||
						(strings.EqualFold(foreign, resourceRelationship.KindA) && strings.EqualFold(target, resourceRelationship.KindB)) {
						rule = resourceRelationship
					}
				}

				if rule.Relationship == "" {
					// no relationship type found, error out
					return *results, fmt.Errorf("relationship type not found between %s and %s", target, foreign)
				}

				// Now according to which is the node that needs to be created, we'll construct the spec from the node properties and from the relevant part of the spec that's defined in the relationship
				// If the node to be created matches KindA in the relationship, then it's spec's nested structure described in the jsonPath in FieldA will have the value of the other node's FieldB
				// If the node to be created matches KindB in the relationship, then it's spec's nested structure described in the jsonPath in FieldB will have the value of the other node's FieldA
				// If the node to be created matches neither KindA nor KindB in the relationship, then error out
				var criteriaField string
				var foreignCriteriaField string
				var defaultPropFields []string
				var foreignDefaultPropFields []string

				if strings.EqualFold(rule.KindA, target) {
					criteriaField = rule.MatchCriteria[0].FieldA
					foreignCriteriaField = rule.MatchCriteria[0].FieldB

					// for each default prop, push into defaultProps and foreignDefaultProps
					for _, prop := range rule.MatchCriteria[0].DefaultProps {
						defaultPropFields = append(defaultPropFields, prop.FieldA)
						foreignDefaultPropFields = append(foreignDefaultPropFields, prop.FieldB)
					}

				} else if strings.EqualFold(rule.KindA, foreign) {
					criteriaField = rule.MatchCriteria[0].FieldB
					foreignCriteriaField = rule.MatchCriteria[0].FieldA

					// for each default prop, push into defaultProps and foreignDefaultProps
					for _, prop := range rule.MatchCriteria[0].DefaultProps {
						defaultPropFields = append(defaultPropFields, prop.FieldB)
						foreignDefaultPropFields = append(foreignDefaultPropFields, prop.FieldA)
					}
				} else {
					// error out
					return *results, fmt.Errorf("relationship rule not found for %s and %s - This code path should be invalid, likely problem with rule definitions", node.ResourceProperties.Kind, foreignNode.ResourceProperties.Kind)
				}

				var resourceTemplate map[string]interface{}
				if node.ResourceProperties.JsonData != "" {
					err = json.Unmarshal([]byte(node.ResourceProperties.JsonData), &resourceTemplate)
					if err != nil {
						return *results, fmt.Errorf("unmarshalling CREATE data: %w", err)
					}
				} else {
					resourceTemplate = make(map[string]interface{})
				}

				// loop over the resources array in the resultMap for the foreign node and create the resource
				for idx, foreignResource := range foreignResources {
					var name string
					foreignSpec := foreignResources[idx]

					fields := append([]string{criteriaField}, defaultPropFields...)
					foreignFields := append([]string{foreignCriteriaField}, foreignDefaultPropFields...)

					for i, jsonpath := range fields {
						if i == 0 && foreignFields[i] == "" {
							return *results, fmt.Errorf("missing relationship field for %s", foreignNode.ResourceProperties.Name)
						}
						var value interface{}
						if foreignFields[i] != "" {
							foreignPath := strings.Split(strings.TrimPrefix(foreignFields[i], "$."), ".")

							// Drill down to create nested map structure
							currentForeignPart := foreignSpec
							for _, part := range foreignPath {
								if currentForeignPart[part] == nil {
									if i == 0 {
										return *results, fmt.Errorf("missing relationship field %s on %s", foreignFields[i], foreignNode.ResourceProperties.Name)
									}
									// no default in foreign node, assign the relationship default if exists
									value = rule.MatchCriteria[0].DefaultProps[i-1].Default
									break
								}
								// if this is the last part, assign the value
								if part == foreignPath[len(foreignPath)-1] {
									value = currentForeignPart[part]
									break
								}
								// recurse into the path in the foreignSpec if not an array
								if _, ok := currentForeignPart[part].([]interface{}); !ok {
									currentForeignPart = currentForeignPart[part].(map[string]interface{})
								} else if strings.HasSuffix(part, "[]") {
									part = strings.TrimSuffix(part, "[]")
									// create the first element in an array
									currentForeignPart[part] = []interface{}{}
									currentForeignPart = currentForeignPart[part].([]interface{})[0].(map[string]interface{})
								}
							}
						} else {
							// no default in foreign node, assign the relationship default if exists
							value = rule.MatchCriteria[0].DefaultProps[i-1].Default
						}
						// assign the value of the right node's FieldB to the left node's FieldA
						// iterate over fieldB after splitting it on dot (make sure to remove the '$.' if they exist in the jsonPath)
						// create the nested structure in the spec if it doesn't exist
						// assign the value to the last part of the jsonPath

						if value != nil && value != "" {
							targetField := strings.TrimPrefix(jsonpath, "$.")
							path := strings.Split(targetField, ".")
							currentPart := resourceTemplate
							for j, part := range path {
								if j == len(path)-1 {
									// Last part: assign the result
									currentPart[part] = value
								} else {
									// Intermediate parts: create nested maps
									if currentPart[part] == nil && currentPart[strings.TrimSuffix(part, "[]")] == nil {
										// if part ends with '[]', create an array and recurse into the first element
										if strings.HasSuffix(part, "[]") {
											part = strings.TrimSuffix(part, "[]")
											currentPart[part] = []interface{}{}
											currentPart[part] = append(currentPart[part].([]interface{}), make(map[string]interface{}))
											currentPart = currentPart[part].([]interface{})[0].(map[string]interface{})
										} else {
											currentPart[part] = make(map[string]interface{})
											currentPart = currentPart[part].(map[string]interface{})
										}
									} else {
										if strings.HasSuffix(part, "[]") {
											part = strings.TrimSuffix(part, "[]")
											// if the part is an array, recurse into the first element
											currentPart = currentPart[part].([]interface{})[0].(map[string]interface{})
										} else {
											currentPart = currentPart[part].(map[string]interface{})
										}
									}
								}
							}
						}
					}

					foreignMetadata, err := getResourceMetadata(foreignResource)
					if err != nil {
						return *results, fmt.Errorf("error reading foreign resource metadata: %w", err)
					}
					foreignName, err := getResourceName(foreignMetadata)
					if err != nil {
						return *results, fmt.Errorf("error reading foreign resource name: %w", err)
					}
					name = getTargetK8sResourceName(resourceTemplate, node.ResourceProperties.Name, foreignName)
					providerKind, err := q.providerKind(node.ResourceProperties.Kind)
					if err != nil {
						return *results, fmt.Errorf("error resolving resource kind %s: %v", node.ResourceProperties.Kind, err)
					}
					err = q.provider.CreateK8sResource(
						providerKind,
						name,
						state.namespace,
						resourceTemplate,
						state.dryRun,
					)
					if err != nil {
						return *results, fmt.Errorf("error creating resource >> %v", err)
					}
				}
			}
			// Iterate over the nodes in the create clause.
			for _, node := range c.Nodes {
				// check if node exists in a relationship in the clause, if so, ignore it
				ignoreNode := false
				for _, rel := range c.Relationships {
					if node.ResourceProperties.Name == rel.LeftNode.ResourceProperties.Name || node.ResourceProperties.Name == rel.RightNode.ResourceProperties.Name {
						ignoreNode = true
						break
					}
				}

				if !ignoreNode {
					// check if the node has already been fetched, if so, error out
					if _, exists := state.getResources(node.ResourceProperties.Name); exists {
						return *results, fmt.Errorf("can't create: node '%s' already exists in match clause", node.ResourceProperties.Name)
					}

					// unmarsall the node JsonData into a map
					var resourceTemplate map[string]interface{}
					err := json.Unmarshal([]byte(node.ResourceProperties.JsonData), &resourceTemplate)
					if err != nil {
						return *results, fmt.Errorf("unmarshalling CREATE data: %w", err)
					}

					name := getTargetK8sResourceName(resourceTemplate, node.ResourceProperties.Name, "")
					// create the resource
					providerKind, err := q.providerKind(node.ResourceProperties.Kind)
					if err != nil {
						return *results, fmt.Errorf("error resolving resource kind %s: %v", node.ResourceProperties.Kind, err)
					}
					err = q.provider.CreateK8sResource(
						providerKind,
						name,
						state.namespace,
						resourceTemplate,
						state.dryRun,
					)
					if err != nil {
						return *results, fmt.Errorf("error creating resource >> %v", err)
					}
				}
			}

		case *ReturnClause:
			if original != nil {
				state.mergeBranches(original)
				original = nil
			}
			nodeIds := []string{}
			for _, item := range c.Items {
				// generate a unique list of nodeIds
				nodeId := strings.Split(item.JsonPath, ".")[0]
				if !slices.Contains(nodeIds, nodeId) {
					nodeIds = append(nodeIds, nodeId)
				}
			}

			items := slices.Clone(c.Items)
			// Add a "name" property to each node
			for _, nodeId := range nodeIds {
				metadataNamePath := strings.Join([]string{nodeId, "metadata.name"}, ".")
				items = append(items, &ReturnItem{JsonPath: metadataNamePath, Alias: "name"})
			}

			for _, item := range items {
				nodeId := strings.Split(item.JsonPath, ".")[0]
				resources, ok := state.getResources(nodeId)
				if !ok {
					return *results, fmt.Errorf("node identifier %s not found in return clause", nodeId)
				}

				// Transform path to jsonpath format
				path := strings.Replace(item.JsonPath, nodeId+".", "$.", 1)
				if path == "$." {
					path = "$"
				}

				// Compile and fix the path
				if !strings.Contains(path, ".") {
					path = "$"
				}
				compiledPath, err := jsonpath.Compile(path)
				if err != nil {
					return *results, fmt.Errorf("error compiling path %s: %v", path, err)
				}
				compiledPath = fixCompiledPath(compiledPath)

				if results.Data[nodeId] == nil {
					results.Data[nodeId] = []interface{}{}
				}
				var aggregateResult interface{}
				if strings.EqualFold(item.Aggregate, "COUNT") {
					aggregateResult = 0
				}

				for idx, resource := range resources {
					// Ensure that the results.Data[nodeId] slice has enough elements to store the current resource.
					// If the current index (idx) is beyond the current length of the slice,
					// append a new empty map to the slice to accommodate the new data.
					if len(results.Data[nodeId].([]interface{})) <= idx {
						results.Data[nodeId] = append(results.Data[nodeId].([]interface{}), make(map[string]interface{}))
					}
					currentMap := results.Data[nodeId].([]interface{})[idx].(map[string]interface{})

					result, err := compiledPath.Lookup(resource)
					if err != nil {
						debugLog("Path not found: %s", item.JsonPath)
						result = nil
					}

					switch strings.ToUpper(item.Aggregate) {
					case "COUNT":
						aggregateResult = aggregateResult.(int) + 1
					case "SUM":
						if result != nil {
							if aggregateResult == nil {
								// Handle the case where the first result is a slice (from wildcard path)
								v := reflect.ValueOf(result)
								if v.Kind() == reflect.Slice {
									isCPUResource := strings.Contains(path, "resources.limits.cpu") || strings.Contains(path, "resources.requests.cpu")
									isMemoryResource := strings.Contains(path, "resources.limits.memory") || strings.Contains(path, "resources.requests.memory")

									isContainerContext := strings.Contains(path, "spec.containers")
									containsWildcard := strings.Contains(path, "[*]")

									if isContainerContext && containsWildcard {
										aggregateResult = result
									} else if isCPUResource {
										// Convert to string slice and sum
										cpuStrs, err := convertToStringSlice(v)
										if err != nil {
											return *results, fmt.Errorf("error converting CPU slice: %v", err)
										}

										cpuSum, err := sumMilliCPU(cpuStrs)
										if err != nil {
											return *results, err
										}
										aggregateResult = convertMilliCPUToStandard(cpuSum)
									} else if isMemoryResource {
										// Convert to string slice and sum
										memStrs, err := convertToStringSlice(v)
										if err != nil {
											return *results, fmt.Errorf("error converting memory slice: %v", err)
										}

										memSum, err := sumMemoryBytes(memStrs)
										if err != nil {
											return *results, err
										}
										aggregateResult = convertBytesToMemory(memSum)
									} else {
										// For other types, we can't sum slices
										return *results, fmt.Errorf("unsupported type for SUM: slice")
									}
								} else {
									aggregateResult = reflect.ValueOf(result).Interface()
								}
							} else {
								v1 := reflect.ValueOf(aggregateResult)
								v2 := reflect.ValueOf(result)
								v1 = reflect.ValueOf(v1.Interface()).Convert(v1.Type())
								if v1.Kind() == reflect.Ptr {
									v1 = v1.Elem()
								}
								if v2.Kind() == reflect.Ptr {
									v2 = v2.Elem()
								}

								isCPUResource := strings.Contains(path, "resources.limits.cpu") || strings.Contains(path, "resources.requests.cpu")
								isMemoryResource := strings.Contains(path, "resources.limits.memory") || strings.Contains(path, "resources.requests.memory")

								isContainerContext := strings.Contains(path, "spec.containers")
								containsWildcard := strings.Contains(path, "[*]")

								// Handle slice results (from wildcards)
								if v1.Kind() == reflect.Slice || v2.Kind() == reflect.Slice {
									if isContainerContext && containsWildcard {
										// For backward compatibility with tests, combine the slices
										if v1.Kind() == reflect.Slice && v2.Kind() == reflect.Slice {
											// Both are slices, combine them
											combined := reflect.MakeSlice(v1.Type(), 0, v1.Len()+v2.Len())
											for i := 0; i < v1.Len(); i++ {
												combined = reflect.Append(combined, v1.Index(i))
											}
											for i := 0; i < v2.Len(); i++ {
												combined = reflect.Append(combined, v2.Index(i))
											}
											aggregateResult = combined.Interface()
										} else if v1.Kind() == reflect.Slice {
											// v1 is a slice, v2 is not
											combined := reflect.MakeSlice(v1.Type(), 0, v1.Len()+1)
											for i := 0; i < v1.Len(); i++ {
												combined = reflect.Append(combined, v1.Index(i))
											}
											combined = reflect.Append(combined, v2)
											aggregateResult = combined.Interface()
										} else {
											// v2 is a slice, v1 is not
											combined := reflect.MakeSlice(v2.Type(), 0, v2.Len()+1)
											combined = reflect.Append(combined, v1)
											for i := 0; i < v2.Len(); i++ {
												combined = reflect.Append(combined, v2.Index(i))
											}
											aggregateResult = combined.Interface()
										}
									} else if isCPUResource {
										// Convert both values to string slices
										var cpuStrs []string

										// Handle if v1 is a slice
										if v1.Kind() == reflect.Slice {
											v1Strs, err := convertToStringSlice(v1)
											if err != nil {
												return *results, fmt.Errorf("error converting CPU slice: %v", err)
											}
											cpuStrs = append(cpuStrs, v1Strs...)
										} else {
											// v1 is a single value
											cpuStrs = append(cpuStrs, v1.String())
										}

										// Handle if v2 is a slice
										if v2.Kind() == reflect.Slice {
											v2Strs, err := convertToStringSlice(v2)
											if err != nil {
												return *results, fmt.Errorf("error converting CPU slice: %v", err)
											}
											cpuStrs = append(cpuStrs, v2Strs...)
										} else {
											// v2 is a single value
											cpuStrs = append(cpuStrs, v2.String())
										}

										// Sum all CPU values
										cpuSum, err := sumMilliCPU(cpuStrs)
										if err != nil {
											return *results, err
										}
										aggregateResult = convertMilliCPUToStandard(cpuSum)
									} else if isMemoryResource {
										// Convert both values to string slices
										var memStrs []string

										// Handle if v1 is a slice
										if v1.Kind() == reflect.Slice {
											v1Strs, err := convertToStringSlice(v1)
											if err != nil {
												return *results, fmt.Errorf("error converting memory slice: %v", err)
											}
											memStrs = append(memStrs, v1Strs...)
										} else {
											// v1 is a single value
											memStrs = append(memStrs, v1.String())
										}

										// Handle if v2 is a slice
										if v2.Kind() == reflect.Slice {
											v2Strs, err := convertToStringSlice(v2)
											if err != nil {
												return *results, fmt.Errorf("error converting memory slice: %v", err)
											}
											memStrs = append(memStrs, v2Strs...)
										} else {
											// v2 is a single value
											memStrs = append(memStrs, v2.String())
										}

										// Sum all memory values
										memSum, err := sumMemoryBytes(memStrs)
										if err != nil {
											return *results, err
										}
										aggregateResult = convertBytesToMemory(memSum)
									} else {
										// For other types, we can't sum slices
										return *results, fmt.Errorf("unsupported type for SUM: slice")
									}
								} else {
									switch v1.Kind() {
									case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
										aggregateResult = v1.Int() + v2.Int()
									case reflect.Float32, reflect.Float64:
										aggregateResult = v1.Float() + v2.Float()
									case reflect.String:
										if isCPUResource {
											// Convert CPU strings to millicores
											cpu1, err := convertToMilliCPU(v1.String())
											if err != nil {
												return *results, err
											}
											cpu2, err := convertToMilliCPU(v2.String())
											if err != nil {
												return *results, err
											}
											aggregateResult = convertMilliCPUToStandard(cpu1 + cpu2)
										} else if isMemoryResource {
											// Convert memory strings to bytes
											mem1, err := convertMemoryToBytes(v1.String())
											if err != nil {
												return *results, err
											}
											mem2, err := convertMemoryToBytes(v2.String())
											if err != nil {
												return *results, err
											}
											aggregateResult = convertBytesToMemory(mem1 + mem2)
										} else {
											// Handle unsupported types or error out
											return *results, fmt.Errorf("unsupported type for SUM: %v", v1.Kind())
										}
									default:
										// Handle unsupported types or error out
										return *results, fmt.Errorf("unsupported type for SUM: %v", v1.Kind())
									}
								}
							}
						}
					}

					if item.Aggregate == "" {
						key := item.Alias
						if key == "" {
							// Split the path into parts, excluding the node identifier
							path := strings.TrimPrefix(item.JsonPath, nodeId+".")

							// Split on unescaped dots only
							var pathParts []string
							var currentPart strings.Builder
							var escaped bool

							for i := 0; i < len(path); i++ {
								if escaped {
									// For escaped dots, add the dot without the backslash
									if path[i] == '.' {
										currentPart.WriteByte(path[i])
									} else {
										// For any other escaped character, keep both the backslash and the character
										currentPart.WriteByte('\\')
										currentPart.WriteByte(path[i])
									}
									escaped = false
									continue
								}

								if path[i] == '\\' {
									escaped = true
									continue
								}

								if path[i] == '.' && !escaped {
									if currentPart.Len() > 0 {
										pathParts = append(pathParts, currentPart.String())
										currentPart.Reset()
									}
								} else {
									currentPart.WriteByte(path[i])
								}
							}

							if currentPart.Len() > 0 {
								pathParts = append(pathParts, currentPart.String())
							}

							if len(pathParts) == 1 {
								key = pathParts[0]
							} else if len(pathParts) > 1 {
								// Restore nested structure
								nestedMap := currentMap
								for _, part := range pathParts[:len(pathParts)-1] {
									// An earlier projection can point into the source object.
									// Copy this level before adding a sibling field.
									value := nestedMap[part]
									child, ok := value.(map[string]any)
									if value != nil && !ok {
										return *results, fmt.Errorf("conflicting RETURN fields at %q", part)
									}
									next := make(map[string]any, len(child)+1)
									maps.Copy(next, child)
									nestedMap[part] = next
									nestedMap = next
								}
								nestedMap[pathParts[len(pathParts)-1]] = result
								continue
							}
							if key == nodeId {
								key = "$"
							}
						}
						currentMap[key] = result
					}
				}
				if item.Aggregate != "" {
					if results.Data["aggregate"] == nil {
						results.Data["aggregate"] = make(map[string]interface{})
					}
					aggregateMap := results.Data["aggregate"].(map[string]interface{})

					key := item.Alias
					if key == "" {
						key = strings.ToLower(item.Aggregate) + ":" + nodeId + "." + strings.TrimPrefix(path, "$.")
					}

					if slice, ok := aggregateResult.([]interface{}); ok && len(slice) == 0 {
						aggregateResult = nil
					} else if strSlice, ok := aggregateResult.([]string); ok && len(strSlice) == 1 {
						aggregateResult = strSlice[0]
					}
					aggregateMap[key] = aggregateResult
				}
			}

			if state.optional || len(c.OrderBy) > 0 || c.Limit != nil || c.Skip != nil {
				state.page(c, results, nodeIds)
			}

		default:
			return *results, fmt.Errorf("unknown clause type: %T", c)
		}
	}
	if original != nil { // SET or DELETE without RETURN
		state.mergeBranches(original)
	}
	results.Graph = buildGraph(state.rows)
	return *results, nil
}
