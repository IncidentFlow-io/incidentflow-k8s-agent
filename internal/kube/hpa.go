package kube

import (
	"context"
	"time"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type HorizontalPodAutoscaler struct {
	Name            string         `json:"name"`
	Namespace       string         `json:"namespace"`
	ScaleTargetRef  ObjectRefShort `json:"scale_target_ref"`
	MinReplicas     int32          `json:"min_replicas"`
	MaxReplicas     int32          `json:"max_replicas"`
	CurrentReplicas int32          `json:"current_replicas"`
	DesiredReplicas int32          `json:"desired_replicas"`
	// AtMaxReplicas is true when the HPA cannot scale further: the usual
	// signature of HPA saturation.
	AtMaxReplicas bool           `json:"at_max_replicas"`
	Metrics       []HPAMetric    `json:"metrics,omitempty"`
	Conditions    []HPACondition `json:"conditions,omitempty"`
	LastScaleTime string         `json:"last_scale_time,omitempty"`
	Age           string         `json:"age,omitempty"`
}

// HPAMetric joins a spec metric with its observed value from status.
type HPAMetric struct {
	Type    string `json:"type"`
	Name    string `json:"name,omitempty"`
	Target  string `json:"target,omitempty"`
	Current string `json:"current,omitempty"`
}

type HPACondition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastTransitionTime string `json:"last_transition_time,omitempty"`
}

func (s *Service) ListHPAs(ctx context.Context, namespace string) ([]HorizontalPodAutoscaler, bool, error) {
	list, err := s.client.AutoscalingV2().HorizontalPodAutoscalers(namespace).List(ctx, metav1.ListOptions{Limit: MaxListItems})
	if err != nil {
		return nil, false, err
	}
	items, truncated := capSlice(list.Items, MaxListItems)
	truncated = truncated || list.Continue != ""
	out := make([]HorizontalPodAutoscaler, 0, len(items))
	for i := range items {
		out = append(out, toHPA(&items[i]))
	}
	return out, truncated, nil
}

func (s *Service) GetHPA(ctx context.Context, namespace, name string) (HorizontalPodAutoscaler, error) {
	hpa, err := s.client.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return HorizontalPodAutoscaler{}, err
	}
	return toHPA(hpa), nil
}

func toHPA(hpa *autoscalingv2.HorizontalPodAutoscaler) HorizontalPodAutoscaler {
	minReplicas := int32(1)
	if hpa.Spec.MinReplicas != nil {
		minReplicas = *hpa.Spec.MinReplicas
	}
	out := HorizontalPodAutoscaler{
		Name:      hpa.Name,
		Namespace: hpa.Namespace,
		ScaleTargetRef: ObjectRefShort{
			Kind: hpa.Spec.ScaleTargetRef.Kind,
			Name: hpa.Spec.ScaleTargetRef.Name,
		},
		MinReplicas:     minReplicas,
		MaxReplicas:     hpa.Spec.MaxReplicas,
		CurrentReplicas: hpa.Status.CurrentReplicas,
		DesiredReplicas: hpa.Status.DesiredReplicas,
		Age:             age(hpa.CreationTimestamp.Time),
	}
	out.AtMaxReplicas = out.MaxReplicas > 0 &&
		(out.CurrentReplicas >= out.MaxReplicas || out.DesiredReplicas >= out.MaxReplicas)
	if hpa.Status.LastScaleTime != nil {
		out.LastScaleTime = hpa.Status.LastScaleTime.UTC().Format(time.RFC3339)
	}

	current := make(map[string]string, len(hpa.Status.CurrentMetrics))
	for _, status := range hpa.Status.CurrentMetrics {
		key, value := metricStatusValue(status)
		current[key] = value
	}
	specMetrics, _ := capSlice(hpa.Spec.Metrics, MaxNestedItems)
	for _, spec := range specMetrics {
		metric, key := metricSpec(spec)
		metric.Current = current[key]
		out.Metrics = append(out.Metrics, metric)
	}
	conditions, _ := capSlice(hpa.Status.Conditions, MaxNestedItems)
	for _, condition := range conditions {
		entry := HPACondition{
			Type:    string(condition.Type),
			Status:  string(condition.Status),
			Reason:  condition.Reason,
			Message: capString(condition.Message),
		}
		if !condition.LastTransitionTime.IsZero() {
			entry.LastTransitionTime = condition.LastTransitionTime.UTC().Format(time.RFC3339)
		}
		out.Conditions = append(out.Conditions, entry)
	}
	return out
}

func metricSpec(spec autoscalingv2.MetricSpec) (HPAMetric, string) {
	metric := HPAMetric{Type: string(spec.Type)}
	switch spec.Type {
	case autoscalingv2.ResourceMetricSourceType:
		if spec.Resource != nil {
			metric.Name = string(spec.Resource.Name)
			metric.Target = formatTarget(spec.Resource.Target)
		}
	case autoscalingv2.ContainerResourceMetricSourceType:
		if spec.ContainerResource != nil {
			metric.Name = spec.ContainerResource.Container + "/" + string(spec.ContainerResource.Name)
			metric.Target = formatTarget(spec.ContainerResource.Target)
		}
	case autoscalingv2.PodsMetricSourceType:
		if spec.Pods != nil {
			metric.Name = spec.Pods.Metric.Name
			metric.Target = formatTarget(spec.Pods.Target)
		}
	case autoscalingv2.ObjectMetricSourceType:
		if spec.Object != nil {
			metric.Name = spec.Object.Metric.Name
			metric.Target = formatTarget(spec.Object.Target)
		}
	case autoscalingv2.ExternalMetricSourceType:
		if spec.External != nil {
			metric.Name = spec.External.Metric.Name
			metric.Target = formatTarget(spec.External.Target)
		}
	}
	return metric, metric.Type + "/" + metric.Name
}

func metricStatusValue(status autoscalingv2.MetricStatus) (string, string) {
	name, value := "", ""
	switch status.Type {
	case autoscalingv2.ResourceMetricSourceType:
		if status.Resource != nil {
			name = string(status.Resource.Name)
			value = formatCurrent(status.Resource.Current)
		}
	case autoscalingv2.ContainerResourceMetricSourceType:
		if status.ContainerResource != nil {
			name = status.ContainerResource.Container + "/" + string(status.ContainerResource.Name)
			value = formatCurrent(status.ContainerResource.Current)
		}
	case autoscalingv2.PodsMetricSourceType:
		if status.Pods != nil {
			name = status.Pods.Metric.Name
			value = formatCurrent(status.Pods.Current)
		}
	case autoscalingv2.ObjectMetricSourceType:
		if status.Object != nil {
			name = status.Object.Metric.Name
			value = formatCurrent(status.Object.Current)
		}
	case autoscalingv2.ExternalMetricSourceType:
		if status.External != nil {
			name = status.External.Metric.Name
			value = formatCurrent(status.External.Current)
		}
	}
	return string(status.Type) + "/" + name, value
}

func formatTarget(target autoscalingv2.MetricTarget) string {
	switch {
	case target.AverageUtilization != nil:
		return itoa32(*target.AverageUtilization) + "%"
	case target.AverageValue != nil:
		return "avg " + target.AverageValue.String()
	case target.Value != nil:
		return target.Value.String()
	}
	return ""
}

func formatCurrent(current autoscalingv2.MetricValueStatus) string {
	switch {
	case current.AverageUtilization != nil:
		return itoa32(*current.AverageUtilization) + "%"
	case current.AverageValue != nil:
		return "avg " + current.AverageValue.String()
	case current.Value != nil:
		return current.Value.String()
	}
	return ""
}
