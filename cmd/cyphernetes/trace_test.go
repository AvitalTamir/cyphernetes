package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/trace"
)

func TestTraceCommand(t *testing.T) {
	if os.Getenv("TEST_TRACE") == "1" {
		os.Args = append([]string{"cyphernetes", "trace"}, flag.Args()...)
		main()
		os.Exit(0)
	}
	run := func(wantErr string, args ...string) string {
		t.Helper()
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestTraceCommand$", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "TEST_TRACE=1", "KUBECONFIG="+os.DevNull, "KUBERNETES_SERVICE_HOST=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if (err != nil) != (wantErr != "") || !strings.Contains(stderr.String(), wantErr) || (err != nil && len(out) != 0) {
			t.Fatalf("%v: err %v, stdout %q, stderr %q", args, err, out, stderr.String())
		}
		return string(out)
	}
	const path = "../../examples/trace/shop.yaml"
	text := run("", "ingress/shop", "-n", "production", "-f", path)
	for _, want := range []string{"ingress/shop", "production", "warning", "missing", "checkout-1", "MATCH"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	data := run("", "service/checkout", "-n", "production", "-f", path, "--json")
	var report trace.Report
	if err := json.Unmarshal([]byte(data), &report); err != nil || len(report.Graph.Nodes) == 0 || len(report.Findings) == 0 || report.Query == "" {
		t.Fatalf("invalid report: %v %s", err, data)
	}
	run("one namespace", "ingress/shop", "-A", "-f", path)
	run("--context", "ingress/shop", "--context", "east", "-f", path)
	run("--file", "ingress/shop", "-f", "")
}
