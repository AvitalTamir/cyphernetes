package cliquery

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/spf13/cobra"
)

func TestLocalQuery(t *testing.T) {
	t.Setenv("KUBECONFIG", "/missing")
	t.Setenv("HOME", t.TempDir())
	for _, tc := range []struct {
		query   string
		wantErr string
	}{
		{"MATCH (s:Service)->(p:Pod) RETURN s.metadata.name;", ""},
		{"MATCH (p:Pod) DELETE p", "read-only"},
		{"MATCH (p:Pod) SET p.metadata.labels.app = \"other\"", "read-only"},
		{`CREATE (c:ConfigMap {"metadata":{"name":"foo"}})`, "read-only"},
		{"IN prod MATCH (p:Pod) RETURN p", "IN cannot"},
	} {
		cmd := &cobra.Command{Use: "query", Args: cobra.ExactArgs(1)}
		Configure(cmd, nil)
		var stdout bytes.Buffer
		cmd.SetOut(&stdout)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs([]string{"-f", "../../docs/static/playground/shop.yaml", "--graph", tc.query})
		err := cmd.Execute()
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || stdout.Len() != 0 {
				t.Errorf("%q: got %v, %v", tc.query, err, stdout.String())
			}
			continue
		}
		var result core.QueryResult
		if err != nil || json.Unmarshal(stdout.Bytes(), &result) != nil || len(result.Graph.Edges) != 2 || result.Graph.Edges[0].Evidence == "" {
			t.Fatalf("offline query failed: %v, %v", err, stdout.String())
		}
	}
}

func TestReadOnlyModes(t *testing.T) {
	t.Setenv("KUBECONFIG", "/missing")
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	const query = "MATCH (p:Pod) RETURN p.metadata.name"
	for _, tc := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"-f", "../../docs/static/playground/shop.yaml", "/* plan */ explain\n" + query}, ""},
		{[]string{"EXPLAIN MATCH (p:Pod) DELETE p"}, "read-only"},
		{[]string{"--watch", "EXPLAIN " + query}, "EXPLAIN"},
		{[]string{"--watch", "MATCH (p:Pod) DELETE p"}, "read-only"},
		{[]string{"--watch", "IN prod " + query}, "IN cannot"},
		{[]string{"--watch", query, "-f", "-"}, "stdin"},
		{[]string{"--watch", query, "--format", "yaml"}, "json"},
		{[]string{"--watch", query, "--interval", "0s"}, "positive"},
		{[]string{query, "--interval", "1s"}, "requires --watch"},
	} {
		cmd := &cobra.Command{Use: "query", Args: cobra.ExactArgs(1)}
		Configure(cmd, nil)
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(tc.args)
		err := cmd.Execute()
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || out.Len() != 0 {
				t.Errorf("%v: got %v, %s", tc.args, err, out.String())
			}
			continue
		}
		var plan core.Plan
		if err != nil || json.Unmarshal(out.Bytes(), &plan) != nil || len(plan.Steps) != 2 || plan.Steps[0].Clause != "MATCH" {
			t.Fatalf("invalid plan: %v, %s", err, out.String())
		}
	}
}

func TestWatchEmitsChangesOnly(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var out bytes.Buffer
	calls := 0
	err := watch(ctx, &out, time.Millisecond, func() (any, error) {
		calls++
		if calls == 3 {
			cancel()
			return map[string]int{"count": 2}, nil
		}
		return map[string]int{"count": 1}, nil
	})
	if err != nil || calls != 3 || out.String() != "{\"count\":1}\n{\"count\":2}\n" {
		t.Fatalf("got %d polls, %q, %v", calls, out.String(), err)
	}
}
