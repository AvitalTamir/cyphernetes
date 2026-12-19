---
sidebar_position: 7
---

# Connect an agent with MCP

Give an agent the sample shop manifests and ask why traffic could reach `catalog-preview`. The read-only Model Context Protocol (MCP) server runs locally over standard input and output. This example needs no cluster, kubeconfig or listening port.

## Connect the sample shop

[Install Cyphernetes](./installation.md) and save [shop.yaml](/playground/shop.yaml) locally. In the repository, the same file is at `docs/static/playground/shop.yaml`.

Add this entry to your MCP client's server configuration. Replace the file path with the absolute path to your copy. If the client can't find `cyphernetes`, use the full path to the binary as `command`.

```json
{
  "mcpServers": {
    "shop": {
      "command": "cyphernetes",
      "args": ["mcp", "-f", "/absolute/path/to/shop.yaml", "-n", "shop"]
    }
  }
}
```

Reconnect the client to start the server, then try this prompt.

> Which Ingress and Service could route traffic to the `catalog-preview` Deployment? Use `explain_relationship` and quote the evidence for each hop. How could I restrict the Service to stable Pods?

## Check the evidence

The agent can pass this input to `explain_relationship`.

```json
{
  "query": "MATCH (i:Ingress)->(s:Service)->(d:Deployment) WHERE d.spec.template.metadata.labels.track = \"preview\" RETURN i.metadata.name, s.spec.selector, d.metadata.name"
}
```

The path is **store → catalog → catalog-preview** in the `shop` namespace. The two edges carry these exact `Evidence` values.

| Hop | Evidence |
| --- | --- |
| Ingress `store` → Service `catalog` | `Ingress.spec.rules[].http.paths[].backend.service.name matches Service.metadata.name (catalog)` |
| Service `catalog` → Deployment `catalog-preview` | `Deployment.spec.template.metadata.labels contains Service.spec.selector map[app:catalog]` |

The Ingress maps `shop.example.com/catalog` to the `catalog` Service. Its only selector is `app: catalog`, which both stable and preview Pod templates carry. The manifests show a possible route. They cannot establish endpoint readiness or whether any requests reached preview.

## Rerun the query yourself

Open [Preview traffic in the playground](/playground#preview), or run the same query from the directory containing `shop.yaml`. The CLI includes the evidence under `Graph.Edges`.

```bash
cyphernetes query -f shop.yaml -n shop --graph '
  MATCH (i:Ingress)->(s:Service)->(d:Deployment)
  WHERE d.spec.template.metadata.labels.track = "preview"
  RETURN i.metadata.name, s.spec.selector, d.metadata.name'
```

In the playground, change the `catalog` Service's selector to `selector: {app: catalog, track: stable}`. Run the query again. The preview path disappears.

## Choose the data source

- `cyphernetes mcp -f ./shop.yaml` reads a file or directory once at startup. It includes all namespaces unless you supply `-n`. Restart to pick up file changes.
- `cyphernetes mcp -f ./examples/checks/after --base ./examples/checks/before` enables `diff`. Use absolute paths in your client's configuration. Ask which route changed and why the stable Deployment disappeared from it.
- `cyphernetes mcp --context staging -n shop` reads through the Kubernetes API. Without flags, the server uses your current context and the `default` namespace. Use `-A` to opt into all namespaces.

Use a dedicated kubeconfig with read permissions limited to what you intend to share. Namespace selection applies to namespaced objects. Cluster-scoped resources can still be available through your credentials. The server rejects mutations, context switches inside queries, namespace overrides outside the selected namespace and requests for Secret objects. ConfigMaps, Pod specs, annotations and custom resources can still contain sensitive values. Review local snapshots and the client’s data handling before connecting an assistant. Treat object contents as data from the cluster.

## Tools

| Tool | Input | Output |
| --- | --- | --- |
| `query` | `query` | Projected fields from a single read-only query |
| `describe` | `kind` | Schema fields and relationship rules. Files use observed fields |
| `validate` | `query` | Query plan with resource kinds, filters, joins and projections. No object listing |
| `explain_relationship` | `query` | Graph of matching objects with the reference or selector behind each connection |
| `diff` | none | Changes between the two startup inputs. Available only with `-f` and `--base` |

The client cannot supply filesystem paths to a tool. Responses larger than 256 KiB return an error. Select specific fields and add a limit. Validation checks syntax, variables, kinds and connections. A successful plan does not guarantee fields exist on every object or that you have permission to list them.

## Small agent comparison

Two independent agents using the same model each had a budget of six calls to investigate the ten objects in the sample shop. Both were asked to identify the broken Service, show the exact mismatch and fix, list all Deployment consumers of `shop-settings`, and give the path to a preview Deployment with a stable-only fix. Each question earned one point for a correct answer supported by the tool output.

| Tool | Correct | Calls | Returned tokens | Tool time |
| --- | ---: | ---: | ---: | ---: |
| kubectl | 3/3 | 6 | 208 | 782 ms |
| Cyphernetes MCP | 3/3 | 5 | 646 | 1,054 ms |

Both found `checkuot`, named `checkout` and `catalog` as consumers, and traced `store → catalog → catalog-preview`. The kubectl agent selected narrow output columns and spent one call on an invalid invocation. The MCP agent asked twice for full graphs. Its first process startup and query took 907 ms.

This is one small trial. Time is the sum of local subprocess calls, including startup each time, excluding model thinking and Python setup. Tokens count returned tool text with `o200k_base`, excluding prompts, tool definitions and model output. MCP read manifests and kubectl queried a local replay of those same objects. Neither reproduces live cluster latency. The run shows a tradeoff between fewer requests and larger responses.

### Repeat the experiment

From the repository root, start a disposable local fixture. The replay only serves these objects and supports GET by kind or name. It ignores server-side filters.

```bash
trial=$(mktemp -d)
go build -o "$trial/cyphernetes" ./cmd/cyphernetes
uv run --with pyyaml python examples/benchmark/kube.py "$trial/config" &
replay=$!
```

Wait for the config file, then give each agent one of these interfaces. Allow only the fixture and the assigned tool. The wrapper supplies `kubectl get` and the namespace. MCP takes a tool name and a single argument.

```bash
uv run --with tiktoken python examples/benchmark/call.py "$trial" kubectl services -o json
uv run --with tiktoken python examples/benchmark/call.py "$trial" query 'MATCH (s:Service) RETURN s.metadata.name'
cat "$trial/calls.jsonl"
kill "$replay"
```

The recorded arguments, timing and counts for the original trial are in `examples/benchmark/trial.jsonl`. The examples above illustrate the interface. Each agent chose its own calls in the trial.
