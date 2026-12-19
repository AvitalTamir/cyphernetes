package core

import (
	"fmt"
	"os"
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
		return q.execute(rewrittenAst, namespace, ast.Clauses[0].(*MatchClause).Nodes, opts...)
	}
	return q.ExecuteSingleQuery(ast, namespace, opts...)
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
