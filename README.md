# incidentflow-k8s-agent

`incidentflow-k8s-agent` is a lightweight outbound-only Kubernetes cluster agent for IncidentFlow. It runs inside your cluster, authenticates with the IncidentFlow platform, opens a persistent WebSocket to the Agent Gateway, and executes a small set of read-only Kubernetes inspection commands on behalf of the platform.

## How it works

```text
MCP Client
  -> IncidentFlow MCP Server
  -> IncidentFlow Platform API
  -> IncidentFlow Agent Gateway
  -> incidentflow-k8s-agent  (inside your cluster)
  -> Kubernetes API
```

The agent never exposes a public endpoint and never requires inbound traffic. All communication is initiated outbound from the agent. Kubernetes access uses in-cluster service account credentials via `rest.InClusterConfig()`.

## Installation

### Prerequisites

- Kubernetes 1.24+
- Helm 3.10+
- An Agent registration created in IncidentFlow and its protected bootstrap
  Secret command from the installation screen

### Install via Helm OCI

```sh
helm upgrade --install incidentflow-k8s-agent \
  oci://ghcr.io/incidentflow-io/charts/incidentflow-k8s-agent \
  --version 1.0.14 \
  --namespace incidentflow-agent \
  --create-namespace \
  --set-string clusterName="<cluster-identifier>" \
  --set registrationTokenSecretName="incidentflow-k8s-agent-bootstrap"
```

### Install via IncidentFlow CLI

The recommended way. The CLI guides protected token issuance, bootstrap Secret
creation, Helm diff preview, and confirmation before making any changes. The
token is never put in Helm values or arguments:

```sh
incidentflow cluster install --name prod-us-east
```

## Configuration

All values are documented in [`deploy/helm/README.md`](deploy/helm/README.md).

Key environment variables injected by the Helm chart:

| Variable | Required | Description |
|---|---|---|
| `INCIDENTFLOW_PLATFORM_URL` | yes | Platform API base URL |
| `INCIDENTFLOW_GATEWAY_URL` | yes | WebSocket gateway URL |
| `INCIDENTFLOW_REGISTRATION_TOKEN_SECRET_NAME` | yes in Helm | Name of the separately managed bootstrap Secret containing `registration-token` |
| `INCIDENTFLOW_CREDENTIALS_SECRET_NAME` | yes | Kubernetes Secret containing permanent `agent_id` and `agent_token` |
| `INCIDENTFLOW_CLUSTER_NAME` | yes | Cluster identifier shown in the dashboard |
| `INCIDENTFLOW_LOG_LEVEL` | no | Log level — `debug`, `info`, `warn`, `error`. Defaults to `info` |
| `INCIDENTFLOW_LOG_FORMAT` | no | `json` (default) for Kubernetes log collectors; `console` only for local development |
| `INCIDENTFLOW_NAMESPACE_ALLOWLIST` | no | Comma-separated namespace allowlist. Empty means all non-system namespaces |

## Token lifecycle

On first start the agent exchanges the one-time registration token for a permanent agent ID and agent token. It stores these only in the namespaced Kubernetes Secret `incidentflow-agent-credentials`. On restart it reads that Secret first, so no registration token or PVC is required.

Production credentials are provisioned and rotated by an external Secret manager. The agent has only `get` permission on its exact credentials Secret—never `list`, `watch`, `create`, `update`, `patch`, or `delete`. Populate `agent_id` and `agent_token` before starting the Deployment. When the Gateway revokes access, update that Secret with a new identity; the running agent polls for and adopts the new token without reinstallation. The chart's empty Secret is a bootstrap placeholder only and should be managed by External Secrets, Sealed Secrets, or an equivalent controller in production.

Run the protected bootstrap Secret command in the IncidentFlow UI. Do not copy a
token into a terminal transcript, source-controlled manifest, Helm value, or
documentation. After the Secret exists, install using only its name:

```sh
helm upgrade --install incidentflow-k8s-agent ./deploy/helm \
  --kube-context <your-context> \
  --namespace incidentflow-agent \
  --set registrationTokenSecretName=incidentflow-k8s-agent-bootstrap
```

## Supported commands

| Command | Description |
|---|---|
| `k8s.list_namespaces` | List all namespaces |
| `k8s.list_pods` | List pods in a namespace |
| `k8s.get_pod` | Get a single pod |
| `k8s.get_pod_logs` | Fetch pod logs |
| `k8s.list_events` | List events in a namespace |
| `k8s.list_deployments` | List deployments |
| `k8s.list_services` | List services |
| `k8s.get_rollout_status` | Get rollout status for a deployment |
| `k8s.get_service_endpoints` | Ready / total endpoint counts for one Service |
| `k8s.describe_pod` | Pod spec, status and recent events |
| `k8s.list_endpointslices` | EndpointSlices (`discovery.k8s.io/v1`); optional `service_name` filters by label `kubernetes.io/service-name` (requires `namespace`) |
| `k8s.list_hpa` | HorizontalPodAutoscalers (`autoscaling/v2`): min/max, current/desired replicas, metrics (target vs current), conditions, `at_max_replicas` |
| `k8s.get_hpa` | One HPA by `namespace` + `name`, same shape as `list_hpa` |
| `k8s.list_istio_virtualservices` | Istio VirtualServices (`networking.istio.io/v1`): hosts, gateways, HTTP routes with destinations/weights, timeouts, retries, fault delay/abort |
| `k8s.list_istio_destinationrules` | Istio DestinationRules (`networking.istio.io/v1`): host, subsets, load balancer, TLS mode, connection pool, outlier detection |
| `k8s.list_istio_authorizationpolicies` | Istio AuthorizationPolicies (`security.istio.io/v1`): action, selector, rules summary, effect hint (e.g. ALLOW with no rules = deny all) |

All commands accept `namespace`; when omitted, list commands run over every
allowlisted namespace. Namespaces outside the allowlist or in the denylist are
rejected with `NAMESPACE_DENIED`.

### Response limits for diagnostics commands

`list_endpointslices`, `list_hpa` and the Istio commands return at most 100
objects per namespace (`truncated: true` when more exist), at most 100
endpoints per EndpointSlice, 20 entries for nested lists (routes, rules,
subsets, metrics, conditions) and 512 characters per free-form string. Istio
summaries expose header-match **names** and `when` condition **keys** only,
never their values.

### Istio commands without Istio

The dynamic client is used only for the three fixed Istio GVRs above. If the
CRDs (or their `v1` version, Istio ≥ 1.22) are not served, the command
succeeds with `{"available": false, "reason": "istio_crd_not_installed"}` and
an empty list. If the chart was installed with `rbac.istio.enabled=false`, the
command fails with `RBAC_DENIED`.

## Security model

- Read-only Kubernetes RBAC for workloads (pods, logs, events, services, endpoints, EndpointSlices, deployments, HPAs and — with `rbac.istio.enabled`, the default — Istio VirtualServices, DestinationRules, AuthorizationPolicies). No access to Secrets (other than the agent's own credentials Secret) or ConfigMaps.
- Minimal credentials Secret access: the agent can only get its own credentials Secret; an external controller owns rotation.
- No exec, apply, delete, patch, or mutation commands.
- System namespaces are always blocked: `kube-system`, `kube-public`, `kube-node-lease`.
- Optional namespace allowlist further restricts scope.
- Log output is capped by `INCIDENTFLOW_MAX_TAIL_LINES` and `INCIDENTFLOW_MAX_LOG_BYTES`.
- WebSocket sessions are authenticated with the persistent agent token.

## Kubernetes resources created

| Resource | Name |
|---|---|
| Deployment | `incidentflow-k8s-agent` |
| ServiceAccount | `incidentflow-k8s-agent` |
| ClusterRole | `incidentflow-k8s-agent` |
| ClusterRoleBinding | `incidentflow-k8s-agent` |
| ConfigMap | `incidentflow-k8s-agent-config` |
| Secret | `incidentflow-agent-credentials` |

No Service object is created — the agent is outbound-only.

## Verifying release signatures

All release artifacts — Docker images and Helm charts — are signed with [cosign](https://github.com/sigstore/cosign) keyless signing via GitHub Actions OIDC. No long-lived private keys are used.

```sh
brew install cosign
```

**Verify Docker image:**

```sh
cosign verify \
  --certificate-identity-regexp="https://github.com/IncidentFlow-io/incidentflow-k8s-agent" \
  --certificate-oidc-issuer="https://token.actions.githubusercontent.com" \
  ghcr.io/incidentflow-io/incidentflow-k8s-agent:vX.Y.Z
```

**Verify Helm chart:**

```sh
cosign verify \
  --certificate-identity-regexp="https://github.com/IncidentFlow-io/incidentflow-k8s-agent" \
  --certificate-oidc-issuer="https://token.actions.githubusercontent.com" \
  ghcr.io/incidentflow-io/charts/incidentflow-k8s-agent:X.Y.Z
```

A successful verification prints:

- `Subject` — the exact workflow and tag that produced the artifact
- `githubWorkflowRepository` — `IncidentFlow-io/incidentflow-k8s-agent`
- `githubWorkflowRef` — the git tag (e.g. `refs/tags/vX.Y.Z`)

All signatures are recorded in the [Sigstore Rekor transparency log](https://rekor.sigstore.dev).

## Local development

```sh
make build
make test
make run
```

Running outside a pod requires a valid kubeconfig. In-cluster service account credentials are not available outside Kubernetes.

## Helm chart development

### Regenerate values schema

After editing `values.yaml`, regenerate `values.schema.json` so Helm validates inputs on install:

```sh
cd deploy/helm
helm schema
```

Requires [helm-schema](https://github.com/dadav/helm-schema):

```sh
helm plugin install https://github.com/dadav/helm-schema --verify=false
```

### Regenerate values documentation

After editing `values.yaml` comments, regenerate `deploy/helm/README.md`:

```sh
cd deploy/helm
helm-docs
```

Requires [helm-docs](https://github.com/norwoodj/helm-docs):

```sh
brew install helm-docs
```
