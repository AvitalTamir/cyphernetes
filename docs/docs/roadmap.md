---
sidebar_position: 8
---

# Road to v1

The milestones below build toward a single v1 release. The goal is to let a team investigate a Kubernetes problem, save the query that explains it, and check future changes for the same problem.

## Query engine and CLI

Paths stay together through sorting and pagination. Graphs distinguish namespaces and contexts. A negative pattern such as `WHERE NOT (s)->(:Pod)` reads each side once, even when a namespace has hundreds of Services. The shell renders graphs locally. See [query output](./cli.md#running-one-query) for the scripting interface.

## Offline investigations

The [playground](/playground) runs the same Go query engine on sample manifests. Use [offline queries and snapshots](./offline.md) for files, rendered YAML or a saved Kubernetes List.

## Next milestones

1. Compare graphs and run saved checks locally and in GitHub Actions.
2. Expose read-only tools over MCP and compare agent investigations with kubectl.
3. Trace live paths, explain matches, watch changes and save investigations.

Report issues and suggest examples on [GitHub](https://github.com/AvitalTamir/cyphernetes/issues).
