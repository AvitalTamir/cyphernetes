---
sidebar_position: 3
---

# Saved queries and history

Use **History** to find a query you ran. Use **Saved queries** to name a query you want to reuse, such as a check for ready checkout Pods after each rollout.

Saving keeps the editor text, including all statements and comments. The graph, results and [trace checks](./relationships.md#find-the-failing-step) are never saved with it.

## Open the checkout example

Start the [web client](./queries.md) from the repository root.

```bash
cyphernetes web -f examples/trace/shop.yaml -n production
```

1. Choose **Saved queries** → **Open .cypher** and select `examples/trace/checkout.cypher`. This replaces the editor text. Nothing runs or gets saved automatically.
2. Check the context and namespace. The first statement lists the Pods that checkout selects. Select the second statement, including its `RETURN` line, to inspect just the EndpointSlice.
3. Press **Shift+Enter**. With no selection, both statements run.

<img src="/img/web/selection.png" width="785" alt="The two statements in checkout.cypher with only the EndpointSlice query selected" />

Switch to **JSON** and search for `ready`. The `checkout-abcd` slice reports `ready: false`. Clear the filter to see which Pod the endpoint targets.

<img src="/img/web/endpoint.png" width="403" alt="Filtered JSON keeps the EndpointSlice name and its ready value of false" loading="lazy" />

Saved queries and `.cypher` files open in **Read only** mode. You can edit the text, but the server rejects writes and `IN` context switches. **New query** clears the editor and restores the session’s original permissions. In a live session this can enable writes again.

## Save or share a query

Separate statements with `;` and add notes using `//` or `/* … */`. Run a `WATCH` statement on its own.

Open **Saved queries**, type `Checkout readiness` in **Query name** and click **Save**. Reuse the same name to **Update** the browser copy.

<img src="/img/web/runbooks.png" width="360" alt="Saved query named Checkout readiness with controls to update, delete, open and download queries" loading="lazy" />

- Click a saved name to replace the editor text. Check the namespace and click **Run query** to read from the current data source.
- **Download .cypher** writes the current editor text to a file you can share. Review it for sensitive values first.
- The trash icon removes the browser copy immediately. Downloaded files are unaffected.

To inspect the same Kubernetes objects offline, save a [snapshot](../offline.md) separately.

## Find a previous query

Open **History** with **⌘+K** on macOS or **Ctrl+K** on Windows and Linux. Search for a name or keyword, move with **↑** and **↓**, then press **Enter** or click a result. **Esc** closes the list.

<img src="/img/web/history.png" width="680" alt="Query history filtered to two entries mentioning checkout, with keyboard controls for loading one" loading="lazy" />

**History** automatically keeps the last 1,000 distinct submissions, newest first. It records the whole editor even when you run a selection. Running a saved query skips history. Loading a history entry replaces the editor and restores the session’s original permissions.

History and saved queries belong to this browser and server address, including the port. Check the context before running a query, since the same address can serve a different cluster.
