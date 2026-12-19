---
sidebar_position: 7
---

# Go integration

Use `core.ParseReadOnly` to limit input to a single read query. Create a separate executor for each dataset. This example prints both the projected fields and their resource graph.

```go
package main

import (
    "encoding/json"
    "log"
    "os"

    "github.com/avitaltamir/cyphernetes/pkg/core"
    "github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

func main() {
    p, err := manifest.Load("docs/static/playground/shop.yaml")
    if err != nil { log.Fatal(err) }
    q, err := core.NewQueryExecutor(p)
    if err != nil { log.Fatal(err) }
    ast, err := core.ParseReadOnly("MATCH (s:Service)->(p:Pod) RETURN s.metadata.name, p.metadata.name")
    if err != nil { log.Fatal(err) }
    result, err := q.Execute(ast, "shop")
    if err != nil { log.Fatal(err) }
    if err := json.NewEncoder(os.Stdout).Encode(result); err != nil { log.Fatal(err) }
}
```

Pass an empty namespace to query all namespaces. For YAML in memory, call `manifest.Parse(data)`. For a live cluster, use `apiserver.NewAPIServerProvider()` from `pkg/provider/apiserver`.

Each `core.NewQueryExecutor(p)` discovers relationships on demand and caches them for its provider. Call `q.Describe("Pod")` for field paths or `q.RelationshipRules()` for the full index. For multi-context queries, `core.InitQueryExecutor(p)` initializes a shared executor and loads local relationship rules once per process.

## Implementing a provider

Implement [provider.Provider](https://github.com/AvitalTamir/cyphernetes/blob/main/pkg/provider/interface.go) to supply another data source.

- `GetK8sResources` receives kind, field selector, label selector and namespace. Return a slice of unstructured objects as `[]map[string]interface{}`. Each object needs a kind and metadata with a name.
- `FindGVR` resolves a kind to a group, version and plural resource. `GetOpenAPIResourceSpecs` supplies field paths for schema discovery.
- `CreateProviderForContext` supplies the provider for a named context. A local provider can return an error.
- Create, patch and delete receive a per-call dry-run flag. A read-only provider should return an error for every write.

For trusted queries that need writes, parse with `core.ParseQuery` and pass `core.WithDryRun(true)` to `Execute` to request a server-side dry run. The API server still receives the request and checks write permissions.
