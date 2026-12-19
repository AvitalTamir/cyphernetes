export const challenges = [
  {
    id: "checkout",
    name: "Broken checkout",
    prompt: "In the shop namespace, which Service behind an Ingress selects no Pods? Show the selector, the intended Pod label and the smallest fix.",
    hint: "Compare the checkout selector with the Pod label in shop.yaml. Fix the typo and run the query again.",
    query: `MATCH (i:Ingress)->(s:Service)
WHERE NOT (s)->(:Pod)
RETURN i.metadata.name, s.spec.selector`,
  },
  {
    id: "settings",
    name: "Shared settings",
    prompt: "Which Deployments in the shop namespace read the shop-settings ConfigMap? Show where each Pod template references it.",
    hint: "Remove one envFrom block in shop.yaml and run the query again. Which Deployment still reads the ConfigMap?",
    query: `MATCH (d:Deployment)->(c:ConfigMap {name: "shop-settings"})
RETURN d.metadata.name, c.data`,
  },
  {
    id: "preview",
    name: "Preview traffic",
    prompt: "Which Ingress in the shop namespace could send traffic to a preview Deployment? Show each hop and suggest a Service selector that limits traffic to stable Pods.",
    hint: "Add track: stable to the catalog Service selector in shop.yaml and run the query again. The preview path should disappear.",
    query: `MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "preview"
RETURN i.metadata.name, s.spec.selector, d.metadata.name`,
  },
];

export function challengeForHash(hash) {
  return challenges.find(item => hash === "#" + item.id) ?? challenges[0];
}
