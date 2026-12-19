MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "stable"
RETURN i.metadata.name, s.metadata.name, d.metadata.name
