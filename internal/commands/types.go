package commands

const (
	ActionListNamespaces      = "k8s.list_namespaces"
	ActionListPods            = "k8s.list_pods"
	ActionGetPod              = "k8s.get_pod"
	ActionGetPodLogs          = "k8s.get_pod_logs"
	ActionListEvents          = "k8s.list_events"
	ActionListDeployments     = "k8s.list_deployments"
	ActionListServices        = "k8s.list_services"
	ActionGetServiceEndpoints = "k8s.get_service_endpoints"
	ActionGetRolloutStatus    = "k8s.get_rollout_status"
	ActionDescribePod         = "k8s.describe_pod"
	// Read-only diagnostics for Service routing, autoscaling and Istio.
	ActionListEndpointSlices             = "k8s.list_endpointslices"
	ActionListHPA                        = "k8s.list_hpa"
	ActionGetHPA                         = "k8s.get_hpa"
	ActionListIstioVirtualServices       = "k8s.list_istio_virtualservices"
	ActionListIstioDestinationRules      = "k8s.list_istio_destinationrules"
	ActionListIstioAuthorizationPolicies = "k8s.list_istio_authorizationpolicies"
	// ActionDiscoverNamespaces is an internal gateway operation. It is not an
	// MCP tool and must only be dispatched by the Access Control admin flow.
	ActionDiscoverNamespaces = "agent.discover_namespaces"
)

var allowedActions = map[string]struct{}{
	ActionListNamespaces:                 {},
	ActionListPods:                       {},
	ActionGetPod:                         {},
	ActionGetPodLogs:                     {},
	ActionListEvents:                     {},
	ActionListDeployments:                {},
	ActionListServices:                   {},
	ActionGetServiceEndpoints:            {},
	ActionGetRolloutStatus:               {},
	ActionDescribePod:                    {},
	ActionListEndpointSlices:             {},
	ActionListHPA:                        {},
	ActionGetHPA:                         {},
	ActionListIstioVirtualServices:       {},
	ActionListIstioDestinationRules:      {},
	ActionListIstioAuthorizationPolicies: {},
	ActionDiscoverNamespaces:             {},
}

func IsAllowedAction(action string) bool {
	_, ok := allowedActions[action]
	return ok
}
