export const challenges = [
  {
    name: "Broken checkout",
    hint: "Which Service has no matching Pods? Compare its selector with the Pod label in shop.yaml. Fix the typo and run the query again.",
    query: `MATCH (i:Ingress)->(s:Service)
WHERE NOT (s)->(:Pod)
RETURN i.metadata.name, s.spec.selector`,
  },
  {
    name: "Shared settings",
    hint: "Which apps read shop-settings? Find the two Deployments, then remove one envFrom entry in shop.yaml and run the query again.",
    query: `MATCH (d:Deployment)->(c:ConfigMap {name: "shop-settings"})
RETURN d.metadata.name, c.data`,
  },
  {
    name: "Preview traffic",
    hint: "Which Ingress can send traffic to a preview build? Add track: stable to the catalog Service selector in shop.yaml and try again.",
    query: `MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "preview"
RETURN i.metadata.name, s.spec.selector, d.metadata.name`,
  },
];
