---
sidebar_position: 7
---

# Read-only MCP server

Give a local assistant a fixed set of manifests to investigate. The server runs on standard input and output. It opens no listening port.

```json
{
  "mcpServers": {
    "shop": {
      "command": "cyphernetes",
      "args": ["mcp", "-f", "/absolute/path/to/after", "--base", "/absolute/path/to/before"]
    }
  }
}
```

Try the two directories under `examples/checks/`. Ask the assistant which route changed and why the stable Deployment disappeared from it. For the three playground investigations, point `-f` at `docs/static/playground/shop.yaml` and omit `--base`.

## Choose the data source

- `cyphernetes mcp -f ./shop.yaml` reads a file or directory once at startup. It includes all namespaces unless you supply `-n`. Restart to pick up file changes.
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

Try this input for `explain_relationship` on the sample shop.

```json
{"query":"MATCH (i:Ingress)->(s:Service)->(d:Deployment) RETURN d.metadata.name"}
```

Check the returned edges. The Ingress names a Service in its backend, and the Service selector matches labels on the Deployment's Pod template. That is evidence of a configuration path. It does not establish endpoint readiness.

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
