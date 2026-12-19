[![Go Report Card](https://goreportcard.com/badge/github.com/avitaltamir/cyphernetes)](https://goreportcard.com/report/github.com/avitaltamir/cyphernetes)
[![Go Reference](https://pkg.go.dev/badge/github.com/avitaltamir/cyphernetes.svg)](https://pkg.go.dev/github.com/avitaltamir/cyphernetes)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)
[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/cyphernetes-operator)](https://artifacthub.io/packages/search?repo=cyphernetes-operator)

# Cyphernetes

Cyphernetes is a graph query language for Kubernetes. Use it from your terminal, browser or an AI agent to follow the selectors and references that connect resources. Query a live cluster, a snapshot or rendered manifests.

[Open the playground](https://cyphernet.es/playground) · [Connect an agent](docs/docs/mcp.md) · [Install](docs/docs/installation.md)

## Ask an agent to trace a route

> Which Ingress can route traffic to the preview Deployment? Show the evidence for each hop.

An agent can use the [read-only MCP server](docs/docs/mcp.md) to answer from [ten sample objects](docs/static/playground/shop.yaml). The Ingress names the `catalog` Service. Its selector matches Pod templates for **both** stable and preview.

![The explain_relationship tool follows store to catalog and catalog-preview, then shows the selector and backend fields](docs/static/img/preview.gif)

[Run the query in your browser](https://cyphernet.es/playground#preview), add `track: stable` to the selector and check that the preview path disappears.

An agent can also ask which Services select no Pods and what connects to a particular Service in one `query_batch` call. In an [8,000-object trial](docs/docs/mcp.md#agent-comparison), both agents answered both questions correctly in one call. Cyphernetes used 99 tokens for the request and response, compared with 233 for `kubectl` and `jq`.

To build from source and open a sample trace, run these commands from the repository root.

```bash
go build -o ./cyphernetes ./cmd/cyphernetes
./cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

## Investigate a broken route

Why is checkout down? Start at the Ingress and follow each backend to its Service, EndpointSlices and Pods.

```bash
cyphernetes trace ingress/shop -n production
```

[Try the same investigation offline](docs/docs/trace.md) by appending `-f examples/trace/shop.yaml`. One path stops at a missing Service. The other leads to an unready endpoint and a Pod whose readiness probe returned HTTP 503.

To see which Deployments the Service selector matches, query the Pod templates.

```bash
cyphernetes query -n production --graph '
  MATCH (i:Ingress)->(s:Service)->(d:Deployment)
  RETURN i.metadata.name, s.metadata.name, d.metadata.name'
```

The JSON result includes the data and the connections between resources. This shows the configured relationships. To check which Pods are actually serving traffic, inspect endpoint readiness too.

Find Services that select no Pods across namespaces:

```bash
cyphernetes query -A '
  MATCH (s:Service) WHERE NOT (s)->(:Pod)
  RETURN s.metadata.namespace, s.metadata.name'
```

A Service without a selector can appear here by design. Both queries only read resources. Use `--dry-run` to preview writes.

See the [CLI reference](docs/docs/cli.md) and [query language](docs/docs/language.md).

## Open a trace and save a runbook

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Open the printed URL, select the checkout Service and expand its Pods. Search trace findings or switch to the raw YAML and JSON. The web client includes Light, Dark, Forest, Desert, Ocean and Autumn themes. The editor keeps the generated queries. Save them under **Runbooks** or open [checkout.cypher](examples/trace/checkout.cypher) and replay it against the sample. [Web client guide](https://cyphernet.es/docs/web-client) · [Inspect the route](https://cyphernet.es/docs/web-client/relationships) · [Runbooks and history](https://cyphernet.es/docs/web-client/runbooks)

![A trace in the Ocean theme showing the missing Service and the failed checkout readiness probe](docs/static/img/web/trace.png)

## Keep an eye on missing backends

```bash
cyphernetes query -n production --graph '
  WATCH MATCH (s:Service {name: "checkout"})
  OPTIONAL MATCH (s)->(p:Pod)
  RETURN s.metadata.name, p.metadata.name, p.status.conditions'
```

Checkout stays in the output even if its last Pod disappears. The CLI prints the initial result and each change as JSON lines. See [watch and explain](docs/docs/cli.md#watch-a-query) and [bounded paths](docs/docs/language.md#follow-indirect-relationships).

## Startup and discovery

The shell, web client and query command start without downloading the cluster's OpenAPI schemas. Built-in paths such as Service → Pod work with resource discovery alone. Field completion and inferred relationships load the API groups they need and reuse them in memory. See [how discovery works and how to benchmark startup](docs/docs/cli.md#startup-and-discovery).

## Try it without a cluster

Open the [playground](https://cyphernet.es/playground) or use the sample shop from this repository.

```bash
cyphernetes query -f docs/static/playground/shop.yaml --graph '
  MATCH (i:Ingress)->(s:Service) WHERE NOT (s)->(:Pod)
  RETURN i.metadata.name, s.metadata.name, s.spec.selector'
```

The checkout Service has a typo in its selector. Edit the manifest, run the same query again and see what changed. For your own data, pipe rendered YAML into `query -f -` or save a Kubernetes List with `cyphernetes snapshot Deployment,Service,Pod -n shop > shop.json`. See [offline queries and snapshots](docs/docs/offline.md) for the full walkthrough.

## Catch routing changes in CI

The example below changes a Service selector from stable to preview. Run it from the repository root.

```bash
cd examples/checks
cyphernetes diff before after
cyphernetes check before
cyphernetes check after --base before
```

The last command fails because the Ingress gained a path to the preview Deployment and lost its path to the stable one. Save your own queries under `.cyphernetes/` and run `cyphernetes check ./manifests` on rendered YAML. See [checks and GitHub Actions](docs/docs/checks.md).

## Investigate with an MCP client

Start a read-only server over stdio with `cyphernetes mcp -f ./manifests` or use `cyphernetes mcp --context staging -n shop` for a live namespace. The client can inspect schemas, validate queries and explain which fields connect two resources. Add `--base ./before` in file mode to compare graphs. See [MCP setup, limits and a measured kubectl comparison](docs/docs/mcp.md).

## Other ways to use Cyphernetes

- Use `cyphernetes shell` for interactive [queries and macros](docs/docs/cli.md).
- Run `cyphernetes query` or the `kubectl cypher` plugin in scripts.
- Build controllers with the [operator](docs/docs/operator.md) or embed the engine in [Go](docs/docs/integration.md).

## Install

```bash
brew install cyphernetes
```

[Other installation methods](docs/docs/installation.md) include Go, prebuilt binaries and building from source.

## Development

Use Go 1.24 or later. The CLI includes a built copy of the web client.

```bash
go build -o ./cyphernetes ./cmd/cyphernetes
go test ./pkg/core ./pkg/provider/... ./pkg/trace ./internal/...
```

- The parser and query engine live in [pkg/core](pkg/core). The [providers](pkg/provider) supply data from Kubernetes or manifests.
- Use Node.js and pnpm 9 to rebuild the [web client](web) with `make web-build`.
- See the [website instructions](docs/README.md) for the playground and demos.
- The [operator](operator) has its own Go module. Build it with `make -C operator build`.

## License

Cyphernetes is open-sourced under the Apache 2.0 license. See the [LICENSE](LICENSE) file for details.

## Acknowledgments

* Thanks to [Neo4j](https://neo4j.com/) for the inspiration behind the query language.
* Thanks [anthonybrice](https://github.com/anthonybrice) and [chenrui333](https://github.com/chenrui333) for getting us into Homebrew.

## Authors

* _Initial work_ - [Avital Tamir](https://github.com/avitaltamir)
* _Project maintainer_ - [Naor Peled](https://github.com/naorpeled)
* _Enhancements, Bug fixes and Improvements:_
  * [James Kim](https://github.com/jameskim0987)
  * [Vinicius Artur](https://github.com/viniciusartur)
  * [Noé Tarbouriech](https://github.com/noetarbouriech)
  * [Michael Darin](https://github.com/mdarin)
  * [Anand Francis Joseph](https://github.com/anandf)

