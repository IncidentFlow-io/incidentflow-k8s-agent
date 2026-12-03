# incidentflow-k8s-agent

![Version: 1.0.14](https://img.shields.io/badge/Version-1.0.14-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: v1.0.10](https://img.shields.io/badge/AppVersion-v1.0.10-informational?style=flat-square)

Outbound-only Kubernetes agent for IncidentFlow

Set `podCacheEnabled: true` to start one Pod informer per allowed namespace up to
`podCacheMaxNamespaces` (default 16). Namespaces are sorted by name before applying
the limit. Reads in the remaining allowed namespaces use the live API.
Pod reads fall back to Kubernetes when freshness cannot be confirmed within
five seconds. A `consistency: fresh` pod-list request uses the live API.

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| affinity | object | `{}` (no affinity rules) | Affinity rules applied to the agent pod. |
| clusterName | string | `""` | Cluster name shown in the IncidentFlow dashboard. Required for first registration. |
| registrationTokenSecretName | string | `""` | Existing Secret holding `registration-token`. The token is never stored in Helm values or release history. |
| credentialsSecretName | string | `"incidentflow-agent-credentials"` | Secret where permanent `agent_id` and `agent_token` are stored after bootstrap. |
| agent.clusterName | string | `""` | Deprecated compatibility alias for `clusterName`. |
| agent.gatewayUrl | string | `""` | IncidentFlow agent gateway WebSocket URL. Defaults to the hosted gateway when empty. |
| agent.platformUrl | string | `""` | IncidentFlow platform API URL. Defaults to the hosted platform when empty. |
| agent.credentialsSecretName | string | `"incidentflow-agent-credentials"` | Deprecated compatibility alias for `credentialsSecretName`. |
| agent.registrationTokenSecretName | string | `""` | Deprecated compatibility alias for `registrationTokenSecretName`. |
| image.pullPolicy | string | `"IfNotPresent"` | Image pull policy. |
| image.repository | string | `"ghcr.io/incidentflow-io/incidentflow-k8s-agent"` | Docker image repository. |
| image.tag | string | `""` | Image tag. Defaults to the chart appVersion when empty. |
| imagePullSecrets | list | `[]` | Secrets used to pull images from a private registry. |
| limits.commandTimeout | string | `"30s"` | Timeout applied to each Kubernetes API command. |
| limits.defaultTailLines | int | `200` | Default number of log lines returned when the caller does not specify a limit. |
| limits.heartbeatPeriod | string | `"30s"` | How often the agent sends a heartbeat to the platform. |
| limits.maxLogBytes | int | `524288` | Hard maximum log body size in bytes returned per request. |
| limits.maxTailLines | int | `1000` | Hard maximum number of log lines the agent will return per request. |
| logFormat | string | `"json"` | Agent log format. Use JSON in Kubernetes; console is useful only for local development. |
| logLevel | string | `"info"` | Log level for the agent process. One of: debug, info, warn, error. |
| namespaceAllowlist | list | required | Mandatory namespace allowlist. The chart creates Role/RoleBinding pairs only in these namespaces; cluster-wide RBAC is never created. |
| namespaceDiscovery.enabled | bool | `false` | Grants the agent only cluster-scoped `list namespaces` for the Access Control admin UI; it does not expand pod or log access. |
| rbac.istio.enabled | bool | `true` | Adds read-only `get`/`list` on Istio `virtualservices`, `destinationrules` (networking.istio.io) and `authorizationpolicies` (security.istio.io) to each allowlisted namespace Role. Without Istio CRDs the rules are inert and the Istio commands return `available: false`. |
| networkPolicy.gatewayCIDRs | list | required when NetworkPolicy is enabled | Public egress CIDRs of the IncidentFlow Gateway. |
| networkPolicy.kubernetesAPICIDRs | list | required when NetworkPolicy is enabled | CIDRs of the Kubernetes API endpoint. |
| networkPolicy.kubernetesAPIPorts | list | `[443, 6443]` | TCP ports allowed to the Kubernetes API CIDRs: the `kubernetes` Service port and the API server endpoint port behind it (`kubectl get endpoints kubernetes`). |
| networkPolicy.istioControlPlaneCIDRs | list | `[]` | Istiod XDS/SDS service CIDRs, required when a sidecar is injected. |
| networkPolicy.platformAPICIDRs | list | `[]` | Platform API service CIDRs for registration and credential rotation. |
| networkPolicy.otelCollectorCIDRs | list | `[]` | OTEL collector service CIDRs when tracing is enabled. |
| istio.enabled | bool | `false` | Creates an Istio ServiceEntry and Sidecar egress allowlist for the Gateway and Kubernetes API. Requires sidecar injection. |
| nodeSelector | object | `{}` (schedule on any node) | Node selector applied to the agent pod. |
| observability.environment | string | `"production"` | Deployment environment label included in trace metadata (e.g. production, staging). |
| observability.tracing.enabled | bool | `false` | Enable OpenTelemetry tracing. When false, no OTEL environment variables are injected. |
| observability.tracing.otlpEndpoint | string | `""` | OTLP gRPC endpoint for the OpenTelemetry collector. |
| podSecurityContext | object | See values.yaml | Pod-level security context. |
| replicaCount | int | `1` | Number of agent replicas. Should always be 1 — the agent holds a persistent WebSocket connection. |
| resources | object | See values.yaml | CPU and memory resource requests and limits. |
| securityContext | object | See values.yaml | Container-level security context. |
| tolerations | list | `[]` | Tolerations applied to the agent pod. |

----------------------------------------------
Autogenerated from chart metadata using [helm-docs v1.14.2](https://github.com/norwoodj/helm-docs/releases/v1.14.2)
