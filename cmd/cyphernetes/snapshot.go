package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"
	"github.com/spf13/cobra"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func init() {
	rootCmd.AddCommand(&cobra.Command{
		Use:          "snapshot KIND[,KIND...]",
		Short:        "Save selected resources as a Kubernetes List for offline queries",
		Long:         "Write selected resources to stdout as a JSON List. Requesting Secrets fails the snapshot. Review the file before sharing it, as other resources may contain sensitive values.",
		Example:      "  cyphernetes snapshot Deployment,Service,Pod -n shop > snapshot.json",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			p, err := apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
				Context:   core.KubeContext,
				QuietMode: true,
			})
			if err != nil {
				return err
			}
			ns := core.Namespace
			if core.AllNamespaces {
				ns = ""
			}
			return writeSnapshot(cmd.OutOrStdout(), p, args[0], ns)
		},
	})
}

func writeSnapshot(w io.Writer, p provider.Provider, kinds, namespace string) error {
	seen := make(map[schema.GroupVersionResource]bool)
	items := []map[string]any{}
	for _, name := range strings.Split(kinds, ",") {
		kind := strings.ToLower(strings.TrimSpace(name))
		gvr, err := p.FindGVR(kind)
		if err != nil {
			return err
		}
		if gvr.Resource == "secrets" {
			return fmt.Errorf("snapshots cannot include Secrets")
		}
		if seen[gvr] {
			continue
		}
		seen[gvr] = true
		value, err := p.GetK8sResources(kind, "", "", namespace)
		if err != nil {
			return fmt.Errorf("listing %s: %w", kind, err)
		}
		resources, ok := value.([]map[string]any)
		if !ok {
			return fmt.Errorf("unexpected list for %s: %T", kind, value)
		}
		for _, resource := range resources {
			if resource["kind"] == "Secret" {
				return fmt.Errorf("snapshots cannot include Secrets")
			}
			metadata, _ := resource["metadata"].(map[string]any)
			delete(metadata, "managedFields")
			items = append(items, resource)
		}
	}
	return json.NewEncoder(w).Encode(map[string]any{"apiVersion": "v1", "kind": "List", "items": items})
}
