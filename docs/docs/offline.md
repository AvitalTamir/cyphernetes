---
sidebar_position: 5
---

# Offline queries and snapshots

The [playground](/playground) runs the Go engine in your browser with WebAssembly. Edit the sample resources or paste rendered YAML. Queries and manifests stay in the browser.

## Investigate the sample shop

From the repository root, find Services referenced by an Ingress that select no Pods.

```bash
cyphernetes query -f docs/static/playground/shop.yaml --graph '
  MATCH (i:Ingress)->(s:Service)
  WHERE NOT (s)->(:Pod)
  RETURN i.metadata.name, s.metadata.name, s.spec.selector'
```

The `checkout` Service selects `app=checkuot`. The Pod has `app=checkout`. [Fix the selector](/playground#checkout) and rerun the query. The result should be empty.

The same manifests contain two other examples.

- [Shared settings](/playground#settings) finds both Deployments that read `shop-settings` through `envFrom`.
- [Preview traffic](/playground#preview) shows how the `catalog` Service selector matches both stable and preview Pod templates. Add `track: stable` to the selector to exclude preview.

## Read rendered YAML or JSON

`cyphernetes query` and `kubectl cypher` accept `-f` or `--file`. Pass a file, a directory tree of `.yaml`, `.yml` and `.json` files, or `-` for stdin. Inputs can contain multiple YAML documents or a Kubernetes List. Render Helm or Kustomize templates first.

```bash
helm template shop ./chart | cyphernetes query -f - 'MATCH (d:Deployment) RETURN d.metadata.name'
kubectl kustomize overlays/prod | kubectl cypher -f - 'MATCH (s:Service) RETURN s.spec.selector'
```

File queries are read-only. They reject `--context` and `IN`. By default they include all namespaces in the input. Use `-n shop` to narrow the query. Namespaced objects with no namespace use `default`.

A Deployment manifest supplies a Pod template. To test whether a Service selector matches the template, query `(s:Service)->(d:Deployment)`. The pattern `(s:Service)->(p:Pod)` needs actual Pod objects in the input.

## Save a snapshot

```bash
cyphernetes snapshot Deployment,Service,Pod,Ingress -n shop > shop.json
cyphernetes query -f shop.json --graph 'MATCH (s:Service)->(p:Pod) RETURN s, p'
```

`snapshot` reads the listed kinds from Kubernetes and prints a JSON List. Use `--context` to choose a cluster, `-n` for a namespace or `-A` for all namespaces. The default namespace is `default`. Objects can change between reads. If any list request fails, the command exits with an error and emits no partial snapshot.

The command rejects Secrets and omits `metadata.managedFields`. Review files before sharing them. Environment variables, annotations and ConfigMap data can still contain credentials.
