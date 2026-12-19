package core

import "strings"

type ResourceRelationship struct {
	FromKind string
	ToKind   string
	Type     RelationshipType
}

type RelationshipType string

const (
	DeploymentOwnReplicaset        RelationshipType = "DEPLOYMENT_OWN_REPLICASET"
	ReplicasetOwnPod               RelationshipType = "REPLICASET_OWN_POD"
	StatefulsetOwnPod              RelationshipType = "STATEFULSET_OWN_POD"
	DaemonsetOwnPod                RelationshipType = "DAEMONSET_OWN_POD"
	JobOwnPod                      RelationshipType = "JOB_OWN_POD"
	ServiceExposePod               RelationshipType = "SERVICE_EXPOSE_POD"
	ServiceExposeDeployment        RelationshipType = "SERVICE_EXPOSE_DEPLOYMENT"
	ServiceExposeStatefulset       RelationshipType = "SERVICE_EXPOSE_STATEFULSET"
	ServiceExposeDaemonset         RelationshipType = "SERVICE_EXPOSE_DAEMONSET"
	ServiceExposeReplicaset        RelationshipType = "SERVICE_EXPOSE_REPLICASET"
	CronJobOwnPod                  RelationshipType = "CRONJOB_OWN_POD"
	CronJobOwnJob                  RelationshipType = "CRONJOB_OWN_JOB"
	ServiceHasEndpoints            RelationshipType = "SERVICE_HAS_ENDPOINTS"
	ServiceHasEndpointSlice        RelationshipType = "SERVICE_HAS_ENDPOINTSLICE"
	EndpointSliceTargetPod         RelationshipType = "ENDPOINTSLICE_TARGET_POD"
	NetworkPolicyApplyPod          RelationshipType = "NETWORKPOLICY_APPLY_POD"
	HPAScaleDeployment             RelationshipType = "HPA_SCALE_DEPLOYMENT"
	RoleBindingReferenceRole       RelationshipType = "ROLEBINDING_REFERENCE_ROLE"
	MutatingWebhookTargetService   RelationshipType = "MUTATINGWEBHOOK_TARGET_SERVICE"
	ValidatingWebhookTargetService RelationshipType = "VALIDATINGWEBHOOK_TARGET_SERVICE"
	PDBProtectPod                  RelationshipType = "PDB_PROTECT_POD"
	PVCToPV                        RelationshipType = "PVC_TO_PV"
	PVCToPod                       RelationshipType = "PVC_TO_POD"
	// ingresses to services
	Route RelationshipType = "ROUTE"

	// special relationships
	NamespaceHasResource RelationshipType = "NAMESPACE_HAS_RESOURCE"
)

type ComparisonType string

const (
	ExactMatch     ComparisonType = "ExactMatch"
	ContainsAll    ComparisonType = "ContainsAll"
	StringContains ComparisonType = "StringContains"
)

type MatchCriterion struct {
	FieldA         string         `yaml:"fieldA"`
	FieldB         string         `yaml:"fieldB"`
	ComparisonType ComparisonType `yaml:"comparisonType"`
	DefaultProps   []DefaultProp  `yaml:"defaultProps,omitempty"`
}

type DefaultProp struct {
	FieldA  string      `yaml:"fieldA"`
	FieldB  string      `yaml:"fieldB"`
	Default interface{} `yaml:"default"`
}

type RelationshipRule struct {
	KindA         string           `yaml:"kindA"`
	KindB         string           `yaml:"kindB"`
	Relationship  RelationshipType `yaml:"relationship"`
	MatchCriteria []MatchCriterion `yaml:"matchCriteria"`
}

var relationshipRules = []RelationshipRule{
	{
		KindA:        "pods",
		KindB:        "replicasets",
		Relationship: ReplicasetOwnPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "replicasets",
		KindB:        "deployments",
		Relationship: DeploymentOwnReplicaset,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "pods",
		KindB:        "cronjobs",
		Relationship: CronJobOwnPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "jobs",
		KindB:        "cronjobs",
		Relationship: CronJobOwnJob,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "endpoints",
		KindB:        "services",
		Relationship: ServiceHasEndpoints,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "endpointslices",
		KindB:        "services",
		Relationship: ServiceHasEndpointSlice,
		MatchCriteria: []MatchCriterion{{
			FieldA:         "$.metadata.labels.kubernetes\\.io/service-name",
			FieldB:         "$.metadata.name",
			ComparisonType: ExactMatch,
		}},
	},
	{
		KindA:        "endpointslices",
		KindB:        "pods",
		Relationship: EndpointSliceTargetPod,
		MatchCriteria: []MatchCriterion{{
			FieldA:         "$.endpoints[].targetRef.name",
			FieldB:         "$.metadata.name",
			ComparisonType: ExactMatch,
		}},
	},
	{
		KindA:        "networkpolicies",
		KindB:        "pods",
		Relationship: NetworkPolicyApplyPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.podSelector.matchLabels",
				FieldB:         "$.metadata.labels",
				ComparisonType: ContainsAll,
			},
		},
	},
	{
		KindA:        "horizontalpodautoscalers",
		KindB:        "deployments",
		Relationship: HPAScaleDeployment,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.scaleTargetRef.name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "pods",
		KindB:        "services",
		Relationship: ServiceExposePod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.labels",
				FieldB:         "$.spec.selector",
				ComparisonType: ContainsAll,
				DefaultProps: []DefaultProp{
					{
						FieldA:  "",
						FieldB:  "$.spec.ports[].port",
						Default: 80,
					},
				},
			},
		},
	},
	{
		KindA:        "pods",
		KindB:        "statefulsets",
		Relationship: StatefulsetOwnPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "pods",
		KindB:        "daemonsets",
		Relationship: DaemonsetOwnPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "pods",
		KindB:        "jobs",
		Relationship: JobOwnPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.ownerReferences[].name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "ingresses",
		KindB:        "services",
		Relationship: Route,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.rules[].http.paths[].backend.service.name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
				DefaultProps: []DefaultProp{
					{
						FieldA:  "$.spec.rules[].http.paths[].pathType",
						FieldB:  "",
						Default: "ImplementationSpecific",
					},
					{
						FieldA:  "$.spec.rules[].http.paths[].path",
						FieldB:  "",
						Default: "/",
					},
					{
						FieldA:  "$.spec.rules[].http.paths[].backend.service.port.number",
						FieldB:  "",
						Default: 80,
					},
				},
			},
			{
				FieldA:         "$.spec.defaultBackend.service.name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "replicasets",
		KindB:        "services",
		Relationship: ServiceExposeReplicaset,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.template.metadata.labels",
				FieldB:         "$.spec.selector",
				ComparisonType: ContainsAll,
				DefaultProps: []DefaultProp{
					{
						FieldA:  "",
						FieldB:  "$.spec.ports[].port",
						Default: 80,
					},
				},
			},
		},
	},
	{
		KindA:        "statefulsets",
		KindB:        "services",
		Relationship: ServiceExposeStatefulset,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.template.metadata.labels",
				FieldB:         "$.spec.selector",
				ComparisonType: ContainsAll,
				DefaultProps: []DefaultProp{
					{
						FieldA:  "",
						FieldB:  "$.spec.ports[].port",
						Default: 80,
					},
				},
			},
		},
	},
	{
		KindA:        "daemonsets",
		KindB:        "services",
		Relationship: ServiceExposeDaemonset,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.template.metadata.labels",
				FieldB:         "$.spec.selector",
				ComparisonType: ContainsAll,
				DefaultProps: []DefaultProp{
					{
						FieldA:  "",
						FieldB:  "$.spec.ports[].port",
						Default: 80,
					},
				},
			},
		},
	},
	{
		KindA:        "deployments",
		KindB:        "services",
		Relationship: ServiceExposeDeployment,
		MatchCriteria: []MatchCriterion{
			{
				FieldA: "$.spec.template.metadata.labels",
				FieldB: "$.spec.selector",
				DefaultProps: []DefaultProp{
					{
						FieldA:  "",
						FieldB:  "$.spec.ports[].port",
						Default: 80,
					},
				},
				ComparisonType: ContainsAll,
			},
		},
	},
	{
		KindA:        "mutatingwebhookconfigurations",
		KindB:        "services",
		Relationship: MutatingWebhookTargetService,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.webhooks[].clientConfig.service.name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "validatingwebhookconfigurations",
		KindB:        "services",
		Relationship: ValidatingWebhookTargetService,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.webhooks[].clientConfig.service.name",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "poddisruptionbudgets",
		KindB:        "pods",
		Relationship: PDBProtectPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.selector.matchLabels",
				FieldB:         "$.metadata.labels",
				ComparisonType: ContainsAll,
			},
		},
	},
	{
		KindA:        "persistentvolumeclaims",
		KindB:        "persistentvolumes",
		Relationship: PVCToPV,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.volumeName",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	{
		KindA:        "pods",
		KindB:        "persistentvolumeclaims",
		Relationship: PVCToPod,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.spec.volumes[].persistentVolumeClaim.claimName",
				FieldB:         "$.metadata.name",
				ComparisonType: ExactMatch,
			},
		},
	},
	// Special case for namespaces
	{
		KindA:        "namespaces",
		KindB:        "*",
		Relationship: NamespaceHasResource,
		MatchCriteria: []MatchCriterion{
			{
				FieldA:         "$.metadata.name",
				FieldB:         "$.metadata.namespace",
				ComparisonType: ExactMatch,
			},
		},
	},
}

// Pod specs in rendered manifests can reference a ConfigMap even when there is
// no API server or OpenAPI schema to discover those references from.
func init() {
	for _, kind := range []string{"pods", "deployments", "statefulsets", "daemonsets", "replicasets", "jobs", "cronjobs"} {
		spec := "$.spec.template.spec."
		if kind == "pods" {
			spec = "$.spec."
		}
		if kind == "cronjobs" {
			spec = "$.spec.jobTemplate.spec.template.spec."
		}
		rule := RelationshipRule{KindA: kind, KindB: "configmaps", Relationship: RelationshipType("CONFIGMAP_INSPEC_" + strings.ToUpper(kind))}
		for _, path := range []string{
			"volumes[].configMap.name", "volumes[].projected.sources[].configMap.name",
			"containers[].envFrom[].configMapRef.name", "containers[].env[].valueFrom.configMapKeyRef.name",
			"initContainers[].envFrom[].configMapRef.name", "initContainers[].env[].valueFrom.configMapKeyRef.name",
			"ephemeralContainers[].envFrom[].configMapRef.name", "ephemeralContainers[].env[].valueFrom.configMapKeyRef.name",
		} {
			rule.MatchCriteria = append(rule.MatchCriteria, MatchCriterion{FieldA: spec + path, FieldB: "$.metadata.name", ComparisonType: ExactMatch})
		}
		AddRelationshipRule(rule)
	}
}
