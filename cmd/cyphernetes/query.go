package main

import (
	"github.com/avitaltamir/cyphernetes/internal/cliquery"
	"github.com/spf13/cobra"
)

var queryCmd = &cobra.Command{
	Use:   "query [Cypher-inspired query]",
	Short: "Execute a Cypher-inspired query against Kubernetes",
	Long:  "Use the 'query' subcommand to execute a single Cypher-inspired query against your Kubernetes resources.",
	Args:  cobra.ExactArgs(1),
}

func init() {
	cliquery.Configure(queryCmd, formatJson)
	rootCmd.AddCommand(queryCmd)
}
