package core

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/avitaltamir/cyphernetes/pkg/provider"
	schema "k8s.io/apimachinery/pkg/runtime/schema"
)

type Node struct {
	Id        string
	Kind      string
	Name      string
	Namespace string
	Context   string `json:",omitempty" yaml:",omitempty"`
}

type Edge struct {
	From     string
	To       string
	Type     string
	Evidence string `json:",omitempty" yaml:",omitempty"`
}

type Graph struct {
	Nodes []Node
	Edges []Edge
}

type QueryResult struct {
	Data  map[string]interface{}
	Graph Graph
}

type QueryExecutor struct {
	provider  provider.Provider
	discovery *discovery
}

var (
	executorInstance *QueryExecutor
	executorInitErr  error
	contextExecutors map[string]*QueryExecutor
	once             sync.Once
	GvrCache         map[string]schema.GroupVersionResource
	ResourceSpecs    map[string][]string
	executorsLock    sync.RWMutex
	Namespace        string
	// KubeContext is the kubeconfig context to use. When empty, the kubeconfig's
	// current-context is used. Set via the global --context CLI flag.
	KubeContext       string
	LogLevel          string
	OutputFormat      string
	AllNamespaces     bool
	CleanOutput       bool
	NoColor           bool
	executionConfigMu sync.Mutex
	// For testing
	mockFindPotentialKinds func([]*Relationship) []string
)

func NewQueryExecutor(p provider.Provider) (*QueryExecutor, error) {
	if p == nil {
		return nil, fmt.Errorf("provider cannot be nil")
	}

	return &QueryExecutor{
		provider:  p,
		discovery: &discovery{base: GetRelationshipRules()},
	}, nil
}

// ExecuteOption configures a single query execution.
type ExecuteOption func(*executeOptions)

type executeOptions struct {
	dryRun   bool
	paths    *[]string
	evidence bool
}

// WithEvidence includes the criterion that matched each returned edge.
func WithEvidence() ExecuteOption {
	return func(o *executeOptions) { o.evidence = true }
}

// WithPaths appends the selected resource paths, including nodes omitted
// from RETURN. Each path describes a match within one provider.
func WithPaths(paths *[]string) ExecuteOption {
	return func(o *executeOptions) { o.paths = paths }
}

// WithDryRun runs the execution's mutations (CREATE/SET/DELETE) in Kubernetes
// dry-run mode when dryRun is true: changes are validated by the API server but
// not persisted. Dry-run is scoped to this single Execute call, so the same
// executor can serve dry-run and real queries concurrently.
func WithDryRun(dryRun bool) ExecuteOption {
	return func(o *executeOptions) { o.dryRun = dryRun }
}

func resolveExecuteOptions(opts []ExecuteOption) executeOptions {
	var o executeOptions
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

func (q *QueryExecutor) Execute(ast *Expression, namespace string, opts ...ExecuteOption) (QueryResult, error) {
	if ast == nil {
		return QueryResult{}, fmt.Errorf("empty query: ast cannot be nil")
	}
	if len(ast.Contexts) > 0 {
		return ExecuteMultiContextQuery(ast, namespace, opts...)
	}

	// First, check for kindless nodes and rewrite the query if needed
	rewrittenAst, err := q.rewriteQueryForKindlessNodes(ast)
	if err != nil {
		return QueryResult{}, fmt.Errorf("error rewriting query: %w", err)
	}
	if rewrittenAst != nil {
		ast = rewrittenAst
	}

	result, err := q.ExecuteSingleQuery(ast, namespace, opts...)
	if err != nil {
		return result, err
	}

	// If this was a rewritten query, merge and deduplicate the results
	if rewrittenAst != nil {
		// Merge results with special pattern
		mergedResults := make(map[string]interface{})
		expResults := make(map[string][]interface{})
		aggregateResults := make(map[string]interface{})
		mergedGraph := Graph{
			Nodes: []Node{},
			Edges: []Edge{},
		}
		seenEdges := make(map[string]bool)

		// First pass: collect all expanded results
		for _, key := range slices.Sorted(maps.Keys(result.Data)) {
			value := result.Data[key]
			if key == "aggregate" {
				// Handle aggregate results separately
				if aggMap, ok := value.(map[string]interface{}); ok {
					for _, aggKey := range slices.Sorted(maps.Keys(aggMap)) {
						aggValue := aggMap[aggKey]
						// Check if this is an expanded aggregate result
						if strings.HasPrefix(aggKey, "__exp__") {
							// Parse the expanded aggregate key: __exp__<type>__<name>__<index>
							parts := strings.Split(aggKey, "__")
							if len(parts) >= 5 {
								aggType := parts[2] // sum, count, etc.
								aggName := parts[3] // original name or alias

								// Initialize if not exists
								if _, exists := aggregateResults[aggName]; !exists {
									if aggType == "sum" {
										aggregateResults[aggName] = float64(0)
									} else if aggType == "count" {
										aggregateResults[aggName] = 0
									} else {
										aggregateResults[aggName] = make([]interface{}, 0)
									}
								}

								// Merge based on aggregate type
								switch aggType {
								case "sum":
									if aggValue != nil {
										currentSum := aggregateResults[aggName].(float64)
										switch v := aggValue.(type) {
										case float64:
											aggregateResults[aggName] = currentSum + v
										case int:
											aggregateResults[aggName] = currentSum + float64(v)
										case int64:
											aggregateResults[aggName] = currentSum + float64(v)
										}
									}
								case "count":
									if aggValue != nil {
										currentCount := aggregateResults[aggName].(int)
										if count, ok := aggValue.(int); ok {
											aggregateResults[aggName] = currentCount + count
										}
									}
								default:
									// For other aggregates, collect all non-nil values
									if aggValue != nil {
										arr := aggregateResults[aggName].([]interface{})
										aggregateResults[aggName] = append(arr, aggValue)
									}
								}
							}
						}
					}
				}
			} else if strings.Contains(key, "__exp__") {
				// Extract original variable name (everything before __exp__)
				origVar := strings.Split(key, "__exp__")[0]
				if expResults[origVar] == nil {
					expResults[origVar] = make([]interface{}, 0)
				}
				if valueSlice, ok := value.([]interface{}); ok && len(valueSlice) > 0 {
					expResults[origVar] = append(expResults[origVar], valueSlice...)
				}
			} else {
				mergedResults[key] = value
			}
		}

		// Add aggregated results back to merged results
		if len(aggregateResults) > 0 {
			mergedResults["aggregate"] = aggregateResults
		}

		// Clean up node IDs and add to merged graph
		for _, node := range result.Graph.Nodes {
			if strings.Contains(node.Id, "__exp__") {
				node.Id = strings.Split(node.Id, "__exp__")[0]
			}
			mergedGraph.Nodes = append(mergedGraph.Nodes, node)
		}

		// Clean up and deduplicate edges
		for _, edge := range result.Graph.Edges {
			if strings.Contains(edge.From, "__exp__") {
				edge.From = strings.Split(edge.From, "__exp__")[0]
			}
			if strings.Contains(edge.To, "__exp__") {
				edge.To = strings.Split(edge.To, "__exp__")[0]
			}
			edgeKey := fmt.Sprintf("%s-%s-%s", edge.From, edge.To, edge.Type)
			if !seenEdges[edgeKey] {
				seenEdges[edgeKey] = true
				mergedGraph.Edges = append(mergedGraph.Edges, edge)
			}
		}

		// Second pass: merge expanded results and deduplicate
		for origVar, values := range expResults {
			if len(values) > 0 {
				// Deduplicate values
				seen := make(map[string]interface{})
				deduped := make([]interface{}, 0)

				for _, val := range values {
					// Convert value to string for comparison
					valBytes, err := json.Marshal(val)
					if err != nil {
						continue
					}
					valStr := string(valBytes)

					if _, exists := seen[valStr]; !exists {
						seen[valStr] = val
						deduped = append(deduped, val)
					}
				}

				mergedResults[origVar] = deduped
			}
		}

		result.Data = mergedResults
		result.Graph = mergedGraph
	}

	return result, nil
}

func GetQueryExecutorInstance(p provider.Provider) *QueryExecutor {
	executor, err := InitQueryExecutor(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error initializing query executor:", err)
	}
	return executor
}

// InitQueryExecutor initializes the shared executor. Schema discovery is lazy.
func InitQueryExecutor(p provider.Provider) (*QueryExecutor, error) {
	once.Do(func() {
		executorInstance, executorInitErr = NewQueryExecutor(p)
		if executorInitErr != nil {
			return
		}
		contextExecutors = make(map[string]*QueryExecutor)
		if executorInitErr = InitGVRCache(p); executorInitErr != nil {
			return
		}
		loadUserRules(p)
		executorInstance.discovery = &discovery{base: GetRelationshipRules()}
	})
	return executorInstance, executorInitErr
}

func (q *QueryExecutor) Provider() provider.Provider {
	return q.provider
}

func GetContextQueryExecutor(context string) (*QueryExecutor, error) {
	executorsLock.RLock()
	if executor, exists := contextExecutors[context]; exists {
		executorsLock.RUnlock()
		return executor, nil
	}
	executorsLock.RUnlock()

	executorsLock.Lock()
	defer executorsLock.Unlock()

	// Double-check after acquiring write lock
	if executor, exists := contextExecutors[context]; exists {
		return executor, nil
	}

	// Get the provider from the main executor instance
	if executorInstance == nil {
		return nil, fmt.Errorf("main executor instance not initialized")
	}

	// Create a new provider for this context
	contextProvider, err := executorInstance.provider.CreateProviderForContext(context)
	if err != nil {
		return nil, fmt.Errorf("error creating provider for context %s: %v", context, err)
	}

	// Create new executor with the context-specific provider
	executor, err := NewQueryExecutor(contextProvider)
	if err != nil {
		return nil, fmt.Errorf("error creating query executor for context %s: %v", context, err)
	}

	if contextExecutors == nil {
		contextExecutors = make(map[string]*QueryExecutor)
	}
	if d := executorInstance.discovery; d != nil {
		executor.discovery = &discovery{base: d.base}
	}
	contextExecutors[context] = executor
	return executor, nil
}
