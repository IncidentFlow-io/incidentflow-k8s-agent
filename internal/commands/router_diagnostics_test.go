package commands

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/incidentflow/incidentflow-k8s-agent/internal/kube"
	"github.com/incidentflow/incidentflow-k8s-agent/internal/security"
	apiv1 "github.com/incidentflow/incidentflow-k8s-agent/pkg/api/v1"
)

var diagnosticActions = []string{
	ActionListEndpointSlices,
	ActionListHPA,
	ActionGetHPA,
	ActionListIstioVirtualServices,
	ActionListIstioDestinationRules,
	ActionListIstioAuthorizationPolicies,
}

func newDiagnosticsRouter(k Kubernetes) *Router {
	return NewRouter(k, security.NewNamespaceGuard([]string{"incidentflow-demo", "big"}, nil), security.Limits{})
}

func run(t *testing.T, router *Router, action string, params any) apiv1.Response {
	t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return router.Handle(context.Background(), apiv1.Command{ID: "req", Type: apiv1.MessageTypeCommand, Action: action, Params: raw})
}

func TestDiagnosticActionsAreRegistered(t *testing.T) {
	for _, action := range diagnosticActions {
		if !IsAllowedAction(action) {
			t.Errorf("%s is not registered", action)
		}
	}
}

func TestDiagnosticActionsDenyNamespacesOutsideAllowlist(t *testing.T) {
	router := newDiagnosticsRouter(fakeKube{})
	for _, namespace := range []string{"payments", "kube-system"} {
		for _, action := range diagnosticActions {
			params := map[string]string{"namespace": namespace, "name": "reviews"}
			resp := run(t, router, action, params)
			if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrNamespaceDenied {
				t.Errorf("%s in %s: expected namespace denial, got %#v", action, namespace, resp)
			}
		}
	}
}

func TestListEndpointSlicesScopesToService(t *testing.T) {
	resp := run(t, newDiagnosticsRouter(fakeKube{}), ActionListEndpointSlices,
		apiv1.ListEndpointSlicesParams{Namespace: "incidentflow-demo", ServiceName: "reviews"})
	if resp.Status != apiv1.StatusSuccess {
		t.Fatalf("unexpected response: %#v", resp)
	}
	items := resp.Data.(map[string]any)["endpointslices"].([]any)
	slice := items[0].(kube.EndpointSlice)
	if len(items) != 1 || slice.ServiceName != "reviews" || slice.Namespace != "incidentflow-demo" {
		t.Fatalf("unexpected slices: %#v", items)
	}
}

func TestListEndpointSlicesValidatesServiceName(t *testing.T) {
	router := newDiagnosticsRouter(fakeKube{})
	for _, params := range []apiv1.ListEndpointSlicesParams{
		{Namespace: "incidentflow-demo", ServiceName: "reviews,app=x"},
		{ServiceName: "reviews"},
	} {
		resp := run(t, router, ActionListEndpointSlices, params)
		if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrInvalidParams {
			t.Errorf("%+v: expected invalid params, got %#v", params, resp)
		}
	}
}

func TestListHPAAcrossAllowedNamespacesReportsTruncation(t *testing.T) {
	resp := run(t, newDiagnosticsRouter(fakeKube{}), ActionListHPA, apiv1.ListHPAParams{})
	if resp.Status != apiv1.StatusSuccess {
		t.Fatalf("unexpected response: %#v", resp)
	}
	data := resp.Data.(map[string]any)
	if len(data["hpas"].([]any)) != 2 || data["truncated"] != true {
		t.Fatalf("unexpected hpa list: %#v", data)
	}
}

func TestGetHPARequiresNameAndNamespace(t *testing.T) {
	router := newDiagnosticsRouter(fakeKube{})
	for _, params := range []apiv1.GetHPAParams{
		{Namespace: "incidentflow-demo"},
		{Name: "reviews"},
		{Namespace: "incidentflow-demo", Name: "Bad/Name"},
	} {
		resp := run(t, router, ActionGetHPA, params)
		if resp.Status != apiv1.StatusError || resp.Error.Code != apiv1.ErrInvalidParams {
			t.Errorf("%+v: expected invalid params, got %#v", params, resp)
		}
	}
	resp := run(t, router, ActionGetHPA, apiv1.GetHPAParams{Namespace: "incidentflow-demo", Name: "reviews"})
	if resp.Status != apiv1.StatusSuccess || resp.Data.(map[string]any)["hpa"].(kube.HorizontalPodAutoscaler).Name != "reviews" {
		t.Fatalf("unexpected response: %#v", resp)
	}
}

type noIstioKube struct{ fakeKube }

func (noIstioKube) ListIstioVirtualServices(context.Context, string) ([]kube.IstioVirtualService, bool, error) {
	return nil, false, kube.ErrIstioCRDNotInstalled
}
func (noIstioKube) ListIstioDestinationRules(context.Context, string) ([]kube.IstioDestinationRule, bool, error) {
	return nil, false, kube.ErrIstioCRDNotInstalled
}
func (noIstioKube) ListIstioAuthorizationPolicies(context.Context, string) ([]kube.IstioAuthorizationPolicy, bool, error) {
	return nil, false, kube.ErrIstioCRDNotInstalled
}

func TestIstioCommandsAreGracefulWithoutCRDs(t *testing.T) {
	cases := map[string]string{
		ActionListIstioVirtualServices:       "virtualservices",
		ActionListIstioDestinationRules:      "destinationrules",
		ActionListIstioAuthorizationPolicies: "authorizationpolicies",
	}
	for action, key := range cases {
		for _, namespace := range []string{"incidentflow-demo", ""} {
			resp := run(t, newDiagnosticsRouter(noIstioKube{}), action, apiv1.ListIstioParams{Namespace: namespace})
			if resp.Status != apiv1.StatusSuccess {
				t.Fatalf("%s: expected success, got %#v", action, resp)
			}
			data := resp.Data.(map[string]any)
			if data["available"] != false || data["reason"] != "istio_crd_not_installed" || len(data[key].([]any)) != 0 {
				t.Fatalf("%s: unexpected payload %#v", action, data)
			}
		}
	}
}

func TestIstioCommandsReturnItems(t *testing.T) {
	resp := run(t, newDiagnosticsRouter(fakeKube{}), ActionListIstioAuthorizationPolicies, apiv1.ListIstioParams{Namespace: "incidentflow-demo"})
	data := resp.Data.(map[string]any)
	if resp.Status != apiv1.StatusSuccess || data["available"] != true || len(data["authorizationpolicies"].([]any)) != 1 {
		t.Fatalf("unexpected response: %#v", resp)
	}
}
