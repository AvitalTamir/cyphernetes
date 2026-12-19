---
sidebar_position: 1
sidebar_label: Start and run queries
slug: /web-client
---

# Use the web client

Run queries in your browser, follow connections on a map and [save queries](./runbooks.md) to run again. The client ships with the [CLI](../installation.md). To try a query without installing anything, use the [playground](/playground).

## Run your first query

From the repository root, start with the checkout example.

```bash
cyphernetes web -f examples/trace/shop.yaml -n production
```

1. Open the address printed in the terminal. Check that the header says **offline**, **production** and **Read only**.
2. Click **Try a Service to Pod query** below the empty editor. This fills in a query that keeps Services even if they have no matching Pods.
3. Click **Run query** or press **Shift+Enter**. Under **Relationships**, the arrow shows that Service `checkout` selects Pod `checkout-1`. **Results** shows the names returned by the query.

[<img src="/img/web/overview.png" width="1100" alt="Checkout Service linked to checkout-1 below the query, with the two names in YAML on the right" />](/img/web/overview.png)

The selector matches. Is the Pod ready? [Open the checkout trace](./relationships.md) to check the endpoint and the Pod’s last warning.

## Choose a data source

The server listens on `127.0.0.1`. It tries port 8080 and the next nine ports if needed. Use `--port 0` for a free port. Stop it with **Ctrl+C** in the terminal.

| Start with | Command | Behavior |
| --- | --- | --- |
| Manifests or a snapshot | `cyphernetes web -f ./manifests` | Read-only. Loads a file, directory or `-` for stdin once. Restart after edits. |
| A live cluster | `cyphernetes web --context staging -n shop --dry-run` | Uses your Kubernetes credentials. You can toggle dry run in the header. |
| A route | `cyphernetes trace service/checkout -n production --web` | Read-only. Starts with a Service or Ingress in one namespace. Add `-f` to trace offline. |

### Namespace and permissions

Click the namespace beside the context, then type to filter the list. Choose a namespace or **All namespaces**. This sets the default and stops automatic refresh. The previous results stay on screen until you run again.

An explicit `namespace` in a query overrides the picker. Generated trace and expansion queries can contain one. Check the text before running it, or click **Trace ingress/shop** to rebuild the trace for the selected namespace.

<img src="/img/web/namespace.png" width="552" alt="Namespace menu with the production namespace selected and All namespaces available" loading="lazy" />

Live sessions default to `default`. Use `-n` for one namespace or `-A` for all. File sessions start with all namespaces unless you pass `-n`. You cannot combine `-f` and `--context`. A trace needs one namespace.

**Live sessions can change resources.** Start with `--dry-run` to preview writes. Check for **Dry run on** before you run a write. Click that button to turn it off or back on. Use one tab for writes. Tabs on the same server share the namespace and dry-run settings. Changes in another tab can leave this header out of date.

<img src="/img/web/dry-run.png" width="461" alt="The local Colima context in namespace shop with Dry run on" loading="lazy" />

File sessions, traces and queries opened from [Saved queries](./runbooks.md) reject writes and `IN` context switches. You can still edit the query in **Read only** mode.

## Write and run queries

Type `MATCH (p:Pod) RETURN p.` to see Pod fields. The editor previews the selected completion at the cursor. Live clusters supply fields from OpenAPI. Offline sessions suggest fields found in the loaded objects.

<img src="/img/web/suggestions.png" width="465" alt="The editor previews metadata after p. and lists apiVersion, kind, metadata, spec and status." loading="lazy" />

- Press **Tab** to accept the preview or **Esc** to dismiss it. Click an option or use **↑** and **↓** followed by **Enter**. Choosing `spec` continues with its fields, including `containers[*]`.
- Select part of the text and press **Shift+Enter** to run just that selection. With no selection, **Run query** runs the entire editor.
- Separate [statements](../language.md) with `;`. The client runs them in order and combines the graphs and results. Give each statement distinct variable names to keep the output separate.
- Check the status above the editor for the query count and elapsed time. On error, execution stops and **Results** shows the error. Earlier writes are not rolled back.

### Explain a query

Prefix a read with `EXPLAIN` to see the plan, including the join rules, without listing objects.

```graphql
EXPLAIN MATCH (s:Service)->(p:Pod) RETURN p.metadata.name
```

### Refresh a live query

On a live cluster, enter a read-only query. If the editor contains several statements, select just one.

```graphql
MATCH (p:Pod) RETURN p.metadata.name, p.status.phase
```

**Run query** runs once. To keep the map and results up to date, open the **2s** menu beside it. Choose **2 seconds**, **5 seconds**, **10 seconds**, **30 seconds** or **1 minute**. The query runs immediately, then waits that long after each response.

<img src="/img/web/watch.png" width="784" alt="The auto-refresh menu beside Run query offers five intervals from 2 seconds to 1 minute" loading="lazy" />

Choose a different interval to change the delay. Click **Stop refreshing** to keep the last result. Editing or loading a query, expanding a resource, changing namespaces or hitting an error also stops polling.

Polling can miss changes between reads. File sessions (`-f`) load data once. To follow edits to a file, use [`--watch` in the CLI](../cli.md#watch-a-query).

## Change the theme

Click the theme name at the top right. Choose Light, Dark, Forest, Desert, Ocean or Autumn. The browser remembers your choice for this address and port.

<img src="/img/web/themes.png" width="210" alt="All six theme swatches with Forest selected" loading="lazy" />
