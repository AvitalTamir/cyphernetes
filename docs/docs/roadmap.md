---
sidebar_position: 8
---

# Road to v1

The milestones below build toward a single v1 release. The goal is to let a team investigate a Kubernetes problem, save the query that explains it, and check future changes for the same problem.

## Query engine and CLI

Paths stay together through sorting and pagination. Graphs distinguish namespaces and contexts. A negative pattern such as `WHERE NOT (s)->(:Pod)` reads each side once, even when a namespace has hundreds of Services. The shell renders graphs locally. See [query output](./cli.md#running-one-query) for the scripting interface.

## Offline investigations

The [playground](/playground) runs the same Go query engine on sample manifests. Use [offline queries and snapshots](./offline.md) for files, rendered YAML or a saved Kubernetes List.

## Changes before deployment

[Compare two sets of manifests and run saved checks](./checks.md) locally or in GitHub Actions. The example catches both a new route to a preview workload and a missing route to the stable workload.

## Assistant tools

The [MCP server](./mcp.md) exposes read-only queries, schema descriptions, validation, relationship evidence and graph comparisons. The guide records a small agent trial against kubectl.

## Trace a route

[Trace an Ingress or Service](./trace.md) to see missing backends, endpoint readiness and Pod warnings. A denied read leaves the earlier hops visible.

## Faster startup

[On-demand schema discovery](./cli.md#startup-and-discovery) keeps the initial prompt and built-in queries independent of the OpenAPI endpoint. Schema lookups are cached per API group and version.

## Explore and monitor

[Optional and bounded paths](./language.md#keep-incomplete-paths-with-optional-match) support missing and indirect connections. Use [EXPLAIN and WATCH](./cli.md#explain-a-query) to inspect a query plan or follow the changing results.

## Repeat an investigation

[Open a trace in the web client](./cli.md#investigate-a-path), expand a relationship and save the investigation as a read-only runbook. A teammate can replay it against the snapshot or a live cluster.

## Web client design

The [web client](./cli.md#reading-the-graph) shows a labeled resource map next to searchable findings and source data. Six themes cover the editor, map, history and runbooks.

## Examples for agents

Each [playground](/playground) challenge gives you a prompt, editable manifests, a working query and the evidence behind its graph. Try [preview traffic](/playground#preview) with both the browser and a [local MCP server](./mcp.md). The [website](/) shows the same investigation and a CI check for the route.

Report issues and suggest examples on [GitHub](https://github.com/AvitalTamir/cyphernetes/issues).
