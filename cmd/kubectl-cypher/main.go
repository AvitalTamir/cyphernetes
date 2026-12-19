/*
Copyright © 2023 Avital Tamir <avital.osog@gmail.com>
*/
package main

import (
	"fmt"
	"os"

	"github.com/avitaltamir/cyphernetes/internal/cliquery"
	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/spf13/cobra"
)

var Version = "dev"

var rootCmd = &cobra.Command{
	Use:   "kubectl-cypher [Cyphernetes query]",
	Short: "Execute Cyphernetes queries against Kubernetes as a kubectl plugin",
	Long:  `kubectl-cypher is a kubectl plugin that allows you to execute Cyphernetes queries against your Kubernetes resources.`,
	Args: func(cmd *cobra.Command, args []string) error {
		// Check version flag first
		versionFlag, _ := cmd.Flags().GetBool("version")
		if versionFlag {
			return nil
		}
		// Otherwise require exactly 1 argument
		return cobra.ExactArgs(1)(cmd, args)
	},
	PreRunE: func(cmd *cobra.Command, args []string) error {
		// Handle version flag
		versionFlag, _ := cmd.Flags().GetBool("version")
		if versionFlag {
			fmt.Print(getVersionInfo())
			os.Exit(0)
		}

		return nil
	},
}

func getVersionInfo() string {
	return fmt.Sprintf(
		"kubectl-cypher %s\n"+
			"License: Apache 2.0\n"+
			"Source: https://github.com/avitaltamir/cyphernetes\n",
		Version,
	)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	// Global flags
	rootCmd.PersistentFlags().StringVarP(&core.Namespace, "namespace", "n", "default", "The namespace to query against")
	rootCmd.PersistentFlags().BoolVarP(&core.AllNamespaces, "all-namespaces", "A", false, "Query all namespaces")
	rootCmd.PersistentFlags().StringVar(&core.KubeContext, "context", "", "The kubeconfig context to use (defaults to the current context)")
	rootCmd.PersistentFlags().BoolVar(&core.NoColor, "no-color", false, "Disable colored output")
	rootCmd.PersistentFlags().Bool("dry-run", false, "Enable dry-run mode for all operations")

	cliquery.Configure(rootCmd, nil)
	rootCmd.Flags().BoolP("version", "v", false, "Show version and exit")
}
