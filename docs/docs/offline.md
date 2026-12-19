---
sidebar_position: 5
---

# Offline queries and snapshots

Open the [playground](/playground) to try queries without a kubeconfig. The page runs the Go engine in a browser worker using WebAssembly. You can edit the sample resources or paste rendered YAML. Queries and manifests stay in the browser.

## Investigate the sample shop

From the repository root, find the Ingress backends with no matching Pods:

```bash
cyphernetes query -f docs/static/playground/shop.yaml --graph '
  MATCH (i:Ingress)->(s:Service)
  WHERE NOT (s)->(:Pod)
  RETURN i.metadata.name, s.metadata.name, s.spec.selector'
```

The checkout Service selects `app=checkuot`. The Pod has `app=checkout`. Fix the spelling in the playground and run the query again. The result should be empty.

Trace a shared setting back to both consumers:

```graphql
MATCH (c:ConfigMap {name: "shop-settings"})->(d:Deployment)
RETURN c.metadata.name, d.metadata.name
```

The catalog Service selects every workload with `app=catalog`. Check whether the Ingress can also select a preview workload:

```graphql
MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "preview"
RETURN i.metadata.name, s.metadata.name, d.metadata.name
```

Add `track: stable` to the catalog Service selector and rerun the query. These paths describe configuration. The presence of a path alone cannot prove that traffic flows.

## Read rendered YAML or JSON

Both `cyphernetes query` and `kubectl cypher` accept `-f` or `--file`. Use a single file, a directory tree of manifests, or `-` for stdin. Render Helm or Kustomize templates first.

```bash
helm template shop ./chart | cyphernetes query -f - 'MATCH (d:Deployment) RETURN d.metadata.name'
kubectl kustomize overlays/prod | kubectl cypher -f - 'MATCH (s:Service) RETURN s.spec.selector'
```

Local queries read all namespaces in the input by default. Use `-n shop` to narrow the query. Namespaced objects without a namespace use `default`. You can query a Kubernetes List or a multi-document YAML stream. Local queries reject `--context`, `IN`, `CREATE`, `SET` and `DELETE`.

Offline queries only see the objects provided. A Deployment manifest contains a Pod template. It does not create Pod objects in an offline query. To check a Service against a rendered Deployment, use `(s:Service)->(d:Deployment)`. Include Pods in a snapshot to check `(s:Service)->(p:Pod)`.

## Save a snapshot

```bash
cyphernetes snapshot Deployment,Service,Pod,Ingress -n shop > shop.json
cyphernetes query -f shop.json --graph 'MATCH (s:Service)->(p:Pod) RETURN s, p'
```

`snapshot` reads the listed kinds using your current Kubernetes credentials and emits a JSON List. It defaults to the default namespace. Use `--context`, `-n` or `-A` to change the scope. The reads happen in sequence, so objects may change during capture. If any list request fails, the command exits with an error and emits no partial snapshot.

The command refuses Secrets and omits `metadata.managedFields`. Other fields, including environment variables, annotations and ConfigMap data, can still contain credentials. Review the file before sharing it.
