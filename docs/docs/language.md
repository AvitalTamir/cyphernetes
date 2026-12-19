---
sidebar_position: 3
---

# Language

`MATCH` finds Kubernetes resources that fit a pattern. `RETURN` selects the fields to display. Try this query in the [playground](/playground) or run it from the repository root.

```bash
cyphernetes query -f docs/static/playground/shop.yaml \
  'MATCH (s:Service {name: "catalog"})->(p:Pod) RETURN p.metadata.name'
```

The `catalog` Service selects two Pods, `catalog-1` and `catalog-preview-1`.

## Node patterns

In `(p:Pod)`, `p` is a variable and `Pod` is its resource kind. Variable names are case-sensitive. Kinds accept singular names, plurals and short names, so `Pod`, `pods` and `po` refer to the same kind.

An arrow connects two nodes. Reusing a variable ties two patterns to the same resource. Here the Pod and the Ingress must both connect to the `catalog` Service.

```graphql
MATCH (s:Service)->(p:Pod), (s:Service {name: "catalog"})->(i:Ingress)
RETURN i.metadata.name, s.metadata.name, p.metadata.name
```

Put all selectors for a variable together. A selector on any occurrence applies to the whole pattern. Conflicting kinds or selectors stop the query before any changes are made.

## Reading resources from the graph

Select fields with JSONPaths. Use `AS` to give a field a shorter name.

```graphql
// The first container in each preview Pod
MATCH (p:Pod {track: "preview"})
RETURN p.spec.containers[0].image AS image
```

The CLI returns an array per selected variable and adds the resource name to each projected object.

```json
{
  "p": [
    {
      "image": "nginx:alpine",
      "name": "catalog-preview-1"
    }
  ]
}
```

Use `RETURN p` for the whole resource. Separate multiple fields with commas. The parser accepts both `//` line comments and `/* … */` block comments.

## Context

A live `cyphernetes query` uses the `default` namespace unless you pass `-n NAME` or `-A`. Set `--context NAME` to select a kubeconfig context. [File queries](./offline.md) read all namespaces in the input by default.

### Overriding the default namespace

Set `namespace` on a node to override the query's namespace for that node. This example reads two independent sets of Deployments.

```graphql
MATCH (a:Deployment {namespace: "staging"}), (b:Deployment {namespace: "production"})
RETURN a.spec.replicas, b.spec.replicas
```

For a path within one namespace, use `-n` so every node has the same scope.

### Querying multiple clusters

Use `IN` with kubeconfig context names to run a live query once per context.

```graphql
IN staging, production
MATCH (d:Deployment {name: "coredns", namespace: "kube-system"})
RETURN d.spec.replicas
```

The result keys are `staging_d` and `production_d`. File queries, the playground, MCP, `EXPLAIN`, `--watch` and automatic refresh in the web client reject `IN`.

## Advanced pattern matching

### Match by name and labels

Use `name` and `namespace` (or `metadata.name` and `metadata.namespace`) to select a resource by identity. Other properties match labels. Use string values. Combine a namespace with either a name or labels.

```graphql
MATCH (p:Pod {app: "catalog", track: "preview", namespace: "shop"})
RETURN p.metadata.labels
```

To check both a name and a label, put one condition in `WHERE`.

```graphql
MATCH (p:Pod {name: "catalog-1"})
WHERE p.metadata.labels.track = "stable"
RETURN p.metadata.labels
```

### Match by any field

Use `WHERE` to compare a field with a value. Combine conditions with `AND`.

```graphql
MATCH (p:Pod)
WHERE p.metadata.name =~ "^catalog" AND p.spec.containers[0].image CONTAINS "nginx"
RETURN p.metadata.name, p.spec.containers[0].image AS image
```

| Operator | Test |
| --- | --- |
| `=`, `!=` | Equality or inequality |
| `<`, `<=`, `>`, `>=` | Numeric comparison |
| `=~` | Regular expression match |
| `CONTAINS` | Substring match |

### Escaping dots in JSONPaths

Escape literal dots in label and annotation keys with a backslash. In the [trace snapshot](./trace.md), the key `kubernetes.io/service-name` identifies the Service for an EndpointSlice.

```graphql
MATCH (e:EndpointSlice)
WHERE e.metadata.labels.kubernetes\.io/service-name = "checkout"
RETURN e.endpoints
```

### Matching multiple nodes

A comma separates patterns. With no shared variable, each pattern matches independently. The arrays here can have different lengths.

```graphql
MATCH (d:Deployment), (s:Service)
RETURN d.metadata.name, s.spec.selector
```

## Relationships

Both `->` and `<-` look for a relationship between the two kinds. The relationship rule determines which fields to compare. A match describes a connection in the data. For a traffic path, check endpoint readiness separately.

### Basic relationship match

```graphql
MATCH (d:Deployment {name: "catalog"})->(s:Service)
RETURN d.spec.template.metadata.labels, s.spec.selector
```

A Service matches a Deployment when its nonempty selector matches labels on the Deployment's Pod template in the same namespace. In the shop, `app: catalog` matches both the stable and preview templates.

Other rules follow references. For example, a ReplicaSet's `metadata.ownerReferences` identifies its Deployment. When both UIDs are available, they must match. For references that specify a namespace, such as a webhook's Service reference, Cyphernetes uses the referenced namespace.

### Relationships with multiple nodes

Chain arrows to require every hop. This query finds the path from the `store` Ingress to `catalog-preview` through the `catalog` Service.

```graphql
MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "preview"
RETURN i.metadata.name, s.spec.selector, d.metadata.name
```

To find a missing connection, use `WHERE NOT` with a previously bound variable and an anonymous target. In the shop, `checkout` selects no Pods.

```graphql
MATCH (s:Service)
WHERE NOT (s)->(:Pod)
RETURN s.spec.selector
```

### Kindless nodes

Omit the kind to search across related kinds. In the shop, this finds the `catalog` Service and the `shop-settings` ConfigMap.

```graphql
MATCH (d:Deployment {name: "catalog"})->(x)
RETURN x.kind, x.metadata.name
```

Kindless matches can trigger [full schema discovery](./cli.md#startup-and-discovery). In a simple `MATCH … RETURN` like this one, the query fetches the named Deployment once and reuses it across related kinds. The next query or watch poll fetches fresh objects. Each kindless node must connect to a typed node. Two adjacent kindless nodes and pattern filters in a kindless query are unsupported.

### Anonymous nodes

Omit a variable when you only need a node to complete a path. Here `:Service` limits the intermediate kind, even though the result only includes Ingresses and Pods.

```graphql
MATCH (i:Ingress)->(:Service)->(p:Pod)
RETURN i.metadata.name, p.metadata.name
```

Use `()` for an anonymous node of any related kind, as in `(d:Deployment)->()->(p:Pod)`. This can match via a Service as well as via a ReplicaSet. Specify `(:ReplicaSet)` when you need an ownership path.

## Keep incomplete paths with OPTIONAL MATCH

A regular Service-to-Pod match drops `checkout` because its selector has a typo. Start with all Services and make the Pod match optional to keep it.

```graphql
MATCH (s:Service)
OPTIONAL MATCH (s)->(p:Pod)
RETURN s.metadata.name, p.metadata.name
ORDER BY s.metadata.name
```

The result arrays align by row. The `catalog` Service appears once for each matching Pod. The row for `checkout` has a `null` Pod. Sorting and pagination operate on these rows. Missing objects add no nodes or edges to the graph.

An optional clause matches its entire pattern. Use separate clauses to keep intermediate hops when a later one is missing.

```graphql
MATCH (i:Ingress)
OPTIONAL MATCH (i)->(s:Service)
OPTIONAL MATCH (s)->(p:Pod)
RETURN i.metadata.name, s.metadata.name, p.metadata.name
```

Start each optional path with a previously bound variable and give each new node a kind. Apply `WHERE` to the initial `MATCH`. Optional paths are read-only.

## Follow indirect relationships

Use a bounded path when you know the endpoints. This query finds Deployments one to three hops from the `store` Ingress. Add `--graph` to the CLI command to see intermediate resources and the evidence for each hop.

```graphql
MATCH (i:Ingress {name: "store"})-[*1..3]->(d:Deployment)
RETURN i.metadata.name, d.metadata.name
```

Use `[*2]` for exactly two hops. Bounds are inclusive and range from one to five. A path cannot visit the same resource twice. Traversal uses registered rules and skips the catch-all Namespace relationship. The engine may need to list intermediate kinds.

Each bounded query can examine up to 50,000 candidate edges. If the search exceeds that limit, the query fails. Narrow the endpoints or reduce the hop count. Without `ORDER BY` or aggregates, `LIMIT` stops the search as soon as the requested page is full.

Use one bounded relationship between two typed nodes in a read-only query. To specify the intermediate kinds or use `OPTIONAL MATCH`, write each hop explicitly.

## Explain and watch

Prefix a read query with `EXPLAIN` to see the kinds, selectors, relationships, filters and return fields without listing objects.

```graphql
EXPLAIN MATCH (s:Service)->(p:Pod) RETURN p.metadata.name
```

To follow changes, keep the original `MATCH` query and use [`--watch` in the CLI](./cli.md#watch-a-query) or [auto-refresh in the web client](./web-client/queries.md#refresh-a-live-query).

## Mutating the graph

The following examples require a writable cluster connection. Check the matching objects with `RETURN` first. Use `cyphernetes query --dry-run` to ask the API server to validate writes without saving them.

### Creating resources

`CREATE` accepts a JSON object. Use `metadata.name` to choose the resource name.

### Creating a standalone resource

```graphql
CREATE (c:ConfigMap {
  "apiVersion": "v1",
  "kind": "ConfigMap",
  "metadata": {"name": "shop-settings"},
  "data": {"CURRENCY": "USD"}
})
```

### Creating resources by relationship

Bind the existing resource in `MATCH` and give the new node a kind. This rule names the new Service after the Deployment, copies the Pod template labels into the Service selector and sets port 80.

```graphql
MATCH (d:Deployment {name: "catalog"})
CREATE (d)->(s:Service)
```

### Patching resources

Use `SET` after `MATCH` to update fields on each matched resource. Separate assignments with commas.

```graphql
MATCH (d:Deployment {name: "catalog"})
SET d.spec.replicas = 4
RETURN d.spec.replicas
```

### Patch by relationship

The variable on the left of the assignment determines which object changes. This updates each matching Service, including any shared by multiple Deployments.

```graphql
MATCH (d:Deployment {name: "catalog"})->(s:Service)
SET s.spec.ports[0].port = 8080
```

### Deleting resources

`DELETE` removes every resource bound to the listed variables.

```graphql
MATCH (c:ConfigMap {name: "shop-settings"})
DELETE c
```

### Delete by relationship

This removes the matching Services and Ingresses, leaving the Deployment in place. Check for other users of those Services and Ingresses before running it.

```graphql
MATCH (d:Deployment {name: "catalog"})->(s:Service)->(i:Ingress)
DELETE s, i
```

## Aggregations

Use `COUNT` to count resources or `SUM` to total a field. Read the values under `aggregate`. In the shop, two Pods match one Service, so `podCount` is 2 and `serviceCount` is 1.

```graphql
MATCH (s:Service)->(p:Pod)
RETURN COUNT{p} AS podCount, COUNT{s} AS serviceCount
```

For Deployments with explicit replica counts, sum the desired replicas.

```graphql
MATCH (d:Deployment)
RETURN SUM{d.spec.replicas} AS desiredReplicas
```

For Pods with one container each, sum the requests at index `[0]`. Using `containers[*]` with `SUM` here produces lists of values instead of scalar totals.

```graphql
MATCH (p:Pod)
RETURN SUM{p.spec.containers[0].resources.requests.cpu} AS totalCPU,
       SUM{p.spec.containers[0].resources.requests.memory} AS totalMemory
```

## Result ordering and pagination

### Ordering results with ORDER BY

Sort by a field or its `AS` alias. The default direction is ascending. Use additional fields to break ties.

```graphql
MATCH (p:Pod)
RETURN p.metadata.namespace AS ns, p.metadata.name AS pod
ORDER BY ns ASC, pod DESC
```

### Limiting results with LIMIT

`LIMIT 1` keeps the first result after sorting. `LIMIT 0` returns an empty page.

```graphql
MATCH (d:Deployment)
RETURN d.metadata.name
ORDER BY d.metadata.name
LIMIT 1
```

### Skipping results with SKIP and OFFSET

`SKIP 10` and `OFFSET 10` both discard the first ten results. Either clause can come before or after `LIMIT`.

### Combining ORDER BY, LIMIT, and SKIP

This returns the second page of a list sorted by Deployment name, with two results per page.

```graphql
MATCH (d:Deployment)
RETURN d.metadata.name AS deployment
ORDER BY deployment
SKIP 2
LIMIT 2
```

### Relationship pattern ordering

Ordering and pagination apply to matching paths. If one Service selects two Pods, the two paths count separately. In an ordinary `MATCH` each variable's data lists a shared resource once. Use `--graph` to see which resources belong together, including intermediate nodes omitted from `RETURN`.

```graphql
MATCH (s:Service)->(p:Pod)
RETURN s.metadata.name AS service, p.metadata.name AS pod
ORDER BY pod DESC
LIMIT 1
```

## Temporal expressions

Compare timestamp fields with `datetime()` for the current time or `datetime("2025-01-01T00:00:00Z")` for a specific RFC 3339 timestamp. Add or subtract an ISO 8601 duration. This finds Pods created in the last 24 hours in a cluster or snapshot that includes creation timestamps.

```graphql
MATCH (p:Pod)
WHERE p.metadata.creationTimestamp > datetime() - duration("PT24H")
RETURN p.metadata.name, p.metadata.creationTimestamp
```
