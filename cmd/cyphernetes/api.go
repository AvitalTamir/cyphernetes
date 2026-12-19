package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/avitaltamir/cyphernetes/pkg/trace"
	"github.com/gin-gonic/gin"
	"k8s.io/apimachinery/pkg/util/sets"
)

type QueryRequest struct {
	Query    string `json:"query"`
	ReadOnly bool   `json:"readOnly"`
}

type QueryResponse struct {
	Result string `json:"result"`
	Graph  string `json:"graph"`
	Watch  bool   `json:"watch,omitempty"`
}

type ContextInfo struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
	Trace     string `json:"trace,omitempty"`
	Offline   bool   `json:"offline,omitempty"`
}

type webAPI struct {
	mu     sync.RWMutex
	info   ContextInfo
	dryRun bool
}

// Capture the selected namespace and dry-run setting together for each query.
func (a *webAPI) settings() (ContextInfo, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.info, a.dryRun
}

func setupAPIRoutes(router *gin.Engine, namespace, target string) {
	_, offline := executor.Provider().(*manifest.Provider)
	name := "offline"
	if !offline {
		name, _, _ = getCurrentContext()
		if name == "" {
			name = "in-cluster"
		}
	}
	a := &webAPI{info: ContextInfo{Context: name, Namespace: namespace, Trace: target, Offline: offline}, dryRun: DryRun}
	api := router.Group("/api")
	api.POST("/query", a.handleQuery)
	api.GET("/trace", a.handleTrace)
	api.GET("/relationships", handleRelationships)
	api.GET("/autocomplete", handleAutocomplete)
	api.GET("/convert-resource-name", handleConvertResourceName)
	api.GET("/context", a.handleGetContext)
	api.GET("/health", handleHealth)
	api.GET("/config", a.handleGetConfig)
	api.POST("/config", a.handleSetConfig)
	api.GET("/namespaces", a.handleGetNamespaces)
	api.POST("/namespace", a.handleSetNamespace)
}

func (a *webAPI) handleQuery(c *gin.Context) {
	var req QueryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
		return
	}
	info, dryRun := a.settings()
	mode, query := core.SplitMode(req.Query)
	parse := core.ParseQuery
	if info.Offline || info.Trace != "" || req.ReadOnly || mode != "" {
		parse = core.ParseReadOnly
	}
	ast, err := parse(query)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Error parsing query: %v", err)})
		return
	}

	var data any
	graph := core.Graph{Nodes: []core.Node{}, Edges: []core.Edge{}}
	if mode == "EXPLAIN" {
		data, err = executor.Explain(ast)
	} else {
		var result core.QueryResult
		result, err = executor.Execute(ast, info.Namespace, core.WithDryRun(dryRun), core.WithEvidence())
		data, graph = result.Data, result.Graph
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error executing query: %v", err)})
		return
	}
	resultJSON, err := json.Marshal(data)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error marshaling result: %v", err)})
		return
	}
	graphJSON, err := json.Marshal(graph)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Error marshaling graph: %v", err)})
		return
	}
	c.JSON(http.StatusOK, QueryResponse{Result: string(resultJSON), Graph: string(graphJSON), Watch: mode == "WATCH"})
}

func (a *webAPI) handleTrace(c *gin.Context) {
	info, _ := a.settings()
	report, err := trace.Run(executor.Provider(), info.Namespace, c.Query("target"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, report)
}

func handleRelationships(c *gin.Context) {
	p := executor.Provider()
	kind, err := p.FindGVR(c.Query("kind"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	kinds := sets.New[string]()
	for _, rule := range core.GetRelationshipRules() {
		other := rule.KindA
		if rule.KindA == kind.Resource {
			other = rule.KindB
		} else if rule.KindB != kind.Resource {
			continue
		}
		if other != "*" {
			if resource, err := p.FindGVR(other); err == nil {
				kinds.Insert(resource.Resource)
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"kinds": sets.List(kinds)})
}

func handleAutocomplete(c *gin.Context) {
	query := c.Query("query")
	pos := c.Query("position")

	position, err := strconv.Atoi(pos)
	if err != nil || position < 0 || position > len([]rune(query)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid position"})
		return
	}

	completer := &CyphernetesCompleter{}
	suggestions, _ := completer.Do([]rune(query), position)

	// Convert [][]rune to []string
	stringSuggestions := make([]string, len(suggestions))
	for i, suggestion := range suggestions {
		stringSuggestions[i] = string(suggestion)
	}

	c.JSON(http.StatusOK, gin.H{"suggestions": stringSuggestions})
}

func handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func handleConvertResourceName(c *gin.Context) {
	resourceName := c.Query("name")
	if resourceName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Resource name is required"})
		return
	}

	if executor == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Executor not initialized"})
		return
	}
	gvr, err := executor.Provider().FindGVR(resourceName)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"singular": gvr.Resource})
}

func (a *webAPI) handleGetContext(c *gin.Context) {
	info, _ := a.settings()
	c.JSON(http.StatusOK, info)
}

func (a *webAPI) handleSetConfig(c *gin.Context) {
	var config struct {
		DryRun *bool `json:"dryRun"`
	}
	if err := c.ShouldBindJSON(&config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
		return
	}
	a.mu.Lock()
	if config.DryRun != nil {
		a.dryRun = *config.DryRun
	}
	dryRun := a.dryRun
	a.mu.Unlock()
	c.JSON(http.StatusOK, gin.H{"dryRun": dryRun})
}

func (a *webAPI) handleGetConfig(c *gin.Context) {
	_, dryRun := a.settings()
	c.JSON(http.StatusOK, gin.H{"dryRun": dryRun})
}

func (a *webAPI) handleGetNamespaces(c *gin.Context) {
	p := executor.Provider()
	var objects []map[string]any
	if local, ok := p.(*manifest.Provider); ok {
		objects = local.Resources()
	} else {
		value, err := p.GetK8sResources("Namespace", "", "", "")
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to list namespaces: %v", err)})
			return
		}
		objects, _ = value.([]map[string]any)
	}
	names := sets.New[string]()
	for _, obj := range objects {
		meta, _ := obj["metadata"].(map[string]any)
		ns, _ := meta["namespace"].(string)
		if obj["kind"] == "Namespace" {
			ns, _ = meta["name"].(string)
		}
		if ns != "" {
			names.Insert(ns)
		}
	}
	info, _ := a.settings()
	c.JSON(http.StatusOK, gin.H{"namespaces": sets.List(names), "current": info.Namespace})
}

func (a *webAPI) handleSetNamespace(c *gin.Context) {
	var req struct {
		Namespace string `json:"namespace"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Invalid request: %v", err)})
		return
	}
	a.mu.Lock()
	a.info.Namespace = req.Namespace
	a.mu.Unlock()
	c.JSON(http.StatusOK, gin.H{"namespace": req.Namespace})
}
