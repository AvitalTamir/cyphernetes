---
sidebar_position: 6
---

# Check a change before deployment

A Service selector changes from `track: stable` to `track: preview`. The Ingress and both Deployments are untouched. Review the effect on the route from the repository root.

```bash
cd examples/checks
cyphernetes diff before after
cyphernetes check before
cyphernetes check after --base before
```

The diff shows a changed Service, a removed connection to `catalog-stable` and a new one to `catalog-preview`. The first check passes. The second exits with status 1 and prints both paths that broke the rules. These are configuration checks. Use a live cluster to verify which endpoints are actually serving traffic.

## Compare rendered manifests

`cyphernetes diff BEFORE AFTER` reads a file, a directory tree or a saved snapshot on either side. Use `-` on one side for stdin. Use `--json` for an array of changes. An empty array means no changes. A successful diff exits with status 0 even when the graphs differ.

The comparison uses API group, kind, namespace and name to identify each resource. It ignores status and server-assigned metadata such as resource versions, UIDs and managed fields. Resource changes include custom resources. Relationship changes use built-in Kubernetes rules, so a link inferred only from a live CRD schema will be absent. Neither output format includes object contents.

Render charts or overlays first. Keep the rendered manifests separate from the chart and values files.

```bash
helm template shop ./chart -f production.yaml > before.yaml
helm template shop ./chart -f proposed.yaml > after.yaml
cyphernetes diff before.yaml after.yaml --json
```

## Write checks

Put one read-only query in each file under `.cyphernetes/`. A regular `.cypher` file forbids matches. For instance, `.cyphernetes/no-preview.cypher` forbids any Ingress path to a preview workload.

```graphql
MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "preview"
RETURN i.metadata.name, s.metadata.name, d.metadata.name
```

A file ending in `.require.cypher` requires at least one match. To require a particular route, name its Ingress, Service or Deployment in the pattern.

```graphql
MATCH (i:Ingress {name: "store"})->(s:Service)->(d:Deployment {name: "catalog-stable"})
RETURN i.metadata.name
```

Run `cyphernetes check ./manifests`. The command looks in `./manifests/.cyphernetes` first, then `.cyphernetes` in the current directory. Use `--rules DIR` to select another directory. Missing rules and invalid queries fail the command. The default scope includes all namespaces. Use `-n shop` to restrict checks to one namespace.

### Compare with a baseline

```bash
cyphernetes check after --base before --rules .cyphernetes
```

With `--base`, a forbidden path fails only when it appears. A required path fails when it disappears, even if a different path still matches. This compares matched resources, including intermediate hops omitted from `RETURN`. Avoid `LIMIT` or `SKIP` unless you mean to check just that page. Use checks without a baseline to enforce rules even when the old manifests already violated them.

## Run in GitHub Actions

Check out your repository and render the manifests before calling the action. Pin the action to a reviewed commit containing these commands. Replace `COMMIT_SHA` below with that commit. The action builds the CLI from its own source and needs Bash and Go.

```yaml
name: Check Kubernetes routes
on: pull_request
permissions:
  contents: read
jobs:
  check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.25'
      - uses: AvitalTamir/cyphernetes@COMMIT_SHA
        with:
          path: ./manifests
          rules: ./.cyphernetes
```

Add `base: ./previous` under `with` to print a diff and check for regressions against previously rendered manifests. The action needs no cluster credentials. Protect rule changes through code review or supply rules from a trusted checkout.
