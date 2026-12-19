---
sidebar_position: 3
---

# Runbooks and history

Use **History** to find a query you ran. Use **Runbooks** to keep several steps together with notes or share them as a `.cypher` file.

## Replay the checkout example

Start the [web client](./queries.md) from the repository root.

```bash
cyphernetes web -f examples/trace/shop.yaml -n production
```

1. Choose **Runbooks** → **Open .cypher** and open `examples/trace/checkout.cypher`. This loads the text into the editor. It does not run the queries or save a browser copy.
2. Check the context and namespace. The first statement checks which Pods the Service selects. Select the second statement, including its `RETURN` line, to check just the EndpointSlice.
3. Press **Shift+Enter**. Without a selection, both statements would run.

<img src="/img/web/selection.png" width="785" alt="The two statements in checkout.cypher with only the EndpointSlice query selected" />

Switch to **JSON** and search for `ready`. The `checkout-abcd` slice reports `ready: false`. Clear the filter to see which Pod the endpoint targets.

<img src="/img/web/endpoint.png" width="403" alt="Filtered JSON keeps the EndpointSlice name and its ready value of false" loading="lazy" />

You can edit a loaded runbook. Execution stays read-only, including on a live cluster. The server rejects writes and `IN` context switches. **New query** clears the editor and restores the session’s original permissions. In a plain live session this can enable writes again.

## Save a runbook

Write a query or [expand a resource](./relationships.md#inspect-the-readiness-probe) to add a step. Separate statements with `;` and add notes using `//` or `/* … */`. Select any `WATCH` statement and run it on its own.

Open **Runbooks**, enter a name such as `Checkout readiness`, then click **Save** or press **Enter**. An existing name changes the button to **Update**.

<img src="/img/web/runbooks.png" width="360" alt="Saved Checkout readiness runbook with Update, delete, Open .cypher and Download .cypher controls" loading="lazy" />

- Click a saved name to load its text. Save your current edits first.
- Use **Download .cypher** to keep the current editor text outside the browser. Commit the file to version control if your team needs it.
- The trash icon removes the browser copy immediately. Downloaded files are unaffected.

A runbook contains queries and comments. To reproduce the same results later, save a [snapshot](../offline.md) separately. Review both files for sensitive values before sharing.

## Find a previous query

Open **History** with **⌘+K** on macOS or **Ctrl+K** on Windows and Linux. Search for a name or keyword, move with **↑** and **↓**, then press **Enter** or click a result. **Esc** closes the list.

<img src="/img/web/history.png" width="680" alt="Query history filtered to two entries mentioning checkout, with keyboard controls for loading one" loading="lazy" />

Loading a history entry replaces the editor and exits runbook replay. Check the header before running it. History stores up to 1,000 distinct submissions, newest first. It saves the entire editor even when you ran a selection. Runbook replays skip history.

History, saved runbooks and the theme belong to this browser and server address, including the port. Reusing the address with a different cluster can show the same saved text. If a saved entry disappears, check the printed port and browser profile.
