// Package cliquery implements the query command shared by cyphernetes and kubectl cypher.
package cliquery

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/spf13/cobra"
	"golang.org/x/term"
	"gopkg.in/yaml.v3"
)

type output struct {
	format   string
	graph    bool
	raw      bool
	colorize func(string) string
}

// Configure installs query flags and a handler. Pass nil to disable terminal colors.
func Configure(cmd *cobra.Command, colorize func(string) string) {
	out := output{colorize: colorize}
	file := cmd.Flags().StringP("file", "f", "", "Query local manifests, a directory, or - for stdin (read-only)")
	cmd.Flags().StringVar(&out.format, "format", "json", "Output format (json or yaml)")
	cmd.Flags().BoolVar(&out.graph, "graph", false, "Include the resource graph alongside the data")
	cmd.Flags().BoolVarP(&out.raw, "raw-output", "r", false, "Disable JSON syntax highlighting")
	cmd.SilenceUsage = true
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		core.CleanOutput = true
		if out.format != "json" && out.format != "yaml" {
			return fmt.Errorf("invalid value for --format: must be 'json' or 'yaml'")
		}
		if core.NewLexer(args[0]).NextToken().Type == core.EOF {
			return nil
		}
		if cmd.Flags().Changed("file") {
			if *file == "" || core.KubeContext != "" {
				return fmt.Errorf("--file requires a path or - and cannot be combined with --context")
			}
			ast, err := core.ParseReadOnly(args[0])
			if err != nil {
				return err
			}
			p, err := manifest.Load(*file)
			if err != nil {
				return err
			}
			executor, err := core.InitQueryExecutor(p)
			if err != nil {
				return err
			}
			namespace := ""
			if cmd.Flags().Changed("namespace") {
				namespace = core.Namespace
			}
			results, err := executor.Execute(ast, namespace)
			if err != nil {
				return err
			}
			return out.write(cmd.OutOrStdout(), results)
		}
		ast, err := core.ParseQuery(args[0])
		if err != nil {
			return err
		}

		p, err := apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
			QuietMode: true,
			Context:   core.KubeContext,
		})
		if err != nil {
			return fmt.Errorf("creating provider: %w", err)
		}
		executor, err := core.InitQueryExecutor(p)
		if err != nil {
			return fmt.Errorf("initializing query executor: %w", err)
		}
		dryRun, err := cmd.Flags().GetBool("dry-run")
		if err != nil {
			return err
		}
		results, err := executor.Execute(ast, core.Namespace, core.WithDryRun(dryRun))
		if err != nil {
			return fmt.Errorf("executing query: %w", err)
		}
		return out.write(cmd.OutOrStdout(), results)
	}
}

func (o output) write(w io.Writer, results core.QueryResult) error {
	var value any = results.Data
	if o.graph {
		value = results
	}
	if o.format == "yaml" {
		return yaml.NewEncoder(w).Encode(value)
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling results: %w", err)
	}
	if file, ok := w.(*os.File); ok && o.colorize != nil && !o.raw && !core.NoColor && term.IsTerminal(int(file.Fd())) {
		data = []byte(o.colorize(string(data)))
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}
