---
sidebar_position: 2
---

# Investigate a route

The checkout Service selects a Pod, yet the route is down. Start a trace from the repository root to see what happens between the Ingress and the Pod.

```bash
cyphernetes trace ingress/shop -n production -f examples/trace/shop.yaml --web
```

Open the printed URL. The [trace](../trace.md) includes incomplete paths, so you can follow the `/offers` arrow to a missing backend. The `/checkout` route has a Service, Pod and EndpointSlice. Follow the warning to the Event.

[<img src="/img/web/trace.png" width="1230" alt="The shop Ingress branches to checkout and a missing Service. The checkout Pod has a probe warning." />](/img/web/trace.png)

## Find the failing step

**Trace checks** shows what the last trace found along each route, including missing resources. **YAML** and **JSON** show the same checks in text form. The trace generates them automatically.

Search for `warning` to see the failures. The filter matches the status, resource name or message.

<img src="/img/web/warnings.png" width="418" alt="Four warnings include Ready=False, the missing Service, zero ready endpoints and an HTTP 503 probe failure" loading="lazy" />

- **/offers** points to `Service/production/missing`. Check the Ingress backend name and whether the Service exists in that namespace.
- **/checkout** selects `checkout-1`. Its EndpointSlice has zero ready endpoints. The Pod’s readiness probe returned HTTP 503.

`ok` means one check passed. `unknown` means the trace lacked evidence, for example because the server could not list Pods.

## Follow a connection

Click the **checkout** Service, or choose `Service/production/checkout` from **Inspect resource**. The details panel shows why the Pod and EndpointSlice connect to this Service. The Pod matches the selector `app=checkout`. The EndpointSlice carries the label `kubernetes.io/service-name=checkout`.

<img src="/img/web/inspect.png" width="811" alt="Checkout Service selected with connected resources, selector evidence and pods chosen beside Expand" loading="lazy" />

| Action | How |
| --- | --- |
| Preview a path | Hover over a resource to highlight its neighbors. Hover over a line to see the endpoints and any matching evidence. |
| Keep a resource selected | Click it or focus it and press **Enter** or **Space**. Click a connection in the details panel to inspect the neighbor. |
| Move around | Drag the background to pan. Use **−** and **+** to zoom. Colors distinguish resource kinds. On large maps, use the inspector for labels. |
| Return to the full map | Click **Fit view**, close the details panel, click the background or press **Esc** while focused on the map. |
| Give the map more room | Click **Hide results** at the top right. Click **Show results** or run another query to reopen the pane. On narrow screens, results appear below the map. |

## Inspect the readiness probe

1. With the checkout Service selected, choose **pods** in **Choose related kind** and click **Expand**. This runs one new read, adds its connections to the map and appends the statement to the editor. **Results** now shows the Service and Pod from that read.
2. On the **YAML** tab, search for `readiness`. The Pod checks `/ready` on port `8080`. That is the endpoint to investigate for the 503.
3. Switch to **JSON** to see the same data in another format. With a tab focused, **←** and **→** switch tabs.

<img src="/img/web/probe.png" width="418" alt="A YAML search for readiness reveals the checkout container's HTTP probe path and port" loading="lazy" />

Search filters keys and values while preserving the path to each match. **Hide managed fields** hides `metadata.managedFields` by default when metadata is present. Clear the search and move off the map to see all the returned fields. Highlighting a path narrows matching resource rows. Trace checks, scalar-only results and `OPTIONAL MATCH` rows keep their full structure.

**Expand** looks for related resources in the selected resource’s namespace. Choose **All namespaces** to follow references across namespaces. You cannot expand a resource from an explicit `IN` context. Expansion stops automatic refresh and switches to read-only mode.

## Restore the trace

**Run query** replaces the trace checks with the query results. The generated query follows complete paths, so the missing Service can disappear from the map.

Opening a [saved query](./runbooks.md) clears the map and checks. Click **Trace ingress/shop** to rerun the checks in the selected namespace and replace the editor and map.
