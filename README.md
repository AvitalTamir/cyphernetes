[![Go Report Card](https://goreportcard.com/badge/github.com/avitaltamir/cyphernetes)](https://goreportcard.com/report/github.com/avitaltamir/cyphernetes)
[![Go Reference](https://pkg.go.dev/badge/github.com/avitaltamir/cyphernetes.svg)](https://pkg.go.dev/github.com/avitaltamir/cyphernetes)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](https://opensource.org/licenses/MIT)
[![Artifact Hub](https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/cyphernetes-operator)](https://artifacthub.io/packages/search?repo=cyphernetes-operator)
<br /><br /><br /><br />
![logo_sticker_style_small](https://github.com/user-attachments/assets/3c04d2b0-b2de-4997-bb93-dd9295e4de1d)
<br /><br /><br /><br />
<img width="1440" alt="Cyphernetes Web UI" src="https://github.com/user-attachments/assets/ccbfc41f-ba52-4a65-8f88-f8991c74b90c" />
<br /><br /><br /><br />

# Cyphernetes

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

📚 **Documentation**

See the [CLI reference](docs/docs/cli.md), [query language](docs/docs/language.md), and [v1 roadmap](docs/docs/roadmap.md).

## Open a trace and save a runbook

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Open the printed URL, select the checkout Service and expand its Pods. Search trace findings or switch to the raw YAML and JSON. The web client includes Light, Dark, Forest, Desert, Ocean and Autumn themes. The editor keeps the generated queries. Save them under **Runbooks** or open [checkout.cypher](examples/trace/checkout.cypher) and replay it against the sample. [Web client guide](docs/docs/cli.md#web)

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

## How?

Cyphernetes is a [Cypher](https://neo4j.com/developer/cypher/)-inspired query language for Kubernetes.
A mixture of ASCII-art, SQL and JSONPath, it lets the user express Kubernetes graph operations in a fun and creative way.
Cyphernetes works out-of-the-box with your CRDs, supports multi-cluster queries, and more.

There are multiple ways to run Cyphernetes queries:
1. Using the web client by running `cyphernetes web` from your terminal, then visiting the printed local URL
2. Using the interactive shell by running `cyphernetes shell` in your terminal
3. Running a single query from the command line by running `cyphernetes query "your query"` - great for scripting and CI/CD pipelines
4. Using the `kubectl cypher` plugin (install using Krew or download from latest release)
5. Creating a [Cyphernetes DynamicOperator](https://github.com/avitaltamir/cyphernetes/blob/main/operator/test/e2e/samples/dynamicoperator-ingressactivator.yaml) using the cyphernetes-operator to define powerful Kubernetes workflows on-the-fly
6. Using the Cyphernetes API in your own Go programs.

### Examples
```graphql
// Get the desired and running replicas for all deployments
MATCH (d:Deployment)
RETURN d.spec.replicas AS desiredReplicas, 
       d.status.availableReplicas AS runningReplicas;

{
  "d": [
    {
      "desiredReplicas": 2,
      "name": "coredns",
      "runningReplicas": 2
    }
  ]
}

Query executed in 9.081292ms
```

Cyphernetes' superpower is understanding the relationships between Kubernetes resource kinds.
This feature is expressed using the arrows (`->`) you see in the example queries.
Relationships let us express connected operations in a natural way, and without having to worry about the underlying Kubernetes API:

```graphql
// This is similar to `kubectl expose`
MATCH (d:Deployment {name: "nginx"})
CREATE (d)->(s:Service);

Created services/nginx

Query executed in 30.692208ms
```

## Get Cyphernetes

Using Homebrew:

```bash
brew install cyphernetes
```

Using go:

```bash
go install github.com/avitaltamir/cyphernetes/cmd/cyphernetes@latest
```

Alternatively, grab a binary from the [Releases page](https://github.com/AvitalTamir/cyphernetes/releases).

## Development

The Cyphernetes monorepo is a multi-package project that includes the core Cyphernetes Go package, a CLI, a web client, and an operator.

```
.
├── cmd # The CLI (this is where the cyphernetes binary lives)
│   └── cyphernetes
│       └── ...
├── docs # The cyphernet.es website
│   └── ...
├── operator # The operator
│   └── ...
├── pkg
│   └── core # The core Cyphernetes package (parser and engine behind the language features)
│   └── provider # An interface for different backend implementations
│       └── apiserver # A client for the Kubernetes API server
├── web # The web client
│   └── src
│       └── ...
```

### Prerequisites

* Go (Latest)
* Make (for running make commands)
* NodeJS (Latest, for building the web client)
* pnpm (9+, for building the web client)

### Getting Started

To get started with development:

Clone the repository:

```bash
git clone https://github.com/avitaltamir/cyphernetes.git
```

Navigate to the project directory:

```bash
cd cyphernetes
```

### Building the Core Project

Running `make` will build the operator manifests and web client static assets, then build the binary and run the tests.

```bash
make
```

### Building the Web Client

```bash
make web-build
```

### Building the Operator

```bash
make operator-build
```

### Contributing

Contributions are welcome! Please feel free to submit pull requests, open issues, and provide feedback.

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

