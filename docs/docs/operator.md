---
sidebar_position: 8
---

# Operator

The controller watches `DynamicOperator` resources. Each one names a kind to watch and supplies queries for `onCreate`, `onUpdate` or `onDelete`. The controller runs those queries with its own service account.

## Installation

### Helm

Review `managedKinds` and `extraPermissions` in the chart values. The chart in this repository watches Deployments and includes permissions to read Services and patch Ingresses.

```bash
chart=oci://ghcr.io/avitaltamir/cyphernetes/cyphernetes-operator
helm show values "$chart" > values.yaml
# Edit values.yaml for the kinds and operations your queries need.
helm upgrade --install cyphernetes-operator "$chart" -f values.yaml \
  --namespace cyphernetes-operator --create-namespace
```

### Cyphernetes CLI

For a development cluster, the CLI installs the controller in `cyphernetes-system`. Each `--kind` grants cluster-wide read and write permissions for that resource. For example, to watch Pods, run

```bash
cyphernetes operator deploy --kind Pod
```

`cyphernetes operator remove` removes the CLI installation, including its namespace and CRD.

## Using the operator

Generate a manifest for a Pod watcher without applying it.

```bash
cyphernetes operator create pod-watcher --on-create 'MATCH (p:Pod {name: "{{$.metadata.name}}"}) RETURN p.status.phase'
```

For the Helm configuration above, this example watches Deployment updates in `default`. The controller substitutes the changed Deployment’s name in each query. A Service selector connects the Deployment to the Ingress. The queries set the Ingress class to `inactive` at zero desired replicas and `active` otherwise. Use class names that exist in your cluster.

```yaml
apiVersion: cyphernetes-operator.cyphernet.es/v1
kind: DynamicOperator
metadata:
  name: ingress-activator
  namespace: default
spec:
  resourceKind: deployments
  namespace: default
  onUpdate: |
    MATCH (d:Deployment {name: "{{$.metadata.name}}"})->(s:Service)->(i:Ingress)
    WHERE d.spec.replicas = 0
    SET i.spec.ingressClassName = "inactive";
    MATCH (d:Deployment {name: "{{$.metadata.name}}"})->(s:Service)->(i:Ingress)
    WHERE d.spec.replicas > 0
    SET i.spec.ingressClassName = "active";
```

## Dry-run mode

Before using dry run, verify that the installed controller supports it and that `kubectl explain dynamicoperator.spec.dryRun` lists the field. Older CRDs can drop unknown fields.

Set `spec.dryRun: true` on the `DynamicOperator` to preview query writes. Kubernetes checks the requests without persisting the changes. The controller skips adding finalizers and owner references. Omitting the flag enables writes.
