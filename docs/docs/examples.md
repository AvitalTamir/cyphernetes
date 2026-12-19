---
sidebar_position: 6
---

# Examples

Run the first two queries in the [playground](/playground). For the operational examples, use a live context or a [snapshot](./offline.md) with the relevant resource kinds and status fields.

## Basic patterns

### Node patterns

Which image does the preview Pod run? Select the Pod by label and return the first container's image.

```graphql
MATCH (p:Pod {track: "preview"})
RETURN p.spec.containers[0].name AS container,
       p.spec.containers[0].image AS image
```

The shop returns `catalog-preview-1`, container `app`, image `nginx:alpine`. Use `RETURN p.spec.containers` to inspect every container.

### Resource relationships

Which Ingresses could route to workloads that use `shop-settings`? Follow references from the ConfigMap to Deployments, then follow matching Service selectors back to Ingresses.

```graphql
MATCH (c:ConfigMap {name: "shop-settings"})->(d:Deployment)->(s:Service)->(i:Ingress)
RETURN d.metadata.name, s.spec.selector, i.metadata.name
```

Only `catalog` has a complete path to `store`. The `checkout` Deployment also references the ConfigMap, but its Service selector has a typo. Remove the last two hops to see both consumers.

## Resource management

### Pod management

Find Pods where the first container in `status.containerStatuses` has restarted more than five times. Inspect all statuses to see which container is failing.

```graphql
MATCH (p:Pod)
WHERE p.status.containerStatuses[0].restartCount > 5
RETURN p.metadata.namespace, p.status.containerStatuses
```

To check a rollout, list Pods created in the past hour with their current phase and readiness conditions.

```graphql
MATCH (p:Pod {app: "catalog"})
WHERE p.metadata.creationTimestamp > datetime() - duration("PT1H")
RETURN p.metadata.creationTimestamp, p.status.phase, p.status.conditions
ORDER BY p.metadata.creationTimestamp DESC
```

### Deployment management

Compare desired and available replicas side by side. A missing status field appears as `null`.

```graphql
MATCH (d:Deployment)
RETURN d.metadata.name AS deployment, d.spec.replicas AS desired, d.status.availableReplicas AS available
ORDER BY deployment
```

Follow owner references through ReplicaSets to see Pods managed by one Deployment. A broad Service selector can also include Pods from other Deployments.

```graphql
MATCH (d:Deployment {name: "catalog"})->(:ReplicaSet)->(p:Pod)
RETURN p.metadata.name, p.status.phase
```

For scaling and patching, see [mutating the graph](./language.md#mutating-the-graph).

### Cluster maintenance

Find ConfigMaps with no matching Pod reference. A scaled-down workload may still need its ConfigMap. Check Pod templates before removing anything.

```graphql
MATCH (c:ConfigMap)
WHERE NOT (c)->(:Pod)
RETURN c.metadata.namespace, c.metadata.name
```

Find claims with no matching PersistentVolume and a phase other than `Bound`. Include both kinds in the snapshot so a missing volume is meaningful.

```graphql
MATCH (pvc:PersistentVolumeClaim)
WHERE NOT (pvc)->(:PersistentVolume)
AND pvc.status.phase != "Bound"
RETURN pvc.metadata.namespace, pvc.status.phase
```

### Service and endpoint analysis

A Service can have an EndpointSlice even when none of its endpoints are ready. Try the [trace snapshot](./trace.md) from the repository root.

```bash
cyphernetes query -f examples/trace/shop.yaml --graph '
  MATCH (s:Service {name: "checkout"})->(e:EndpointSlice)->(p:Pod)
  RETURN e.endpoints, p.status.phase, p.status.conditions'
```

The `checkout-1` Pod is `Running`, but its `Ready` condition is `False` and the endpoint has `ready: false`. Use `cyphernetes trace service/checkout -n production -f examples/trace/shop.yaml` to read the associated probe warning.

To find Services with no EndpointSlice at all, run a separate query.

```graphql
MATCH (s:Service)
WHERE NOT (s)->(:EndpointSlice)
RETURN s.metadata.namespace, s.metadata.name, s.spec.type
```
