package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestMCPFlags(t *testing.T) {
	if os.Getenv("TEST_MCP_FLAGS") == "1" {
		os.Args = append([]string{"cyphernetes", "mcp"}, flag.Args()...)
		main()
		os.Exit(0)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-f", "-"}, "stdin"},
		{[]string{"-f", "after", "--base", "-"}, "stdin"},
		{[]string{"-f", ""}, "--file requires"},
		{[]string{"-f", "after", "--context", "east"}, "--context"},
		{[]string{"--base", "before"}, "--base requires"},
		{[]string{"-n", "shop", "-A"}, "choose a namespace"},
		{[]string{"-n", ""}, "choose a namespace"},
		{[]string{"--loglevel", "debug"}, "debug logging"},
	} {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=^TestMCPFlags$", "--"}, tc.args...)...)
		cmd.Env = append(os.Environ(), "TEST_MCP_FLAGS=1", "KUBECONFIG="+os.DevNull, "KUBERNETES_SERVICE_HOST=")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if out, err := cmd.Output(); err == nil || len(out) != 0 || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%v: err %v, stdout %q, stderr %q", tc.args, err, out, stderr.String())
		}
	}
}
