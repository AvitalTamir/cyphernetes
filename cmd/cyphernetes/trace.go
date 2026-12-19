package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/trace"
	"github.com/spf13/cobra"
)

func init() {
	cmd := &cobra.Command{
		Use:          "trace ingress/NAME|service/NAME",
		Short:        "Trace an Ingress or Service to its backing Pods",
		Example:      "  cyphernetes trace ingress/shop -n production\n  cyphernetes trace service/checkout -n production -f examples/trace/shop.yaml --json",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
	}
	addWebFlags(cmd)
	web := cmd.Flags().Bool("web", false, "Show the trace in the local web interface")
	asJSON := cmd.Flags().Bool("json", false, "Print the graph, findings and query as JSON")
	cmd.MarkFlagsMutuallyExclusive("web", "json")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if core.AllNamespaces || core.Namespace == "" {
			return fmt.Errorf("trace requires one namespace (use -n instead of -A)")
		}
		core.CleanOutput = true
		p, err := readProvider(cmd)
		if err != nil {
			return err
		}
		if *web {
			return serveWeb(cmd, p, args[0])
		}
		report, err := trace.Run(p, core.Namespace, args[0])
		if err != nil {
			return err
		}
		if *asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(report)
		}
		var out strings.Builder
		fmt.Fprintf(&out, "Trace %s in namespace %s\n", args[0], core.Namespace)
		for _, f := range report.Findings {
			fmt.Fprintf(&out, "  %-7s  %s  %s\n", f.Status, f.Resource, f.Message)
		}
		fmt.Fprintf(&out, "\nQuery\n%s\n", report.Query)
		_, err = fmt.Fprint(cmd.OutOrStdout(), out.String())
		return err
	}
	rootCmd.AddCommand(cmd)
}
