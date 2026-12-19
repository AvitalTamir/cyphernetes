---
sidebar_position: 2
---

# Trace a broken route

Trace an Ingress through its Service backends or start at one Service. The report keeps incomplete paths so you can see where a route breaks.

```bash
cyphernetes trace ingress/shop -n production
cyphernetes trace service/checkout -n production
```

`trace` is read-only and requires one namespace. It uses `default` if you omit `-n`. Use `--context staging` to choose a cluster.

## Reproduce a failure offline

Run this example from the repository root.

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml
```

The snapshot contains two broken routes.

- **/offers** references a Service named `missing`. The snapshot contains no such Service. Check the backend name and namespace.
- **/checkout** points to the `checkout` Service. Its selector matches `checkout-1`, but the EndpointSlice reports `ready: false`. A Warning event records HTTP 503 from the Pod’s readiness probe. Check the readiness endpoint and application logs.

## Inspect the evidence

`--json` returns a `graph`, a list of `findings` and a follow-up `query`. Each finding names a resource and reports a status.

| Status | Meaning |
| --- | --- |
| `ok` | The trace verified this part of the path |
| `warning` | The trace found a problem, such as an unready Pod |
| `unknown` | Evidence is missing or the API read failed |

Check the reason for an `unknown` result. A denied read cannot establish whether a resource exists. Warnings leave the command’s exit code at zero. Use [saved checks](./checks.md) to enforce rules in CI.

Inspect the endpoint and Pod conditions together.

```bash
cyphernetes query -n production -f examples/trace/shop.yaml --graph '
  MATCH (s:Service {name: "checkout"})->(e:EndpointSlice)->(p:Pod)
  RETURN s.metadata.name, e.endpoints, p.metadata.name, p.status.conditions'
```

The first hop matches the EndpointSlice’s `kubernetes.io/service-name` label. The second follows Pod target references. Some endpoints have no Pod reference. The trace links a target only when a Service in the trace also selected that Pod.

## Continue in the browser

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Open the printed URL. The [Trace checks](./web-client/relationships.md#find-the-failing-step) tab shows the `findings` from the report. Expand the checkout Service to inspect its Pods and [save the queries](./web-client/runbooks.md) to run again.

## Save the inputs

```bash
cyphernetes snapshot Ingress,Service,EndpointSlice,Pod,core.events -n production > incident.json
cyphernetes trace ingress/shop -n production -f incident.json --json
```

Capture all five kinds. An omitted resource can look like a missing backend during replay. Events can expire, so capture them while investigating. Review Pod specs and event messages before sharing.
