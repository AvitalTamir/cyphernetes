MATCH (i:Ingress)->(s:Service)->(d:Deployment)
WHERE d.spec.template.metadata.labels.track = "preview"
RETURN i.metadata.name, s.metadata.name, d.metadata.name
