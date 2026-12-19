---
sidebar_position: 4
---

# CLI

## Query

### Running one query

Find the Pods selected by each Service in `production`.

```bash
cyphernetes query --graph -n production 'MATCH (s:Service)->(p:Pod) RETURN s.metadata.name, p.metadata.name'
```

By default, `query` prints the fields in `RETURN` as JSON. Add `--graph` to get both `Data` and `Graph`. Follow `Graph.Edges` to pair each Service with its Pods. A Service that selects several Pods can appear just once in `Data`.

Each edge includes `From`, `To`, `Type` and the matching evidence. Resource keys include the kind, namespace and name, such as `Pod/production/web-1`. Cluster-scoped resources omit the namespace. Multi-context queries prefix each key with its context. To distinguish same-named objects in `Data`, return `metadata.namespace` too.

- `--format yaml` prints YAML with lowercase graph keys.
- `-r` or `--raw-output` disables JSON highlighting. Piped JSON is already uncolored.
- A successful write without `RETURN` prints `{}`. A comments-only query prints nothing. Errors go to stderr and produce a nonzero exit code.

The `kubectl cypher` plugin accepts the same query and flags. To use local manifests, see [offline queries and snapshots](./offline.md).

### Choose a cluster

```bash
cyphernetes --context staging query -n shop 'MATCH (p:Pod) RETURN p.metadata.name'
cyphernetes --context staging shell
```

`--context` selects a context from `$KUBECONFIG` or `~/.kube/config`. Without it, live queries try in-cluster credentials first, then the current kubeconfig context. An `IN` clause names the contexts for that query, overriding `--context`.

Live `query` defaults to the `default` namespace. Use `-n NAME` for one namespace or `-A` for all namespaces.

### Preview a write

```bash
cyphernetes --dry-run query -n shop 'MATCH (d:Deployment {name: "catalog"}) SET d.spec.replicas = 3'
```

`--dry-run` sends `CREATE`, `SET` and `DELETE` requests to the Kubernetes API for validation without persisting changes. You still need permission to perform the write. You can also start `shell` or `web` with `--dry-run`.

## Explain a query

```bash
cyphernetes query -f docs/static/playground/shop.yaml \
  'EXPLAIN MATCH (s:Service)->(d:Deployment) RETURN d.metadata.name'
```

`EXPLAIN` shows the plan without listing resources. Here the Deployment's Pod template labels must contain every entry in the Service selector. To see which objects match, remove `EXPLAIN` and pass `--graph`. The shell also accepts `EXPLAIN`.

## Watch a query

```bash
cyphernetes query -n production --interval 5s --graph '
  WATCH MATCH (s:Service {name: "checkout"})
  OPTIONAL MATCH (s)->(p:Pod)
  RETURN s.metadata.name, p.metadata.name, p.status.conditions'
```

`WATCH` prints the first result as one JSON line, then prints only changes. It waits two seconds between reads by default. Changes between polls can go unnoticed. Press Ctrl+C to stop.

Use `-f PATH` to reread a file or directory on each poll. `WATCH` requires JSON and a read-only query. It rejects stdin and `IN`.

## Trace an Ingress or Service

[Trace a broken route](./trace.md) with `cyphernetes trace ingress/shop -n production`. Use `--json` for findings, the graph and a follow-up query.

## Compare manifests and enforce rules

`cyphernetes diff BEFORE AFTER` lists resource and relationship changes. `cyphernetes check PATH` tests saved queries against manifests. See [checks and GitHub Actions](./checks.md).

## Connect an MCP client

`cyphernetes mcp` serves [read-only tools](./mcp.md) over standard input and output. Use `-f PATH` for local files or `-n NAME` for a live namespace.

## Shell

Run `cyphernetes shell` with a configured kubeconfig context. Press Tab to complete keywords, resource kinds and field paths. End each query with a semicolon in multiline mode, the default. Shell commands run immediately.

| Command | Action |
| --- | --- |
| `\n shop` or `\n all` | Switch to the `shop` namespace or all namespaces |
| `\m` | Toggle multiline mode |
| `\v` | Toggle Vi keybindings |
| `\dr` | Toggle dry-run mode |
| `\q` | Toggle query timing |
| `\r` | Toggle raw JSON |
| `\d` | Toggle debug output |
| `\rr` | List relationship rules |
| `\rl SERVICE_EXPOSE_POD` | Show one rule |
| `help` | Show shell help |
| `exit` or Ctrl+D | Exit |

### Graphs

Use `\g` to toggle local ASCII graphs. Use `\gl` to switch between horizontal and vertical layouts.

### Macros

Run `\lm` to list macros. Type `:getpo` to list Pods. To define your own macro, add a name, any arguments and a query to `~/.cyphernetes/macros`.

```text
:backends service
MATCH (s:Service {name: "$service"})->(p:Pod)
RETURN p.metadata.name;
```

Restart the shell and run `:backends checkout` to list the Pods selected by the `checkout` Service.

## Web

Open the URL printed by one of these commands. The server listens on `127.0.0.1` and tries port 8080 first. Pass `--port 0` to let the system choose a free port. Stop the server with Ctrl+C.

```bash
cyphernetes web --context staging -n shop
cyphernetes web -f examples/trace/shop.yaml
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Live `web` sessions use your Kubernetes credentials and can make changes. File and trace sessions are read-only. The server loads files once at startup. Choose a namespace in the header or with `-n`.

### Investigate a path

1. Run the third command from the repository root. The trace shows a missing Service on `/offers`. The editor contains a query for complete paths.
2. Choose `Service/production/checkout` under **Inspect resource** or click it on the map. Compare the Service selector and EndpointSlice label. Select `pods` and click **Expand** to run a new query, add its results to the map and append it to the editor.
3. Select one statement and press Shift+Enter to run it. With no selection, **Run query** runs all statements. **Trace ingress/shop** restores the original investigation.

Use `EXPLAIN` to inspect the plan or `WATCH` to repeat a single read every two seconds. Editing the query, changing namespaces, an error or **Stop watching** ends polling.

### Reading the graph

Focus a resource and press Enter to inspect it. Use **Fit view** to see the full graph. Search findings or inspect YAML and JSON in the results pane. **Hide results** gives the graph more space.

Choose **Light**, **Dark**, **Forest**, **Desert**, **Ocean** or **Autumn** in the top bar. The browser remembers the theme for this server address and port. Fonts and interface assets ship with the binary.

### Save a runbook

Separate statements with semicolons and add notes with `//`. Open **Runbooks**, enter a name and choose **Save** to store the text in this browser for the current server address and port. **Download .cypher** saves a portable copy.

Try **Open .cypher** with `examples/trace/checkout.cypher`. Loading the file fills the editor without running it. Review the queries, context and namespace before execution. You can edit the text, but the server rejects writes and context switches on replay. **New query** clears the editor and restores the session’s original mode.

A runbook saves queries and notes. Save a [snapshot](./offline.md) separately to reproduce the results. Review both files before sharing.

## Custom Relationships

If your ConfigMaps carry a `service` label naming a Service, add this rule to `~/.cyphernetes/relationships.yaml`.

```yaml
relationships:
  - kindA: configmaps
    kindB: services
    relationship: CONFIGMAP_FOR_SERVICE
    matchCriteria:
      - fieldA: "$.metadata.labels.service"
        fieldB: "$.metadata.name"
        comparisonType: ExactMatch
```

Restart the shell and run this query to find ConfigMaps labeled with the name of a Service in the same namespace.

```graphql
MATCH (c:ConfigMap)->(s:Service)
RETURN c.metadata.name, s.metadata.name
```

Use plural resource names for `kindA` and `kindB` and give each relationship a unique name. Each entry in `matchCriteria` compares two JSONPaths. The first matching criterion wins.

| Comparison | Match |
| --- | --- |
| `ExactMatch` | A value from `fieldA` equals `fieldB` |
| `ContainsAll` | The map in `fieldA` contains every entry of the nonempty map in `fieldB` |
| `StringContains` | The text in `fieldA` contains `fieldB` as a substring |

For `CREATE`, a criterion can include `defaultProps`, a list of `fieldA` and `fieldB` paths with a `default` value.

## Startup and discovery

Live commands ask Kubernetes which kinds and API versions are available. The first shell prompt, the web client startup, a Pod lookup and a built-in relationship such as Service → Pod require no OpenAPI requests.

- Field completion loads the OpenAPI v3 document for the selected API group and version.
- If a typed pair has no built-in or user-defined rule, Cyphernetes checks both endpoint groups for reference fields.
- Omitting a kind, creating a relationship or listing shell rules can load all groups.

Each provider caches field paths in memory by API group and version. The cache contains no resource data and ends with the process. Restart long-lived clients after a CRD schema change.

### Measure startup

Build binaries before and after the discovery change. From the repository root on a POSIX system, run `python3 examples/benchmark/startup.py /path/to/before /path/to/after`. It uses a local test API and an isolated kubeconfig, checks query results and waits for the first interactive prompt.

| Case | Before | On demand | OpenAPI requests | All requests |
| --- | ---: | ---: | ---: | ---: |
| Pod lookup | 131 ms | 53 ms | 26 → 0 | 55 → 28 |
| Service → Pod | 156 ms | 63 ms | 26 → 0 | 57 → 29 |
| First shell prompt | 130 ms | 46 ms | 26 → 0 | 80 → 27 |

The times are medians of five fresh processes per case on one machine. The fixture advertises 25 API versions, serves minimal schemas and adds 5 ms per request. Cluster size, API latency and discovery support affect live results.
