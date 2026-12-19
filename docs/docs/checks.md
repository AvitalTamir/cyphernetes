---
sidebar_position: 6
---

# Check a change before deployment

In this example, only the `catalog` Service selector changes, from `track: stable` to `track: preview`. Run these commands from the repository root.

```bash
cd examples/checks
cyphernetes diff before after
cyphernetes check before
cyphernetes check after --base before
```

The diff shows the Service losing its connection to `catalog-stable` and gaining one to `catalog-preview`. The first check passes. The second prints both paths and exits with status 1. To verify which endpoints serve traffic, check the live cluster.

## Compare rendered manifests

`cyphernetes diff BEFORE AFTER` reads a file, a directory tree or a saved snapshot on either side. Use `-` on one side for stdin. `--json` returns an array of changes, empty when the inputs match. A successful diff exits with status 0 even when the graphs differ.

The comparison identifies each resource by API group, kind, namespace and name. It ignores status and server-assigned metadata such as resource versions, UIDs and managed fields. It compares custom resources too, but reports relationship changes only for built-in rules. The output omits object contents.

Render charts or overlays first. Keep chart and values files outside the directories you compare.

```bash
helm template shop ./chart -f production.yaml > before.yaml
helm template shop ./chart -f proposed.yaml > after.yaml
cyphernetes diff before.yaml after.yaml --json
```

## Write checks

Put one read-only query per file directly in `.cyphernetes/`. A regular `.cypher` file forbids matches. For example, `no-preview.cypher` can reject Ingress routes to preview Deployments.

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

`cyphernetes check ./manifests` looks for rules in `./manifests/.cyphernetes`, then in the current directory’s `.cyphernetes`. Use `--rules DIR` to choose another directory. Missing rules and invalid queries fail the command. Checks default to all namespaces. Use `-n shop` to set a narrower default.

### Compare with a baseline

```bash
cyphernetes check after --base before --rules .cyphernetes
```

With `--base`, only new forbidden paths and lost required paths fail. Losing a required path fails even if another path still matches. A path missing from both inputs passes. Omit `--base` to enforce every rule on the proposed manifests.

Checks compare whole paths, including hops omitted from `RETURN`. Use `LIMIT` or `SKIP` only if you intend to check one page.

## Run in GitHub Actions

This workflow assumes `./manifests` contains rendered YAML or JSON. Replace `COMMIT_SHA` with a reviewed commit that includes the action. It builds the CLI from source using Bash and Go.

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
