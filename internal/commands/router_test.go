package commands

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/incidentflow/incidentflow-k8s-agent/internal/kube"
	"github.com/incidentflow/incidentflow-k8s-agent/internal/security"
	apiv1 "github.com/incidentflow/incidentflow-k8s-agent/pkg/api/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type fakeKube struct{}

func (fakeKube) ListNamespaces(context.Context) ([]kube.Namespace, error) {
	return []kube.Namespace{{Name: "prod"}, {Name: "kube-system"}}, nil
}
func (fakeKube) ListPods(_ context.Context, namespace string, _ time.Duration) ([]kube.Pod, bool, error) {
	return []kube.Pod{{Name: "p", Namespace: namespace}}, false, nil
}
func (fakeKube) ListPodsForDeployment(_ context.Context, namespace, deployment string) ([]kube.Pod, error) {
	return []kube.Pod{{Name: deployment + "-pod", Namespace: namespace}}, nil
}
func (fakeKube) ListPodsForHealth(ctx context.Context, namespace string, maxAge time.Duration) ([]kube.Pod, bool, error) {
	return fakeKube{}.ListPods(ctx, namespace, maxAge)
}
func (fakeKube) GetPod(context.Context, string, string) (kube.Pod, error) {
	return kube.Pod{Name: "p"}, nil
}
func (fakeKube) GetPodLogs(context.Context, string, string, string, int64, *int64, int64) (kube.LogResult, error) {
	return kube.LogResult{Logs: "ok"}, nil
}
func (fakeKube) ListEvents(context.Context, string) ([]kube.Event, error) { return nil, nil }
func (fakeKube) ListEventsForDeployment(context.Context, string, string) ([]kube.Event, error) {
	return nil, nil
}
func (fakeKube) ListDeployments(context.Context, string) ([]kube.Deployment, error) {
	return nil, nil
}
func (fakeKube) ListServices(context.Context, string) ([]kube.ServiceResource, error) {
	return nil, nil
}
func (fakeKube) GetServiceEndpoints(_ context.Context, namespace, serviceName string) (kube.ServiceEndpointStatus, error) {
	return kube.ServiceEndpointStatus{Namespace: namespace, ServiceName: serviceName}, nil
}
func (fakeKube) GetRolloutStatus(context.Context, string, string) (kube.RolloutStatus, error) {
	return kube.RolloutStatus{Complete: true}, nil
}
func (fakeKube) DescribePod(context.Context, string, string) (kube.PodDescription, error) {
	return kube.PodDescription{}, nil
}
func (fakeKube) ListEndpointSlices(_ context.Context, namespace, serviceName string) ([]kube.EndpointSlice, bool, error) {
	return []kube.EndpointSlice{{Name: serviceName + "-abc", Namespace: namespace, ServiceName: serviceName}}, false, nil
}
func (fakeKube) ListHPAs(_ context.Context, namespace string) ([]kube.HorizontalPodAutoscaler, bool, error) {
	return []kube.HorizontalPodAutoscaler{{Name: "reviews", Namespace: namespace}}, namespace == "big", nil
}
func (fakeKube) GetHPA(_ context.Context, namespace, name string) (kube.HorizontalPodAutoscaler, error) {
	return kube.HorizontalPodAutoscaler{Name: name, Namespace: namespace}, nil
}
func (fakeKube) ListIstioVirtualServices(_ context.Context, namespace string) ([]kube.IstioVirtualService, bool, error) {
	return []kube.IstioVirtualService{{Name: "reviews", Namespace: namespace}}, false, nil
}
func (fakeKube) ListIstioDestinationRules(_ context.Context, namespace string) ([]kube.IstioDestinationRule, bool, error) {
	return []kube.IstioDestinationRule{{Name: "reviews", Namespace: namespace}}, false, nil
}
func (fakeKube) ListIstioAuthorizationPolicies(_ context.Context, namespace string) ([]kube.IstioAuthorizationPolicy, bool, error) {
	return []kube.IstioAuthorizationPolicy{{Name: "deny-all", Namespace: namespace}}, false, nil
}

func TestRouterRejectsUnsupportedAction(t *testing.T) {
	router := NewRouter(fakeKube{}, security.NewNamespaceGuard([]string{"prod"}, nil), security.Limits{DefaultTailLines: 200, MaxTailLines: 1000, MaxLogBytes: 100})
	resp := router.Handle(context.Background(), apiv1.Command{ID: "req", Type: apiv1.MessageTypeCommand, Action: "k8s.delete_pod"})
	if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrUnsupportedAction {
		t.Fatalf("unexpected response: %#v", resp)
	}
}

func TestRouterDeniesNamespace(t *testing.T) {
	params, _ := json.Marshal(apiv1.ListPodsParams{Namespace: "kube-system"})
	router := NewRouter(fakeKube{}, security.NewNamespaceGuard(nil, nil), security.Limits{DefaultTailLines: 200, MaxTailLines: 1000, MaxLogBytes: 100})
	resp := router.Handle(context.Background(), apiv1.Command{ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionListPods, Params: params})
	if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrNamespaceDenied {
		t.Fatalf("unexpected response: %#v", resp)
	}
}

func TestRouterFiltersDeniedNamespaces(t *testing.T) {
	router := NewRouter(fakeKube{}, security.NewNamespaceGuard([]string{"prod", "kube-system", "payments"}, nil), security.Limits{})
	resp := router.Handle(context.Background(), apiv1.Command{
		ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionListNamespaces,
		AccessPolicy: &apiv1.AccessPolicy{NamespaceMode: "selected", Namespaces: []string{"prod", "kube-system"}, Version: 1},
	})
	if resp.Status != apiv1.StatusSuccess {
		t.Fatalf("unexpected response: %#v", resp)
	}
	data := resp.Data.(map[string]any)
	namespaces := data["namespaces"].([]any)
	if !reflect.DeepEqual(namespaces, []any{map[string]string{"name": "prod"}}) {
		t.Fatalf("unexpected namespaces: %#v", namespaces)
	}
}

type discoveryForbiddenKube struct{ fakeKube }

func (discoveryForbiddenKube) ListNamespaces(context.Context) ([]kube.Namespace, error) {
	return nil, apierrors.NewForbidden(schema.GroupResource{Resource: "namespaces"}, "", errors.New("list forbidden"))
}

func TestRouterFallsBackToAllowlistWhenDiscoveryIsForbidden(t *testing.T) {
	guard := security.NewNamespaceGuard([]string{"default", "demo", "kube-system"}, nil)
	router := NewRouter(discoveryForbiddenKube{}, guard, security.Limits{})
	resp := router.Handle(context.Background(), apiv1.Command{
		ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionDiscoverNamespaces,
	})
	want := map[string]any{
		"namespaces": []any{
			map[string]string{"name": "default", "status": "Unknown"},
			map[string]string{"name": "demo", "status": "Unknown"},
		},
		"complete": true,
		"source":   "agent-allowlist",
	}
	if resp.Status != apiv1.StatusSuccess || !reflect.DeepEqual(resp.Data, want) {
		t.Fatalf("unexpected discovery response: %#v", resp)
	}
}

func TestRouterReturnsOnlyNamedServiceEndpointStatus(t *testing.T) {
	params, _ := json.Marshal(apiv1.ListServicesParams{Namespace: "prod", ServiceName: "ratings"})
	router := NewRouter(fakeKube{}, security.NewNamespaceGuard([]string{"prod"}, nil), security.Limits{DefaultTailLines: 200, MaxTailLines: 1000, MaxLogBytes: 100})
	resp := router.Handle(context.Background(), apiv1.Command{ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionGetServiceEndpoints, Params: params})
	if resp.Status != apiv1.StatusSuccess {
		t.Fatalf("unexpected response: %#v", resp)
	}
	status := resp.Data.(map[string]any)["service_endpoints"].(kube.ServiceEndpointStatus)
	if status.Namespace != "prod" || status.ServiceName != "ratings" {
		t.Fatalf("wrong service scope: %#v", status)
	}
}

func TestRouterRejectsInvalidServiceEndpointTarget(t *testing.T) {
	params, _ := json.Marshal(apiv1.ListServicesParams{Namespace: "prod", ServiceName: "ratings/other"})
	router := NewRouter(fakeKube{}, security.NewNamespaceGuard([]string{"prod"}, nil), security.Limits{DefaultTailLines: 200, MaxTailLines: 1000, MaxLogBytes: 100})
	resp := router.Handle(context.Background(), apiv1.Command{ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionGetServiceEndpoints, Params: params})
	if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrInvalidParams {
		t.Fatalf("unexpected response: %#v", resp)
	}
}

func TestRouterDiscoveryDoesNotApplyOperationalNamespacePolicy(t *testing.T) {
	router := NewRouter(
		fakeKube{},
		security.NewNamespaceGuard([]string{"prod"}, nil),
		security.Limits{DefaultTailLines: 200, MaxTailLines: 1000, MaxLogBytes: 100},
	)
	resp := router.Handle(context.Background(), apiv1.Command{
		ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionDiscoverNamespaces,
	})
	if resp.Status != apiv1.StatusSuccess {
		t.Fatalf("unexpected response: %#v", resp)
	}
	data := resp.Data.(map[string]any)
	namespaces := data["namespaces"].([]any)
	if len(namespaces) != 2 || !data["complete"].(bool) {
		t.Fatalf("discovery must return the complete RBAC-visible inventory: %#v", data)
	}
}

func TestRouterRejectsInvalidLogWindow(t *testing.T) {
	router := NewRouter(fakeKube{}, security.NewNamespaceGuard([]string{"prod"}, nil), security.Limits{DefaultTailLines: 200, MaxTailLines: 1000, MaxLogBytes: 100})
	for _, params := range []string{
		`{"namespace":"prod","pod":"p","since_minutes":0}`,
		`{"namespace":"prod","pod":"p","since_minutes":10081}`,
		`{"namespace":"prod","pod":"p","since_minutes":-1}`,
		`{"namespace":"prod","pod":"p","since_minutes":"180"}`,
	} {
		resp := router.Handle(t.Context(), apiv1.Command{
			ID: "req", Type: apiv1.MessageTypeCommand, Action: ActionGetPodLogs,
			Params: json.RawMessage(params),
		})
		if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrInvalidParams {
			t.Fatalf("unexpected response for %s: %#v", params, resp)
		}
	}
}
