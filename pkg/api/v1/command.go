package v1

import "encoding/json"

const (
	MessageTypeCommand  = "command"
	MessageTypeResponse = "response"
)

type Command struct {
	ID     string          `json:"id"`
	Type   string          `json:"type"`
	Action string          `json:"action"`
	Params json.RawMessage `json:"params,omitempty"`
	// Traceparent / Tracestate carry the W3C trace context from the originating
	// request so the agent can link its spans into the distributed trace.
	Traceparent  string        `json:"traceparent,omitempty"`
	Tracestate   string        `json:"tracestate,omitempty"`
	AccessPolicy *AccessPolicy `json:"access_policy,omitempty"`
}

// AccessPolicy is an additional, fail-closed restriction supplied by the
// workspace. Kubernetes RBAC remains the final authority and may restrict
// access further. The policy never grants exec, secrets, or write operations.
type AccessPolicy struct {
	NamespaceMode  string   `json:"namespace_mode"`
	Namespaces     []string `json:"namespaces"`
	PodLogsEnabled bool     `json:"pod_logs_enabled"`
	Version        int64    `json:"version"`
}

type ListNamespacesParams struct{}

type NamespaceParams struct {
	Namespace string `json:"namespace,omitempty"`
}

type ListPodsParams struct {
	Namespace           string `json:"namespace,omitempty"`
	Deployment          string `json:"deployment,omitempty"`
	Consistency         string `json:"consistency,omitempty"`
	MaxStalenessSeconds *int   `json:"max_staleness_seconds,omitempty"`
	HealthSummaryOnly   bool   `json:"health_summary_only,omitempty"`
}

type GetPodParams struct {
	Namespace string `json:"namespace"`
	Pod       string `json:"pod"`
}

type GetPodLogsParams struct {
	Namespace    string `json:"namespace"`
	Pod          string `json:"pod"`
	Container    string `json:"container,omitempty"`
	TailLines    int64  `json:"tail_lines,omitempty"`
	SinceMinutes *int64 `json:"since_minutes,omitempty"`
}

type ListEventsParams struct {
	Namespace  string `json:"namespace,omitempty"`
	Deployment string `json:"deployment,omitempty"`
}

type ListDeploymentsParams struct {
	Namespace string `json:"namespace,omitempty"`
}

type ListServicesParams struct {
	Namespace   string `json:"namespace,omitempty"`
	ServiceName string `json:"service_name,omitempty"`
}

type GetRolloutStatusParams struct {
	Namespace  string `json:"namespace"`
	Deployment string `json:"deployment"`
}

type DescribePodParams struct {
	Namespace string `json:"namespace"`
	Pod       string `json:"pod"`
}

type ListEndpointSlicesParams struct {
	Namespace   string `json:"namespace,omitempty"`
	ServiceName string `json:"service_name,omitempty"`
}

type ListHPAParams struct {
	Namespace string `json:"namespace,omitempty"`
}

type GetHPAParams struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

type ListIstioParams struct {
	Namespace string `json:"namespace,omitempty"`
}
