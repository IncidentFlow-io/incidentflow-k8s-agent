package kube

import (
	"context"

	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

type EndpointSlice struct {
	Name               string                 `json:"name"`
	Namespace          string                 `json:"namespace"`
	ServiceName        string                 `json:"service_name,omitempty"`
	AddressType        string                 `json:"address_type"`
	Ports              []EndpointSlicePort    `json:"ports,omitempty"`
	Endpoints          []EndpointSliceAddress `json:"endpoints"`
	ReadyCount         int                    `json:"ready_count"`
	NotReadyCount      int                    `json:"not_ready_count"`
	TerminatingCount   int                    `json:"terminating_count"`
	EndpointsTruncated bool                   `json:"endpoints_truncated,omitempty"`
	Age                string                 `json:"age,omitempty"`
}

type EndpointSlicePort struct {
	Name     string `json:"name,omitempty"`
	Port     int32  `json:"port,omitempty"`
	Protocol string `json:"protocol,omitempty"`
}

type EndpointSliceAddress struct {
	Addresses   []string        `json:"addresses"`
	Ready       bool            `json:"ready"`
	Serving     bool            `json:"serving"`
	Terminating bool            `json:"terminating"`
	TargetRef   *ObjectRefShort `json:"target_ref,omitempty"`
	NodeName    string          `json:"node_name,omitempty"`
	Zone        string          `json:"zone,omitempty"`
}

type ObjectRefShort struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// ListEndpointSlices lists discovery.k8s.io/v1 EndpointSlices in one
// namespace, optionally only those owned by serviceName (label
// kubernetes.io/service-name). The boolean result reports truncation.
func (s *Service) ListEndpointSlices(ctx context.Context, namespace, serviceName string) ([]EndpointSlice, bool, error) {
	opts := metav1.ListOptions{Limit: MaxListItems}
	if serviceName != "" {
		opts.LabelSelector = labels.SelectorFromSet(labels.Set{discoveryv1.LabelServiceName: serviceName}).String()
	}
	list, err := s.client.DiscoveryV1().EndpointSlices(namespace).List(ctx, opts)
	if err != nil {
		return nil, false, err
	}
	items, truncated := capSlice(list.Items, MaxListItems)
	truncated = truncated || list.Continue != ""
	out := make([]EndpointSlice, 0, len(items))
	for i := range items {
		out = append(out, toEndpointSlice(&items[i]))
	}
	return out, truncated, nil
}

func toEndpointSlice(slice *discoveryv1.EndpointSlice) EndpointSlice {
	out := EndpointSlice{
		Name:        slice.Name,
		Namespace:   slice.Namespace,
		ServiceName: slice.Labels[discoveryv1.LabelServiceName],
		AddressType: string(slice.AddressType),
		Age:         age(slice.CreationTimestamp.Time),
	}
	for _, port := range slice.Ports {
		p := EndpointSlicePort{}
		if port.Name != nil {
			p.Name = *port.Name
		}
		if port.Port != nil {
			p.Port = *port.Port
		}
		if port.Protocol != nil {
			p.Protocol = string(*port.Protocol)
		}
		out.Ports = append(out.Ports, p)
	}
	out.Endpoints = make([]EndpointSliceAddress, 0, min(len(slice.Endpoints), MaxEndpointsPerSlice))
	for i, endpoint := range slice.Endpoints {
		// Per EndpointSlice semantics a nil ready/serving condition means true.
		ready := endpoint.Conditions.Ready == nil || *endpoint.Conditions.Ready
		serving := endpoint.Conditions.Serving == nil || *endpoint.Conditions.Serving
		terminating := endpoint.Conditions.Terminating != nil && *endpoint.Conditions.Terminating
		switch {
		case ready:
			out.ReadyCount++
		default:
			out.NotReadyCount++
		}
		if terminating {
			out.TerminatingCount++
		}
		if i >= MaxEndpointsPerSlice {
			out.EndpointsTruncated = true
			continue
		}
		entry := EndpointSliceAddress{
			Addresses:   endpoint.Addresses,
			Ready:       ready,
			Serving:     serving,
			Terminating: terminating,
		}
		if endpoint.TargetRef != nil {
			entry.TargetRef = &ObjectRefShort{Kind: endpoint.TargetRef.Kind, Name: endpoint.TargetRef.Name}
		}
		if endpoint.NodeName != nil {
			entry.NodeName = *endpoint.NodeName
		}
		if endpoint.Zone != nil {
			entry.Zone = *endpoint.Zone
		}
		out.Endpoints = append(out.Endpoints, entry)
	}
	return out
}
