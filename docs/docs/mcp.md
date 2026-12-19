---
sidebar_position: 7
---

# Connect an agent with MCP

The read-only Model Context Protocol (MCP) server runs over standard input and output. Start with local files to investigate a route without a cluster or kubeconfig.

## Connect the sample shop

[Install Cyphernetes](./installation.md) and save [shop.yaml](/playground/shop.yaml) locally. In the repository, the same file is at `docs/static/playground/shop.yaml`.

In your client's MCP configuration, use the absolute path to your copy of the file. If the client can't find `cyphernetes`, set `command` to the full binary path.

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

The query finds **store → catalog → catalog-preview** in the `shop` namespace.

| Hop | Evidence |
| --- | --- |
| Ingress `store` → Service `catalog` | `Ingress.spec.rules[].http.paths[].backend.service.name matches Service.metadata.name (catalog)` |
| Service `catalog` → Deployment `catalog-preview` | `Deployment.spec.template.metadata.labels contains Service.spec.selector map[app:catalog]` |

The Ingress maps `shop.example.com/catalog` to the `catalog` Service. Its selector matches both Pod templates because both carry `app: catalog`. To establish whether traffic reached preview, check live endpoints and request logs.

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
- `cyphernetes mcp --context staging -n shop` reads through the Kubernetes API. Without flags, the server uses in-cluster credentials when available, otherwise the current context. The namespace defaults to `default`. Use `-A` to opt into all namespaces.

Use a dedicated kubeconfig with limited read permissions. A namespace restricts namespaced objects. Cluster-scoped resources remain available if your credentials allow it.

The server rejects writes, context switches, namespace overrides outside the selected namespace and reads of Secret objects. Review snapshots before sharing them. ConfigMaps, Pod specs, annotations and custom resources can still contain credentials.

## Tools

| Tool | Input | Output |
| --- | --- | --- |
| `query` | `query` | Projected fields from a single read-only query |
| `describe` | `kind` | Schema fields and relationship rules. Files use observed fields |
| `validate` | `query` | Query plan with resource kinds, filters, joins and projections. No object listing |
| `explain_relationship` | `query` | Graph of matching objects with the reference or selector behind each connection |
| `diff` | none | Changes between the two startup inputs. Available only with `-f` and `--base` |

The client cannot supply filesystem paths to a tool. Responses larger than 256 KiB return an error. Select specific fields and add a limit. Validation checks syntax, variables, kinds and connections. A successful plan does not guarantee fields exist on every object or that you have permission to list them.

## Agent comparison

We asked six agents to investigate the same four questions in pairs. One agent in each pair used Cyphernetes MCP. The other used `kubectl get`. Both could use `jq`. Each pair queried the same local Kubernetes API fixture.

- What does the `front-door` Service select?
- Which Ingress route reaches a preview Deployment? Give the host, path and selector fix.
- Which Ingress points to a Service that selects no Pods? Correct the typo.
- Which Deployment mounts `shared-settings`, and which Service and Ingress reach it?

**Both tools answered all 12 questions correctly.** Across the three fixtures, the MCP agents exchanged 1,526 tokens with their tools and the kubectl agents exchanged 3,074. MCP took more calls, 15 versus 8.

| Objects | Tool | Calls | Request tokens | Response tokens |
| ---: | --- | ---: | ---: | ---: |
| 240 | Cyphernetes | 7 | 251 | 418 |
| 240 | kubectl | 4 | 436 | 707 |
| 960 | Cyphernetes | 4 | 124 | 291 |
| 960 | kubectl | 2 | 421 | 860 |
| 2,400 | Cyphernetes | 4 | 134 | 308 |
| 2,400 | kubectl | 2 | 342 | 308 |

The largest fixture shows where the difference came from. Both agents received 308 tokens. The kubectl agent combined several resource lists and wrote the selector comparisons in `jq`. The MCP agent could express the joins as paths.

```graphql
MATCH (i:Ingress)->(s:Service)->(d:Deployment)->(c:ConfigMap {name: "shared-settings"})
RETURN i.metadata.name, s.spec.selector, d.spec.template.spec.volumes, c.metadata.name
```

For a known Service selector, `kubectl get service front-door -n shop -o jsonpath='{.spec.selector}'` is enough. In our earlier ten-object trial, kubectl returned 208 tokens against MCP’s 646. The MCP agent requested two full graphs. Use `query` for specific fields and `explain_relationship` when you need evidence for each hop.

### What the numbers cover

One pair per size, with the same model and a nine-call limit per agent. We checked the answers against the generated fixtures and replayed all 23 calls, including one failed filter. Counts cover tool names, arguments and returned text. They exclude prompts, tool definitions, reasoning and final answers. These are synthetic cases with one match per question. Total agent cost and live cluster performance remain unmeasured.

[See the prompts, recorded calls and replay instructions](https://github.com/AvitalTamir/cyphernetes/tree/main/examples/benchmark).
