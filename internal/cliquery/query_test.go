package cliquery

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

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
		if err != nil || json.Unmarshal(stdout.Bytes(), &result) != nil || len(result.Graph.Edges) != 2 {
			t.Fatalf("offline query failed: %v, %v", err, stdout.String())
		}
	}
}
