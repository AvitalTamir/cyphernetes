// Package cliquery implements the query command shared by cyphernetes and kubectl cypher.
package cliquery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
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
	watching := cmd.Flags().Bool("watch", false, "Poll a read-only query and print changes as JSON lines")
	interval := cmd.Flags().Duration("interval", 2*time.Second, "Polling interval for --watch")
	cmd.Flags().StringVar(&out.format, "format", "json", "Output format (json or yaml)")
	cmd.Flags().BoolVar(&out.graph, "graph", false, "Include the resource graph and relationship evidence")
	cmd.Flags().BoolVarP(&out.raw, "raw-output", "r", false, "Disable JSON syntax highlighting")
	cmd.Long += "\nPrefix a read-only query with EXPLAIN to see its plan."
	cmd.SilenceUsage = true
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		core.CleanOutput = true
		mode, query := core.SplitMode(args[0])
		offline := cmd.Flags().Changed("file")
		if out.format != "json" && out.format != "yaml" {
			return fmt.Errorf("invalid value for --format: must be 'json' or 'yaml'")
		}
		if offline && (*file == "" || core.KubeContext != "") {
			return fmt.Errorf("--file requires a path or - and cannot be combined with --context")
		}
		if cmd.Flags().Changed("interval") && (!*watching || *interval <= 0) {
			return fmt.Errorf("--interval requires --watch and a positive duration")
		}
		if *watching && mode == "EXPLAIN" {
			return fmt.Errorf("--watch cannot be combined with EXPLAIN")
		}
		if *watching && *file == "-" {
			return fmt.Errorf("--watch cannot reload stdin")
		}
		if *watching && out.format != "json" {
			return fmt.Errorf("--watch requires --format json")
		}
		if mode == "" && core.NewLexer(query).NextToken().Type == core.EOF {
			return nil
		}
		parse := core.ParseQuery
		readOnly := offline || mode != "" || *watching
		if readOnly {
			parse = core.ParseReadOnly
		}
		ast, err := parse(query)
		if err != nil {
			return err
		}
		namespace := core.Namespace
		if core.AllNamespaces || (offline && !cmd.Flags().Changed("namespace")) {
			namespace = ""
		}
		var opts []core.ExecuteOption
		if out.graph {
			opts = append(opts, core.WithEvidence())
		}
		if !readOnly {
			dryRun, err := cmd.Flags().GetBool("dry-run")
			if err != nil {
				return err
			}
			opts = append(opts, core.WithDryRun(dryRun))
		}
		var executor *core.QueryExecutor
		reload := offline && *watching
		run := func() (any, error) {
			if executor == nil || reload {
				// Initialize user relationships once, then reload only the manifests.
				executor, err = newExecutor(*file, executor != nil)
				if err != nil {
					return nil, err
				}
			}
			if mode == "EXPLAIN" {
				return executor.Explain(ast)
			}
			result, err := executor.Execute(ast, namespace, opts...)
			if err != nil {
				return nil, fmt.Errorf("executing query: %w", err)
			}
			if out.graph {
				return result, nil
			}
			return result.Data, nil
		}
		if *watching {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			return watch(ctx, cmd.OutOrStdout(), *interval, run)
		}
		result, err := run()
		if err != nil {
			return err
		}
		return out.write(cmd.OutOrStdout(), result)
	}
}

func newExecutor(file string, reload bool) (*core.QueryExecutor, error) {
	var p provider.Provider
	var err error
	if file != "" {
		p, err = manifest.Load(file)
	} else {
		p, err = apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
			QuietMode: true,
			Context:   core.KubeContext,
		})
	}
	if err != nil {
		return nil, fmt.Errorf("creating provider: %w", err)
	}
	if reload {
		return core.NewQueryExecutor(p)
	}
	return core.InitQueryExecutor(p)
}

func watch(ctx context.Context, w io.Writer, interval time.Duration, run func() (any, error)) error {
	var previous []byte
	for ctx.Err() == nil {
		value, err := run()
		if err != nil {
			return err
		}
		line, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if !bytes.Equal(line, previous) {
			if _, err := w.Write(append(line, '\n')); err != nil {
				return err
			}
			previous = line
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
	return nil
}

func (o output) write(w io.Writer, value any) error {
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
