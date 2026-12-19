package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckComparesFullPaths(t *testing.T) {
	// The projected Service stays the same while its selected Deployment changes.
	const rule = "MATCH (s:Service)->(d:Deployment) RETURN s.metadata.name;"
	dir := t.TempDir()
	for _, file := range []string{"allow.require.cypher", "deny.cypher"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(rule), 0600); err != nil {
			t.Fatal(err)
		}
	}
	examples := filepath.Join("..", "..", "examples", "checks")
	before, after := filepath.Join(examples, "before"), filepath.Join(examples, "after")
	var out bytes.Buffer
	if err := checkManifests(&out, after, dir, before, ""); err == nil || !strings.Contains(err.Error(), "2 of 2") {
		t.Fatalf("expected both checks to fail: %v", err)
	}
	for _, msg := range []string{"missing Service/shop/catalog -> Deployment/shop/catalog-stable", "forbidden Service/shop/catalog -> Deployment/shop/catalog-preview"} {
		if !strings.Contains(out.String(), msg) {
			t.Errorf("missing %q from %s", msg, out.String())
		}
	}
	if err := checkManifests(io.Discard, after, dir, after, ""); err != nil {
		t.Fatalf("unchanged paths should pass: %v", err)
	}
}

func TestCheckRules(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, dir := range []string{".cyphernetes", "input"} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(file, text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("input/pod.yaml", "apiVersion: v1\nkind: Pod\nmetadata: {name: web, namespace: shop}")
	const rule = "MATCH (p:Pod) RETURN p.metadata.name"
	write(".cyphernetes/deny.cypher", rule)
	var out bytes.Buffer
	check := func(ns string, want string) {
		t.Helper()
		out.Reset()
		err := checkManifests(&out, "input", "", "", ns)
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(out.String()+err.Error(), want)) {
			t.Fatalf("wanted %q, got %v %s", want, err, out.String())
		}
	}
	check("", "forbidden Pod/shop/web")
	check("other", "")
	if err := os.Mkdir("input/.cyphernetes", 0700); err != nil {
		t.Fatal(err)
	}
	check("", "no .cypher rules")
	const file = "input/.cyphernetes/web.require.cypher"
	write(file, rule)
	check("", "")
	check("other", "expected at least one matching path")
	write(file, `MATCH (p:Pod) WHERE x.metadata.name = "web" RETURN p`)
	check("", "is not defined")
	write(file, `MATCH (p:Pod) WHERE p.metadata.name =~ "[" RETURN p`)
	check("", "error parsing regexp")
	write(file, "MATCH (p:Pod) DELETE p")
	check("", "read-only")
	write(file, "IN production "+rule)
	check("", "IN cannot switch contexts")
}
