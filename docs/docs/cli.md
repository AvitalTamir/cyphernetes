---
sidebar_position: 4
---

# CLI

> Note: Dry Run mode is available for all CLI commands.

  The `-d, --dry-run` flag can be used with any CLI command to enable dry run mode.
  When dry run mode is enabled, Cyphernetes will print the actions it would take without actually performing them.

  ```bash
  cyphernetes --dry-run query 'CREATE (d:Deployment {name: "nginx"})'
  cyphernetes --dry-run shell
  cyphernetes --dry-run web
  ```

> Note: Selecting a Kubernetes context.

  By default Cyphernetes uses your kubeconfig's current context. The global
  `--context` flag lets you target a different context per invocation, just like
  `kubectl --context`. It works with every command (`query`, `shell`, `web`,
  `operator`) and respects the `KUBECONFIG` environment variable.

  ```bash
  cyphernetes --context staging query 'MATCH (p:Pod) RETURN p.metadata.name'
  cyphernetes --context staging shell
  ```

  **Which context is used** — Cyphernetes picks the first that applies:

  1. The context named by `--context`, read from your kubeconfig. Setting this
     flag always uses the kubeconfig, even when running inside a Pod.
  2. In-cluster config, when running inside a Pod and `--context` is not set.
  3. The kubeconfig's `current-context`, when neither of the above applies.

  Cyphernetes reads your kubeconfig from `$KUBECONFIG` if that variable is set,
  and otherwise from `~/.kube/config` — the same as `kubectl`.

  This is independent of the in-query `IN` multi-context syntax
  (e.g. `IN prod, staging MATCH (p:Pod) RETURN p.metadata.name`); an explicit
  `IN` clause overrides `--context` for that query.

## Startup and discovery

Live commands first ask Kubernetes which resource kinds and API versions are available. Starting the shell or web client, listing Pods and following a built-in relationship such as Service → Pod make no OpenAPI requests. Custom rules in `~/.cyphernetes/relationships.yaml` are available immediately.

- Field completion loads the OpenAPI v3 document for the selected kind’s group and version.
- For a typed relationship without a built-in or user-defined rule, Cyphernetes inspects the two endpoint groups for reference fields. Explicit rules take precedence over inferred fields.
- A pattern that omits a resource kind can have a match in any group. Kindless expansion, relationship creation and the shell’s full rule commands can load all groups.

Successful schema reads are cached in memory by provider and API version. The cache stores field paths, with no resource data or on-disk files. A fresh process discovers the cluster again. Restart a long-lived client after a CRD schema change.

### Measure startup

Build a binary from each revision and run `python3 examples/benchmark/startup.py /path/to/before /path/to/after` from the repository root on a POSIX system. The benchmark starts a loopback API and uses an isolated kubeconfig. It checks query results and waits for the first interactive prompt.

| Case | Previous median | Lazy median | OpenAPI requests | All requests |
| --- | ---: | ---: | ---: | ---: |
| Pod lookup | 131 ms | 53 ms | 26 → 0 | 55 → 28 |
| Service → Pod | 156 ms | 63 ms | 26 → 0 | 57 → 29 |
| First shell prompt | 130 ms | 46 ms | 26 → 0 | 80 → 27 |

These are medians of five fresh processes per case on one machine. The fixture advertises 25 API versions, serves minimal schemas and adds 5 ms per request. Real times depend on discovery support, cluster size and latency.

## Explain a query

```bash
cyphernetes query -f docs/static/playground/shop.yaml \
  'EXPLAIN MATCH (s:Service)->(d:Deployment) RETURN d.metadata.name'
```

The plan shows exactly which fields connect the two kinds. Use `--graph` on the query without `EXPLAIN` to inspect matched resources and evidence. The interactive shell also accepts `EXPLAIN`.

## Watch a query

```bash
cyphernetes query -n production --interval 5s --graph '
  WATCH MATCH (s:Service {name: "checkout"})
  OPTIONAL MATCH (s)->(p:Pod)
  RETURN s.metadata.name, p.metadata.name, p.status.conditions'
```

The CLI prints one JSON line immediately and another whenever the result changes. It polls every two seconds by default. A change that begins and ends between polls can be missed. Use Ctrl+C to stop. The kubectl plugin accepts the same query and flags.

With `-f PATH`, each poll reads the file or directory again. Use a file path for repeated reads. Watching stdin, mutations or context switches is rejected. Use the default JSON format for a watch.

## Trace an Ingress or Service

Run `cyphernetes trace ingress/shop -n production` or start at `service/checkout`. Use `--json` for findings, the graph and a follow-up query. Use `-f PATH` to read saved objects. See [Trace a broken route](./trace.md).

## Compare manifests and enforce rules

Use `cyphernetes diff BEFORE AFTER [--json]` for resource and relationship changes. Run `cyphernetes check PATH [--rules DIR] [--base BEFORE]` to fail a build on unexpected paths. See [checks and GitHub Actions](./checks.md).

## Connect an MCP client

`cyphernetes mcp` serves read-only tools over stdio. Use `-f PATH` for local files or select a live namespace with `-n`. See [MCP setup and limits](./mcp.md).

## Running one query

```bash
cyphernetes query --graph -n production 'MATCH (s:Service)->(p:Pod) RETURN s.metadata.name, p.metadata.name'
```

By default, `query` prints just the projected data. Add `--graph` to return a JSON object with `Data` and `Graph`. Each edge has a `From`, `To` and `Type`. Resource keys include kind, namespace and name, for example `Pod/production/web-1`. Cluster-scoped objects omit namespace. Queries using `IN` prefix keys with the context name. To tell same-named rows apart in the data panel, return `metadata.namespace` too.

Use `--format yaml` for YAML (lowercase keys) or `--raw-output` to turn off terminal highlighting. Piped JSON has no colors. A successful write without a return clause prints `{}`. A comments-only query produces no output. Invalid queries and execution errors go to stderr with a nonzero exit code. These options also work with `kubectl cypher`.

See [offline queries and snapshots](./offline.md) for `query --file` and `snapshot`.

## Shell

Cyphernetes comes with a shell that lets you interactively query the Kubernetes API using Cyphernetes.

To start the shell, run:

```bash
cyphernetes shell
```

The shell supports syntax highlighting, autocompletion, and history.
Use tab to autocomplete keywords, labels, and jsonPaths.

By default the shell works in multiline mode, which means your query will be executed when you type a semicolon (`;`).
You can toggle multiline mode by typing `\m` in the shell.

At any time, you can type `exit` to exit the shell, or `help` to get a list of available commands.

Available shell commands:

* `help` - Display help and documentation.
* `exit` - Exit the shell.
* `\n <namespace>|all` - Set the namespace context for the shell to either `<namespace>` or all namespaces.
* `\m` - Toggle multiline mode (execute query on ';').
* `\v` - Toggle Vi keybindings.
* `\g` - Toggle graph mode (print graph as ASCII art).
* `\gl` - Toggle graph layout (Left to Right or Top to Bottom).
* `\d` - Print debug information.
* `\q` - Toggle printing query execution time.
* `\r` - Toggle raw output (disable colorized JSON).
* `\cc` - Clear the cache.
* `\pc` - Print the cache.
* `\lm` - List available macros.
* `:macro_name [args]` - Execute a macro.

### Graphs

The shell renders edges locally as ASCII. Resource names stay on your machine.
To toggle printing the graph, use the `\g` command.
To change the graph layout, use the `\gl` command.

### Macros

Cyphernetes comes with a set of default macros that can be used to query the Kubernetes API.

There are many built-in macros for performing common tasks such as listing pods, services, deployments, etc. as well as for performing common tasks such as exposing a deployment as a service.

You can list available macros by running `\lm` in the shell.

You can use a macro by running `:<macro-name>` in the shell:

```graphql
> :getpo

{
  "pods": [
    {
      "Age": "2024-08-06T21:29:05Z",
      "IP": "10.244.0.5",
      "Name": "nginx-bf5d5cf98-m69mz",
      "Node": "kind-control-plane",
      "Status": "Running"
    }
  ]
}

Macro executed in 14.971875ms
```

User macros are defined in the `~/.cyphernetes/macros` file.
Macros are defined using the following syntax:

```
:macro <name> [<args>] [// description]
MATCH (p:Pods) RETURN p.metadata.name;

// Multi-line queries are supported
:macro my-macro // Return all pod names
MATCH (p:Pods)
RETURN p.metadata.name;
```

----

## Query

The `query` command lets you run a single Cyphernetes query from the command line.
Available flags:

* `-r, --raw-output` - Disable colorized JSON output.

```bash
cyphernetes query 'MATCH (d:Deployment {name: "nginx"}) RETURN d'
```

## Web

Open the local URL printed by one of these commands. The server listens on `127.0.0.1` and tries port 8080 first. Pass `--port 0` for an available port. Stop it with Ctrl+C.

```bash
cyphernetes web --context staging -n shop
cyphernetes web -f examples/trace/shop.yaml
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Plain `web` uses your Kubernetes credentials and can make changes. Use `--dry-run` to preview writes. File and trace sessions are read-only. Files are read once when the server starts. Select a namespace in the editor header or use `-n` at startup.

### Investigate a path

1. Run the third command from the repository root. The graph and findings include incomplete paths such as the missing Service referenced by `/offers`. The editor contains a query for the complete paths.
2. Choose `Service/production/checkout` under **Inspect resource** or click it in the graph. Inspect the selector and EndpointSlice label. Choose `pods` and click **Expand**. This runs one new read, keeps the original graph and appends the statement to the editor.
3. Edit a statement, select it and press Shift+Enter. With no selection, **Run query** runs all statements. Click **Trace ingress/shop** to restore the original investigation.

Prefix a single query with `EXPLAIN` to inspect its plan. Use `WATCH` to repeat a read every two seconds after the last request finishes. Editing the query, switching namespaces, an error or **Stop watching** ends polling. Use live data to see changes.

### Reading the graph

The left pane shows the query and its resource map. Use the arrow keys in **Inspect resource**, or focus a resource and press Enter to inspect it. Use the zoom controls to follow a branch and **Fit view** to see the entire graph again. The right pane lets you search trace findings or inspect the underlying YAML and JSON. **Hide results** gives the graph more space.

Select the theme name in the top bar for a preview of **Light**, **Dark**, **Forest**, **Desert**, **Ocean** and **Autumn**. The choice applies to the entire client and is saved for this browser address. Fonts and interface assets ship with the binary.

### Save a runbook

Open **Runbooks**, enter a name and select **Save**. The text stays in this browser for the current server address and port. **Download .cypher** saves the text for version control. Include `//` comments, separate statements with semicolons and use distinct variables to keep results easy to read.

Try **Open .cypher** with `examples/trace/checkout.cypher`. Review the queries, context and namespace before running them. Loading a runbook fills the editor and puts it in read-only mode for execution. You can still edit the text. The server rejects writes and context switches on replay. **New query** clears the editor and returns to the session's original mode.

Runbooks contain queries and notes. Save the [snapshot](./offline.md) separately if you need to reproduce the same results. Review both files before sharing.

## Custom Relationships

Cyphernetes allows defining custom relationships between Kubernetes resources in a `~/.cyphernetes/relationships.yaml` file. This is useful when working with custom resources or when you want to define relationships that aren't built into Cyphernetes.

Example relationships.yaml:

```yaml
relationships:
  - kindA: applications.argoproj.io
    kindB: services
    relationship: ARGOAPP_SYNC_SERVICE
    matchCriteria:
      - fieldA: "$.spec.source.targetRevision"
        fieldB: "$.metadata.labels.targetRevision"
        comparisonType: ExactMatch
      - fieldA: "$.spec.project"
        fieldB: "$.metadata.labels.project" 
        comparisonType: ExactMatch

  - kindA: pods
    kindB: deployments
    relationship: DEPLOYMENT_OWN_POD
    matchCriteria:
      - fieldA: "$.metadata.name"
        fieldB: "$.metadata.name"
        comparisonType: StringContains
```

The relationships.yaml file supports the following fields:

- `kindA`, `kindB`: The Kubernetes resource kinds to relate (use plural form, e.g. "deployments" not "Deployment")
- `relationship`: A unique identifier for this relationship type (conventionally UPPERCASE)
- `matchCriteria`: Alternative ways to establish a relationship. The first matching criterion wins
  - `fieldA`: JSONPath to field in kindA resource
  - `fieldB`: JSONPath to field in kindB resource  
  - `comparisonType`: One of:
    - `ExactMatch`: Values must match exactly
    - `ContainsAll`: All key-value pairs in fieldB must exist in fieldA
    - `StringContains`: The value in fieldA contains the value in fieldB as a substring
  - `defaultProps`: Optional default values to use when creating resources
    - `fieldA`: JSONPath to field in kindA
    - `fieldB`: JSONPath to field in kindB  
    - `default`: Default value if field is not specified

Custom relationships are loaded on startup and can be used just like built-in relationships in queries:

```graphql
MATCH (d:Deployment)->(p:Pod)
RETURN d.metadata.name, p.metadata.name
```
