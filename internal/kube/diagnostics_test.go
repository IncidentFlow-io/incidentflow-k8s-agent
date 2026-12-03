package kube

import (
	"context"
	"errors"
	"fmt"
	"testing"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	"k8s.io/utils/ptr"
)

func TestListEndpointSlicesFiltersByServiceLabel(t *testing.T) {
	client := fake.NewSimpleClientset(
		&discoveryv1.EndpointSlice{
			ObjectMeta:  metav1.ObjectMeta{Name: "reviews-abc", Namespace: "demo", Labels: map[string]string{discoveryv1.LabelServiceName: "reviews"}},
			AddressType: discoveryv1.AddressTypeIPv4,
			Ports:       []discoveryv1.EndpointPort{{Name: ptr.To("http"), Port: ptr.To[int32](9080), Protocol: ptr.To(corev1.ProtocolTCP)}},
			Endpoints: []discoveryv1.Endpoint{
				{Addresses: []string{"10.0.0.1"}, Conditions: discoveryv1.EndpointConditions{Ready: ptr.To(true)}, TargetRef: &corev1.ObjectReference{Kind: "Pod", Name: "reviews-v1-x"}},
				{Addresses: []string{"10.0.0.2"}, Conditions: discoveryv1.EndpointConditions{Ready: ptr.To(false), Terminating: ptr.To(true)}},
			},
		},
		&discoveryv1.EndpointSlice{
			ObjectMeta:  metav1.ObjectMeta{Name: "ratings-abc", Namespace: "demo", Labels: map[string]string{discoveryv1.LabelServiceName: "ratings"}},
			AddressType: discoveryv1.AddressTypeIPv4,
		},
	)
	slices, truncated, err := NewService(client).ListEndpointSlices(context.Background(), "demo", "reviews")
	if err != nil || truncated {
		t.Fatalf("err=%v truncated=%v", err, truncated)
	}
	if len(slices) != 1 {
		t.Fatalf("expected only the reviews slice, got %#v", slices)
	}
	got := slices[0]
	if got.ServiceName != "reviews" || got.ReadyCount != 1 || got.NotReadyCount != 1 || got.TerminatingCount != 1 {
		t.Fatalf("unexpected slice: %#v", got)
	}
	if got.Endpoints[0].TargetRef == nil || got.Endpoints[0].TargetRef.Name != "reviews-v1-x" || got.Ports[0].Port != 9080 {
		t.Fatalf("unexpected endpoint details: %#v", got)
	}
}

func TestListEndpointSlicesCapsEndpointsAndItems(t *testing.T) {
	objects := []runtime.Object{}
	endpoints := make([]discoveryv1.Endpoint, MaxEndpointsPerSlice+5)
	for i := range endpoints {
		endpoints[i] = discoveryv1.Endpoint{Addresses: []string{fmt.Sprintf("10.0.%d.%d", i/250, i%250)}}
	}
	for i := 0; i < MaxListItems+3; i++ {
		objects = append(objects, &discoveryv1.EndpointSlice{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("s-%03d", i), Namespace: "demo"},
			Endpoints:  endpoints,
		})
	}
	slices, truncated, err := NewService(fake.NewSimpleClientset(objects...)).ListEndpointSlices(context.Background(), "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(slices) != MaxListItems {
		t.Fatalf("expected %d slices and truncation, got %d truncated=%v", MaxListItems, len(slices), truncated)
	}
	if !slices[0].EndpointsTruncated || len(slices[0].Endpoints) != MaxEndpointsPerSlice || slices[0].ReadyCount != MaxEndpointsPerSlice+5 {
		t.Fatalf("endpoint cap not applied: %d endpoints, ready=%d", len(slices[0].Endpoints), slices[0].ReadyCount)
	}
}

func saturatedHPA() *autoscalingv2.HorizontalPodAutoscaler {
	return &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Name: "reviews", Namespace: "demo"},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "Deployment", Name: "reviews-v1"},
			MinReplicas:    ptr.To[int32](1),
			MaxReplicas:    3,
			Metrics: []autoscalingv2.MetricSpec{{
				Type: autoscalingv2.ResourceMetricSourceType,
				Resource: &autoscalingv2.ResourceMetricSource{
					Name:   corev1.ResourceCPU,
					Target: autoscalingv2.MetricTarget{Type: autoscalingv2.UtilizationMetricType, AverageUtilization: ptr.To[int32](50)},
				},
			}, {
				Type: autoscalingv2.PodsMetricSourceType,
				Pods: &autoscalingv2.PodsMetricSource{
					Metric: autoscalingv2.MetricIdentifier{Name: "rps"},
					Target: autoscalingv2.MetricTarget{Type: autoscalingv2.AverageValueMetricType, AverageValue: ptr.To(resource.MustParse("100"))},
				},
			}},
		},
		Status: autoscalingv2.HorizontalPodAutoscalerStatus{
			CurrentReplicas: 3,
			DesiredReplicas: 3,
			CurrentMetrics: []autoscalingv2.MetricStatus{{
				Type: autoscalingv2.ResourceMetricSourceType,
				Resource: &autoscalingv2.ResourceMetricStatus{
					Name:    corev1.ResourceCPU,
					Current: autoscalingv2.MetricValueStatus{AverageUtilization: ptr.To[int32](180)},
				},
			}},
			Conditions: []autoscalingv2.HorizontalPodAutoscalerCondition{{
				Type: autoscalingv2.ScalingLimited, Status: corev1.ConditionTrue, Reason: "TooManyReplicas",
				Message: "the desired replica count is more than the maximum replica count",
			}},
		},
	}
}

func TestGetHPAReportsSaturation(t *testing.T) {
	svc := NewService(fake.NewSimpleClientset(saturatedHPA()))
	hpa, err := svc.GetHPA(context.Background(), "demo", "reviews")
	if err != nil {
		t.Fatal(err)
	}
	if !hpa.AtMaxReplicas || hpa.MinReplicas != 1 || hpa.MaxReplicas != 3 || hpa.ScaleTargetRef.Name != "reviews-v1" {
		t.Fatalf("unexpected hpa: %#v", hpa)
	}
	if len(hpa.Metrics) != 2 || hpa.Metrics[0].Target != "50%" || hpa.Metrics[0].Current != "180%" || hpa.Metrics[1].Target != "avg 100" {
		t.Fatalf("unexpected metrics: %#v", hpa.Metrics)
	}
	if len(hpa.Conditions) != 1 || hpa.Conditions[0].Reason != "TooManyReplicas" {
		t.Fatalf("unexpected conditions: %#v", hpa.Conditions)
	}
	list, truncated, err := svc.ListHPAs(context.Background(), "demo")
	if err != nil || truncated || len(list) != 1 {
		t.Fatalf("list: %#v truncated=%v err=%v", list, truncated, err)
	}
	if _, err := svc.GetHPA(context.Background(), "demo", "missing"); !apierrors.IsNotFound(err) {
		t.Fatalf("expected NotFound, got %v", err)
	}
}

func istioObject(gvr schema.GroupVersionResource, kind, name string, spec map[string]any) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": gvr.GroupVersion().String(),
		"kind":       kind,
		"metadata":   map[string]any{"name": name, "namespace": "demo"},
		"spec":       spec,
	}}
}

func newIstioFake(objects ...runtime.Object) *dynamicfake.FakeDynamicClient {
	return dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		IstioVirtualServiceGVR:      "VirtualServiceList",
		IstioDestinationRuleGVR:     "DestinationRuleList",
		IstioAuthorizationPolicyGVR: "AuthorizationPolicyList",
	}, objects...)
}

func TestListIstioResources(t *testing.T) {
	vs := istioObject(IstioVirtualServiceGVR, "VirtualService", "ratings", map[string]any{
		"hosts": []any{"ratings"},
		"http": []any{map[string]any{
			"match": []any{map[string]any{
				"uri":     map[string]any{"prefix": "/ratings"},
				"headers": map[string]any{"end-user": map[string]any{"exact": "secret-user"}},
			}},
			"fault": map[string]any{
				"delay": map[string]any{"fixedDelay": "7s", "percentage": map[string]any{"value": float64(100)}},
				"abort": map[string]any{"httpStatus": int64(503)},
			},
			"route":   []any{map[string]any{"destination": map[string]any{"host": "ratings", "subset": "v1", "port": map[string]any{"number": int64(9080)}}, "weight": int64(100)}},
			"timeout": "2s",
			"retries": map[string]any{"attempts": int64(3), "perTryTimeout": "1s"},
		}},
	})
	dr := istioObject(IstioDestinationRuleGVR, "DestinationRule", "reviews", map[string]any{
		"host": "reviews",
		"trafficPolicy": map[string]any{
			"connectionPool":   map[string]any{"http": map[string]any{"http1MaxPendingRequests": int64(1)}},
			"outlierDetection": map[string]any{"consecutive5xxErrors": int64(1)},
			"tls":              map[string]any{"mode": "ISTIO_MUTUAL"},
		},
		"subsets": []any{map[string]any{"name": "v1", "labels": map[string]any{"version": "v1"}}},
	})
	ap := istioObject(IstioAuthorizationPolicyGVR, "AuthorizationPolicy", "deny-ratings", map[string]any{
		"selector": map[string]any{"matchLabels": map[string]any{"app": "ratings"}},
	})
	svc := NewService(fake.NewSimpleClientset()).WithDynamic(newIstioFake(vs, dr, ap))
	ctx := context.Background()

	vss, _, err := svc.ListIstioVirtualServices(ctx, "demo")
	if err != nil || len(vss) != 1 {
		t.Fatalf("virtualservices: %#v %v", vss, err)
	}
	route := vss[0].HTTPRoutes[0]
	if route.FaultDelay == nil || route.FaultDelay.FixedDelay != "7s" || route.FaultDelay.Percentage != 100 {
		t.Fatalf("delay fault not summarized: %#v", route)
	}
	if route.FaultAbort == nil || route.FaultAbort.HTTPStatus != 503 || route.FaultAbort.Percentage != 100 {
		t.Fatalf("abort fault not summarized: %#v", route)
	}
	if route.Destinations[0].Subset != "v1" || route.Destinations[0].Port != 9080 || route.Retries.Attempts != 3 {
		t.Fatalf("unexpected route: %#v", route)
	}
	if route.Match[0] != "uri prefix=/ratings headers=end-user" {
		t.Fatalf("header values must not be exposed: %q", route.Match[0])
	}

	drs, _, err := svc.ListIstioDestinationRules(ctx, "demo")
	if err != nil || len(drs) != 1 || drs[0].TrafficPolicy.TLSMode != "ISTIO_MUTUAL" || drs[0].Subsets[0].Labels["version"] != "v1" {
		t.Fatalf("destinationrules: %#v %v", drs, err)
	}
	if drs[0].TrafficPolicy.ConnectionPool["http"].(map[string]any)["http1MaxPendingRequests"] != int64(1) {
		t.Fatalf("connection pool missing: %#v", drs[0].TrafficPolicy)
	}

	aps, _, err := svc.ListIstioAuthorizationPolicies(ctx, "demo")
	if err != nil || len(aps) != 1 {
		t.Fatalf("authorizationpolicies: %#v %v", aps, err)
	}
	if aps[0].Action != "ALLOW" || aps[0].RuleCount != 0 || aps[0].Selector["app"] != "ratings" || aps[0].Effect == "" {
		t.Fatalf("unexpected policy: %#v", aps[0])
	}
}

func TestListIstioReturnsSentinelWhenCRDMissing(t *testing.T) {
	client := newIstioFake()
	client.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		gvr := action.GetResource()
		return true, nil, apierrors.NewNotFound(gvr.GroupResource(), "")
	})
	svc := NewService(fake.NewSimpleClientset()).WithDynamic(client)
	if _, _, err := svc.ListIstioVirtualServices(context.Background(), "demo"); !errors.Is(err, ErrIstioCRDNotInstalled) {
		t.Fatalf("expected ErrIstioCRDNotInstalled, got %v", err)
	}
	if _, _, err := svc.ListIstioAuthorizationPolicies(context.Background(), "demo"); !errors.Is(err, ErrIstioCRDNotInstalled) {
		t.Fatalf("expected ErrIstioCRDNotInstalled, got %v", err)
	}
}

func TestListIstioPropagatesForbidden(t *testing.T) {
	client := newIstioFake()
	client.PrependReactor("list", "*", func(action k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(action.GetResource().GroupResource(), "", errors.New("rbac"))
	})
	svc := NewService(fake.NewSimpleClientset()).WithDynamic(client)
	if _, _, err := svc.ListIstioDestinationRules(context.Background(), "demo"); !apierrors.IsForbidden(err) {
		t.Fatalf("expected Forbidden, got %v", err)
	}
}
