---
sidebar_position: 7
---

# Connect an agent with MCP

> Why can the `store` Ingress send traffic to preview? Show me the route and the smallest fix.

In the [sample shop](/playground/shop.yaml), one `query` call returns the route, the Service selector and both Deployment templates’ labels.

**store → catalog → catalog-preview**

The `catalog` Service selects `app: catalog`. Both stable and preview Pods match. Add `track: stable` to the selector to exclude preview.

[Try the fix in the playground](/playground#preview)

## Connect your agent

[Install Cyphernetes](./installation.md), download [shop.yaml](/playground/shop.yaml) and set its absolute path in your MCP client’s configuration.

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

Reconnect the client and ask the question above. The read-only MCP server runs over stdio and loads files once at startup.

For a live cluster, replace `args` with `["mcp", "--context", "staging", "-n", "shop"]`. Use a kubeconfig with limited read access. The server blocks writes, context switches and Secret reads. Other resources can contain sensitive values. Cluster-scoped reads follow Kubernetes permissions.

## Agent comparison

Two agents queried the same 8,000-object sample. Each found the Service with no Pods and all three neighbors of `front-door` in **one tool call**.

| Tool | Request tokens | Response tokens | Total |
| --- | ---: | ---: | ---: |
| Cyphernetes MCP | 46 | 53 | **99** |
| kubectl + jq | 200 | 33 | 233 |

The MCP agent sent a `WHERE NOT` query and a [kindless match](./language.md#kindless-nodes) together with `query_batch`. Cyphernetes handled the joins. [Recorded calls](https://github.com/AvitalTamir/cyphernetes/blob/main/examples/benchmark/neighbors.jsonl) count tool input and output only.

## Tools

The server includes a query guide for agents at `cyphernetes://guide/queries`.

| Tool | Use it to |
| --- | --- |
| `query` | Return selected fields from one path |
| `query_batch` | Run up to eight independent queries in one call |
| `explain_relationship` | Show the selector or reference behind each connection |
| `describe` | Find fields and relationships for a kind |
| `validate` | Inspect a plan without listing objects |
| `diff` | Compare manifests when started with `-f ./after --base ./before` |
