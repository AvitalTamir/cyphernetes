// Open with cyphernetes web -f examples/trace/shop.yaml -n production
// Which Pods does checkout select?
MATCH (s:Service {name: "checkout"})
OPTIONAL MATCH (s)->(p:Pod)
RETURN s.spec.selector, p.metadata.name, p.status.conditions;

// Which endpoints does Kubernetes report for the same Service?
MATCH (backend:Service {name: "checkout"})->(slice:EndpointSlice)
RETURN slice.metadata.name, slice.endpoints;
