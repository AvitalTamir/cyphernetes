package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/gin-gonic/gin"
)

func TestOfflineWebAPI(t *testing.T) {
	t.Setenv("KUBECONFIG", "/missing")
	p, err := manifest.Load("../../examples/trace/shop.yaml")
	if err != nil {
		t.Fatal(err)
	}
	old := executor
	defer func() { executor = old }()
	executor, err = core.NewQueryExecutor(p)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	setupAPIRoutes(router, "production", "ingress/shop")
	request := func(path, body string, status int, want ...string) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/api/"+path, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("%s returned %d: %s", path, w.Code, w.Body)
		}
		for _, part := range want {
			if !strings.Contains(w.Body.String(), part) {
				t.Errorf("%s missing %s in %s", path, part, w.Body)
			}
		}
		return w.Body.String()
	}
	request("context", "", 200, `"offline":true`, `"trace":"ingress/shop"`, `"namespace":"production"`)
	request("namespaces", "", 200, `"namespaces":["production"]`)
	request("trace?target=ingress/shop", "", 200, "missing", "checkout-1", "503")
	request("trace?target=pod/foo", "", 400)
	request("relationships?kind=svc", "", 200, `"pods"`, `"ingresses"`, `"endpointslices"`)
	request("query", `{"query":"MATCH (p:Pod) DELETE p","readOnly":false}`, 400, "read-only")
	request("query", `{"query":"IN prod MATCH (p:Pod) RETURN p"}`, 400, "IN cannot")
	request("query", `{"query":"EXPLAIN MATCH (p:Pod) RETURN p"}`, 200, "steps", "MATCH")
	body := request("query", `{"query":"WATCH MATCH (s:Service)->(p:Pod) RETURN p.metadata.name"}`, 200)
	var response QueryResponse
	if err := json.Unmarshal([]byte(body), &response); err != nil || !response.Watch || !strings.Contains(response.Result, "checkout-1") || !strings.Contains(response.Graph, "Evidence") {
		t.Fatalf("unexpected watch response %s", body)
	}
	request("namespace", `{"namespace":"elsewhere"}`, 200)
	request("query", `{"query":"MATCH (p:Pod) RETURN p"}`, 200, `"Nodes\":[]`)
	request("namespace", `{"namespace":""}`, 200)
	request("trace?target=ingress/shop", "", 400, "one namespace")
	request("query", `{"query":"MATCH (p:Pod) RETURN p"}`, 200, "checkout-1")
}

func TestWebRejectsReadOnlyMutations(t *testing.T) {
	for _, tc := range []struct {
		info ContextInfo
		body string
	}{
		{ContextInfo{Trace: "ingress/shop"}, `{"query":"MATCH (p:Pod) DELETE p"}`},
		{ContextInfo{Offline: true}, `{"query":"MATCH (p:Pod) DELETE p"}`},
		{ContextInfo{}, `{"query":"MATCH (p:Pod) DELETE p","readOnly":true}`},
		{ContextInfo{}, `{"query":"WATCH MATCH (p:Pod) DELETE p"}`},
		{ContextInfo{}, `{"query":"EXPLAIN MATCH (p:Pod) DELETE p"}`},
	} {
		api := &webAPI{info: tc.info}
		router := gin.New()
		router.POST("/api/query", api.handleQuery)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/api/query", strings.NewReader(tc.body)))
		if w.Code != 400 || !strings.Contains(w.Body.String(), "read-only") {
			t.Errorf("%s returned %d: %s", tc.body, w.Code, w.Body)
		}
	}
}
