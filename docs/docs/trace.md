---
sidebar_position: 2
---

# Trace a broken route

Start with the resource you know. A trace follows each Service backend of an Ingress and keeps the part of the path it can verify.

```bash
cyphernetes trace ingress/shop -n production
cyphernetes trace service/checkout -n production
```

Use `--context staging` to select a cluster. A trace looks in one namespace, which defaults to `default`. It reads objects from the Kubernetes API and makes no changes.

## Reproduce a failure offline

Run this from the repository root. It uses a small snapshot with two routes.

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml
```

- **/offers** names the Service `missing`. There is no such Service in the snapshot. Check the backend name and namespace before debugging Pod readiness.
- **/checkout** points to the Service `checkout`. Its selector matches the Pod `checkout-1`. The EndpointSlice lists that Pod with `ready: false`, and a Warning event reports that its HTTP readiness probe returned 503. Check the application's readiness endpoint and logs.

A matching label is evidence that the Service selects a Pod. A matching endpoint is a separate observation. Neither guarantees a successful request. Events describe a point in time and can expire. Use them alongside the current readiness state.

## Inspect the evidence

Use `--json` for a report containing `graph`, `findings` and an editable `query`. Each finding names a resource and reports a status.

| Status | Meaning |
| --- | --- |
| `ok` | The trace found evidence for the hop |
| `warning` | An observed condition needs investigation |
| `unknown` | The trace could not verify this part of the route |

A warning is a successful investigation. Use [saved checks](./checks.md) to enforce a rule in CI. If a read fails, look at the reported reason. Missing permissions do not establish that a resource is absent.

For a closer look, run this query with `cyphernetes query -n production --graph` and the same file or cluster.

```graphql
MATCH (s:Service {name: "checkout"})->(e:EndpointSlice)->(p:Pod)
RETURN s.metadata.name, e.endpoints, p.metadata.name, p.status.conditions
```

The first hop uses the EndpointSlice's `kubernetes.io/service-name` label. The second follows Pod target references. The trace links a target to any Pod selected by a Service in the trace, regardless of backend order. An address can have no Pod reference, especially for an externally managed backend.

## Continue in the browser

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Open the printed URL. Click a node to see the fields that connect it to its neighbors. Expand another relationship or edit the generated query, then [save a runbook](./cli.md#save-a-runbook) to repeat the investigation.

## Save the inputs

```bash
cyphernetes snapshot Ingress,Service,EndpointSlice,Pod,core.events -n production > incident.json
cyphernetes trace ingress/shop -n production -f incident.json --json
```

Include all five kinds. A snapshot only contains what was captured. It cannot tell you whether an omitted kind existed in the original cluster. Review Pod specs and event messages before sharing.
