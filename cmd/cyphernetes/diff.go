package main

import (
	"encoding/json"
	"fmt"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/spf13/cobra"
)

func init() {
	cmd := &cobra.Command{
		Use:          "diff BEFORE AFTER",
		Short:        "Show changes to resources and relationships in two sets of manifests",
		Args:         cobra.ExactArgs(2),
		Example:      "  cyphernetes diff ./before ./after",
		SilenceUsage: true,
		RunE:         runDiff,
	}
	cmd.Flags().Bool("json", false, "Write changes as a JSON array")
	rootCmd.AddCommand(cmd)
}

func runDiff(cmd *cobra.Command, args []string) error {
	if args[0] == "-" && args[1] == "-" {
		return fmt.Errorf("only one input can be stdin")
	}
	before, err := manifest.Load(args[0])
	if err != nil {
		return err
	}
	after, err := manifest.Load(args[1])
	if err != nil {
		return err
	}
	changes, err := core.Diff(before.Resources(), after.Resources())
	if err != nil {
		return err
	}
	w := cmd.OutOrStdout()
	if asJSON, _ := cmd.Flags().GetBool("json"); asJSON {
		return json.NewEncoder(w).Encode(changes)
	}
	for _, change := range changes {
		if _, err := fmt.Fprintln(w, change); err != nil {
			return err
		}
	}
	return nil
}
