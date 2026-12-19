package main

import (
	"bytes"
	"encoding/json"
	"github.com/spf13/cobra"
	"strings"
	"testing"
)

func TestDiffCommand(t *testing.T) {
	const before = "../../examples/checks/before"
	const after = "../../examples/checks/after"
	var out bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	asJSON := cmd.Flags().Bool("json", false, "")
	if err := runDiff(cmd, []string{before, after}); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"catalog-preview", "catalog-stable", "Service/shop/catalog"} {
		if !strings.Contains(out.String(), expected) {
			t.Errorf("expected %q in %s", expected, out.String())
		}
	}
	out.Reset()
	*asJSON = true
	if err := runDiff(cmd, []string{before, before}); err != nil || !json.Valid(out.Bytes()) || strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("expected empty change list, got %s (%v)", out.String(), err)
	}
	for _, args := range [][]string{{"-", "-"}, {"missing", after}, {before, "missing"}} {
		if runDiff(cmd, args) == nil {
			t.Fatalf("accepted invalid inputs %v", args)
		}
	}
}
