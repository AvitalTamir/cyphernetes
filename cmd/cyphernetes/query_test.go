package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRunQuery(t *testing.T) {
	if os.Getenv("TEST_RUN_QUERY") == "1" {
		os.Args = append([]string{"cyphernetes", "query", "--context", "fake"}, flag.Args()...)
		main()
		os.Exit(0)
	}

	// Exercise the actual command, including discovery, without a cluster.
	var schemaRequests atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/openapi/") {
			schemaRequests.Add(1)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api":
			fmt.Fprint(w, `{"versions":["v1"]}`)
		case "/apis":
			fmt.Fprint(w, `{"groups":[]}`)
		case "/api/v1":
			fmt.Fprint(w, `{"groupVersion":"v1","resources":[{"name":"pods","kind":"Pod","namespaced":true,"verbs":["list"]},{"name":"services","kind":"Service","namespaced":true,"verbs":["list"]}]}`)
		case "/openapi/v3":
			fmt.Fprint(w, `{"paths":{}}`)
		case "/api/v1/namespaces/default/services":
			fmt.Fprint(w, `{"kind":"ServiceList","apiVersion":"v1","items":[{"kind":"Service","apiVersion":"v1","metadata":{"name":"www","namespace":"default"},"spec":{"selector":{"app":"shop"}}}]}`)
		case "/api/v1/namespaces/default/pods":
			fmt.Fprint(w, `{"kind":"PodList","apiVersion":"v1","items":[{"kind":"Pod","apiVersion":"v1","metadata":{"name":"web","namespace":"default","labels":{"app":"shop"}}}]}`)
		case "/api/v1/namespaces/default/pods/web":
			if r.Method != http.MethodPatch || r.URL.Query().Get("dryRun") != "All" {
				t.Errorf("expected dry-run patch, got %s %s", r.Method, r.URL)
			}
			fmt.Fprint(w, `{"kind":"Pod","apiVersion":"v1","metadata":{"name":"web","namespace":"default"}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()
	home := t.TempDir()
	path := filepath.Join(home, "config")
	config := fmt.Sprintf(`apiVersion: v1
kind: Config
clusters:
- name: fake
  cluster:
    server: %s
contexts:
- name: fake
  context:
    cluster: fake
`, api.URL)
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}

	const query = "MATCH (p:Pod) RETURN p.metadata.name"
	for _, tc := range []struct {
		name    string
		args    []string
		want    string
		wantErr string
	}{
		{"json", []string{query}, `"p"`, ""},
		{"yaml", []string{"--format", "yaml", query}, "name: web", ""},
		{"graph", []string{"--graph", "MATCH (s:Service)->(p:Pod) RETURN p.metadata.name"}, `"SERVICE_EXPOSE_POD"`, ""},
		{"dry run", []string{"--dry-run", `MATCH (p:Pod) SET p.metadata.labels.track = "demo" RETURN p.metadata.name`}, `"p"`, ""},
		{"comment", []string{"// ignored\n/* also ignored */"}, "", ""},
		{"provider", []string{"--context", "missing", query}, "", "creating provider"},
		{"parse", []string{"BAD QUERY"}, "", "parse error"},
		{"execution", []string{"MATCH (p:Nonexistent) RETURN p"}, "", "executing query"},
		{"invalid format", []string{"--format", "bad", query}, "", "invalid value for --format"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestRunQuery$", "--"}, tc.args...)...)
			cmd.Env = append(os.Environ(), "TEST_RUN_QUERY=1", "KUBECONFIG="+path, "HOME="+home)
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if n := schemaRequests.Swap(0); (tc.name == "json" || tc.name == "graph") && n != 0 {
				t.Errorf("expected no OpenAPI requests for %v, got %d", tc.args, n)
			}
			if (err != nil) != (tc.wantErr != "") || !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("exit %v, stderr %q", err, stderr.String())
			}
			got := stdout.String()
			if (tc.want == "" && got != "") || !strings.Contains(got, tc.want) {
				t.Fatalf("stdout %q, want %q", got, tc.want)
			}
			if got != "" && tc.name != "yaml" && !json.Valid(stdout.Bytes()) {
				t.Fatalf("invalid JSON %q", got)
			}
			if tc.name == "json" && strings.Contains(got, `"Graph"`) {
				t.Fatal("graph must be opt-in")
			}
		})
	}
}
