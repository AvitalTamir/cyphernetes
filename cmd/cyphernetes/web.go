package main

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider"
	"github.com/avitaltamir/cyphernetes/pkg/provider/apiserver"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
)

//go:embed web/*
var webFS embed.FS

var WebCmd = &cobra.Command{
	Use:          "web",
	Short:        "Start the Cyphernetes web interface on localhost",
	Example:      "  cyphernetes web -f examples/trace/shop.yaml -n production",
	Args:         cobra.NoArgs,
	SilenceUsage: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		p, err := readProvider(cmd)
		if err != nil {
			return err
		}
		return serveWeb(cmd, p, "")
	},
}

func init() {
	addWebFlags(WebCmd)
}

func addWebFlags(cmd *cobra.Command) {
	cmd.Flags().StringP("file", "f", "", "Read local manifests, a directory, or - for stdin")
	cmd.Flags().Uint16P("port", "p", 8080, "Local web port (tries the next available port if busy)")
}

func readProvider(cmd *cobra.Command) (provider.Provider, error) {
	if cmd.Flags().Changed("file") {
		file, _ := cmd.Flags().GetString("file")
		if file == "" || core.KubeContext != "" {
			return nil, fmt.Errorf("--file requires a path or - and cannot be combined with --context")
		}
		return manifest.Load(file)
	}
	return apiserver.NewAPIServerProviderWithOptions(&apiserver.APIServerProviderConfig{
		QuietMode: true,
		Context:   core.KubeContext,
	})
}

func serveWeb(cmd *cobra.Command, p provider.Provider, target string) error {
	var err error
	executor, err = core.InitQueryExecutor(p)
	if err != nil {
		return err
	}
	namespace := core.Namespace
	if core.AllNamespaces || (target == "" && cmd.Flags().Changed("file") && !cmd.Flags().Changed("namespace")) {
		namespace = ""
		core.AllNamespaces = false
	}
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	setupAPIRoutes(router, namespace, target)
	content, err := fs.Sub(webFS, "web")
	if err != nil {
		return err
	}
	router.NoRoute(gin.WrapH(http.FileServer(http.FS(content))))

	port, _ := cmd.Flags().GetUint16("port")
	var listener net.Listener
	for i := 0; i < 10; i++ {
		listener, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", int(port)+i))
		if err == nil {
			break
		}
	}
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: router}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	fmt.Fprintf(cmd.OutOrStdout(), "Starting Cyphernetes web interface at http://%s\nPress Ctrl+C to stop\n", listener.Addr())
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}
