package main

import (
	"fmt"
	"strings"

	"github.com/avitaltamir/cyphernetes/internal/mcpserver"
	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

func init() {
	cmd := &cobra.Command{
		Use:          "mcp",
		Short:        "Serve read-only Kubernetes queries over MCP stdio",
		Example:      "  cyphernetes mcp -n shop\n  cyphernetes mcp -f ./after --base ./before",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
	}
	file := cmd.Flags().StringP("file", "f", "", "Read local manifests instead of the cluster")
	base := cmd.Flags().String("base", "", "Earlier manifests to compare with --file")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		offline := cmd.Flags().Changed("file")
		switch {
		case strings.EqualFold(core.LogLevel, "debug"):
			return fmt.Errorf("debug logging is disabled for MCP")
		case *file == "-" || *base == "-":
			return fmt.Errorf("stdin is reserved for MCP")
		case offline && (*file == "" || core.KubeContext != ""):
			return fmt.Errorf("--file requires a path and cannot be combined with --context")
		case cmd.Flags().Changed("base") && (!offline || *base == ""):
			return fmt.Errorf("--base requires a path and --file")
		case cmd.Flags().Changed("namespace") && (core.AllNamespaces || core.Namespace == ""):
			return fmt.Errorf("choose a namespace with -n or use -A for all namespaces")
		}

		core.CleanOutput = true
		namespace := core.Namespace
		if core.AllNamespaces || (offline && !cmd.Flags().Changed("namespace")) {
			namespace = ""
		}
		var p provider.Provider
		var before *manifest.Provider
		var err error
		if offline {
			p, err = manifest.Load(*file)
			if err == nil && *base != "" {
				before, err = manifest.Load(*base)
			}
		} else {
			p, err = apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
				QuietMode: true,
				Context:   core.KubeContext,
			})
		}
		if err != nil {
			return err
		}
		server, err := mcpserver.New(p, namespace, before)
		if err != nil {
			return err
		}
		return server.Run(cmd.Context(), &mcp.StdioTransport{})
	}
	rootCmd.AddCommand(cmd)
}
