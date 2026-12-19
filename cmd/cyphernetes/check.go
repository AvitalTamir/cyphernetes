package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/util/sets"
)

func init() {
	cmd := &cobra.Command{
		Use:          "check PATH",
		Short:        "Check local manifests against read-only Cyphernetes queries",
		Long:         "Each .cypher file forbids matching paths. A .require.cypher file requires a match. With --base, only new forbidden paths and lost required paths fail.",
		Example:      "  cyphernetes check ./after --base ./before --rules .cyphernetes",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
	}
	rules := cmd.Flags().String("rules", "", "Directory of queries (default PATH/.cyphernetes or ./.cyphernetes)")
	base := cmd.Flags().String("base", "", "Earlier manifests to compare with PATH")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if core.KubeContext != "" {
			return fmt.Errorf("check only reads local files and cannot use --context")
		}
		namespace := ""
		if cmd.Flags().Changed("namespace") && !core.AllNamespaces {
			namespace = core.Namespace
		}
		return checkManifests(cmd.OutOrStdout(), args[0], *rules, *base, namespace)
	}
	rootCmd.AddCommand(cmd)
}

func checkManifests(w io.Writer, path, rules, base, namespace string) error {
	if path == "-" && base == "-" {
		return fmt.Errorf("only one input can be stdin")
	}
	if rules == "" {
		rules = ".cyphernetes"
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			local := filepath.Join(path, rules)
			if _, err := os.Stat(local); !os.IsNotExist(err) {
				rules = local
			}
		}
	}
	files, err := os.ReadDir(rules)
	if err != nil {
		return err
	}
	after, err := manifest.Load(path)
	if err != nil {
		return err
	}
	var before *manifest.Provider
	if base != "" {
		before, err = manifest.Load(base)
		if err != nil {
			return err
		}
	}

	total, failed := 0, 0
	for _, file := range files {
		name := file.Name()
		if !strings.HasSuffix(name, ".cypher") || file.IsDir() {
			continue
		}
		if !file.Type().IsRegular() {
			return fmt.Errorf("%s must be a regular file", name)
		}
		query, err := os.ReadFile(filepath.Join(rules, name))
		if err != nil {
			return err
		}
		total++
		required := strings.HasSuffix(name, ".require.cypher")
		failures, err := checkRule(before, after, string(query), namespace, required)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		report := "PASS " + name
		if len(failures) > 0 {
			failed++
			report = "FAIL " + name + "\n  " + strings.Join(failures, "\n  ")
		}
		if _, err := fmt.Fprintln(w, report); err != nil {
			return err
		}
	}
	if total == 0 {
		return fmt.Errorf("no .cypher rules in %s", rules)
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d checks failed", failed, total)
	}
	return nil
}

func checkRule(before, after *manifest.Provider, query, namespace string, required bool) ([]string, error) {
	matches := func(p *manifest.Provider) (sets.Set[string], error) {
		ast, err := core.ParseReadOnly(query)
		if err != nil {
			return nil, err
		}
		q, err := core.NewQueryExecutor(p)
		if err != nil {
			return nil, err
		}
		if _, err := q.Explain(ast); err != nil {
			return nil, err
		}
		var paths []string
		_, err = q.Execute(ast, namespace, core.WithPaths(&paths))
		return sets.New(paths...), err
	}
	current, err := matches(after)
	if err != nil {
		return nil, err
	}
	if required && before == nil {
		if len(current) == 0 {
			return []string{"expected at least one matching path"}, nil
		}
		return nil, nil
	}
	var previous sets.Set[string]
	if before != nil {
		previous, err = matches(before)
		if err != nil {
			return nil, fmt.Errorf("base: %w", err)
		}
	}
	reason := "forbidden "
	if required {
		reason = "missing "
		current, previous = previous, current
	}
	paths := sets.List(current.Difference(previous))
	for i := range paths {
		paths[i] = reason + paths[i]
	}
	return paths, nil
}
