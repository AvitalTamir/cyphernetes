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
| `query_batch` | `queries` | Results from 1–8 independent reads in input order |
| `describe` | `kind` | Schema fields and relationship rules. Files use observed fields |
| `validate` | `query` | Query plan with resource kinds, filters, joins and projections. No object listing |
| `explain_relationship` | `query` | Graph of matching objects with the reference or selector behind each connection |
| `diff` | none | Changes between the two startup inputs. Available only with `-f` and `--base` |

The client cannot supply filesystem paths to a tool. Responses larger than 256 KiB return an error. Select specific fields and add a limit. Validation checks syntax, variables, kinds and connections. A successful plan does not guarantee fields exist on every object or that you have permission to list them.

## Ask several questions in one call

Use `query_batch` when you can write each query before seeing any answers. Try these two questions against the sample shop.

```json
{
  "queries": [
    "MATCH (s:Service) WHERE NOT (s)->(:Pod) RETURN s.metadata.name AS name",
    "MATCH (s:Service {name:\"catalog\"})->(x) RETURN x.kind, x.metadata.name AS name"
  ]
}
```

The first result names `checkout`, the Service that selects no Pods. The second lists the five direct neighbors of `catalog` — two Pods, two Deployments and the `store` Ingress. Omitting the kind of `x` asks Cyphernetes to check every related kind it knows about. On a live cluster this can trigger [full schema discovery](./cli.md#startup-and-discovery).

A batch runs up to eight reads in order. Identical Kubernetes list requests share one response within that call. The next call reads fresh data. A batch stops at the first error and identifies the failed query by number. The 256 KiB limit applies to the whole response.

## Agent comparison

### Which questions take fewer tokens?

We ran these questions separately on 8,000 objects using hand-written commands. Each command took one tool call. The counts include the request and response.

| Question | Cyphernetes MCP | kubectl (jq for joins) |
| --- | ---: | ---: |
| What is the selector of `front-door`? | 41 | **26** |
| Which Services select no Pods? | **33** | 66 |
| What connects directly to `front-door`? | **64** | 141 |

A known field is a good fit for `kubectl get svc front-door -n shop -o jsonpath='{.spec.selector}'`. The other questions require comparing objects. Cyphernetes expresses those comparisons with `WHERE NOT` and a [kindless node](./language.md#kindless-nodes).

### Can an agent answer both graph questions in one call?

Two agents queried the same fixture. Each got examples of its tool’s syntax and two questions.

1. Which Services select no Pods?
2. Which Ingresses, Pods and Deployments connect directly to Service `front-door`?

**Both agents answered both questions correctly in one tool call.** The MCP agent paired [`WHERE NOT` and a kindless match](#ask-several-questions-in-one-call) in `query_batch`. The kubectl agent fetched four resource types together and joined them in `jq`.

| Tool | Calls | Request tokens | Response tokens | Total |
| --- | ---: | ---: | ---: | ---: |
| Cyphernetes MCP | 1 | 46 | 53 | 99 |
| kubectl + jq | 1 | 200 | 33 | 233 |

The difference came from writing the joins. The `jq` filter had to compare selectors against both Pod labels and Deployment templates, then check Ingress backends. Its output was shorter.

One tool call can make several API requests. On replay, MCP made five resource reads and nine discovery requests, including four for OpenAPI. Kubectl made four resource reads and five discovery requests.

### Investigate four routing questions

In an earlier trial, three pairs of agents checked a known selector, a preview route, a Service without Pods and a shared ConfigMap. Both tools scored **12 out of 12** across fixtures of 240, 960 and 2,400 objects.

| Across the three fixtures | Tool calls | Tool tokens | Resource reads on replay | Discovery requests |
| --- | ---: | ---: | ---: | ---: |
| MCP, individual queries | 15 | 1,526 | 36 | 75 |
| kubectl + jq | 8 | 3,074 | 27 | 15 |
| MCP, batched replay | 6 | 1,517 | 21 | 30 |

At the time, MCP accepted one query per call. The agents asked each question separately. Kubectl could combine lists in one call. To measure the effect of batching, we replayed the same four independent reads together on each fixture and kept every follow-up separate. The returned data matched the original queries. The last row measures that replay, with no new agent decisions. The wrapper started a new MCP process per call and reused kubectl’s discovery cache per fixture. A persistent MCP session can reuse discovery too.

### What the numbers cover

Each size used one pair of agents on a synthetic API with shuffled resource names. Both could use `jq`. We checked answers against the fixture and counted tool names, arguments and returned text. Prompts, tool definitions, reasoning and final answers are excluded. These trials don’t measure total cost or live cluster speed.

A full graph can also cost more to read. On our original ten-object sample the MCP agent requested two graphs and received 646 tokens against kubectl’s 208. Use `query` for specific fields and `explain_relationship` for evidence.

[See the prompts, recorded calls, discovery counts and replay instructions](https://github.com/AvitalTamir/cyphernetes/tree/main/examples/benchmark).
