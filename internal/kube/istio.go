package kube

import (
	"context"
	"errors"
	"fmt"
	"sort"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// The dynamic client is used strictly for these three read-only GVRs. Nothing
// in this package lists arbitrary resources through it.
var (
	IstioVirtualServiceGVR      = schema.GroupVersionResource{Group: "networking.istio.io", Version: "v1", Resource: "virtualservices"}
	IstioDestinationRuleGVR     = schema.GroupVersionResource{Group: "networking.istio.io", Version: "v1", Resource: "destinationrules"}
	IstioAuthorizationPolicyGVR = schema.GroupVersionResource{Group: "security.istio.io", Version: "v1", Resource: "authorizationpolicies"}
)

// ErrIstioCRDNotInstalled is returned when the Istio API (at the v1 version)
// is not served by the cluster. Callers turn it into a non-error response.
var ErrIstioCRDNotInstalled = errors.New("istio CRD is not installed or networking/security.istio.io/v1 is not served")

type IstioVirtualService struct {
	Name            string           `json:"name"`
	Namespace       string           `json:"namespace"`
	Hosts           []string         `json:"hosts,omitempty"`
	Gateways        []string         `json:"gateways,omitempty"`
	HTTPRoutes      []IstioHTTPRoute `json:"http_routes,omitempty"`
	TCPRouteCount   int              `json:"tcp_route_count,omitempty"`
	TLSRouteCount   int              `json:"tls_route_count,omitempty"`
	RoutesTruncated bool             `json:"routes_truncated,omitempty"`
	Age             string           `json:"age,omitempty"`
}

type IstioHTTPRoute struct {
	Name                 string             `json:"name,omitempty"`
	Match                []string           `json:"match,omitempty"`
	Destinations         []IstioDestination `json:"destinations,omitempty"`
	Timeout              string             `json:"timeout,omitempty"`
	Retries              *IstioRetries      `json:"retries,omitempty"`
	FaultDelay           *IstioFaultDelay   `json:"fault_delay,omitempty"`
	FaultAbort           *IstioFaultAbort   `json:"fault_abort,omitempty"`
	Redirect             bool               `json:"redirect,omitempty"`
	DirectResponseStatus int64              `json:"direct_response_status,omitempty"`
}

type IstioDestination struct {
	Host   string `json:"host"`
	Subset string `json:"subset,omitempty"`
	Port   int64  `json:"port,omitempty"`
	Weight int64  `json:"weight,omitempty"`
}

type IstioRetries struct {
	Attempts      int64  `json:"attempts"`
	PerTryTimeout string `json:"per_try_timeout,omitempty"`
	RetryOn       string `json:"retry_on,omitempty"`
}

type IstioFaultDelay struct {
	FixedDelay string  `json:"fixed_delay,omitempty"`
	Percentage float64 `json:"percentage,omitempty"`
}

type IstioFaultAbort struct {
	HTTPStatus int64   `json:"http_status,omitempty"`
	GRPCStatus string  `json:"grpc_status,omitempty"`
	Percentage float64 `json:"percentage,omitempty"`
}

type IstioDestinationRule struct {
	Name             string              `json:"name"`
	Namespace        string              `json:"namespace"`
	Host             string              `json:"host"`
	ExportTo         []string            `json:"export_to,omitempty"`
	TrafficPolicy    *IstioTrafficPolicy `json:"traffic_policy,omitempty"`
	Subsets          []IstioSubset       `json:"subsets,omitempty"`
	SubsetsTruncated bool                `json:"subsets_truncated,omitempty"`
	Age              string              `json:"age,omitempty"`
}

type IstioTrafficPolicy struct {
	LoadBalancer     string         `json:"load_balancer,omitempty"`
	TLSMode          string         `json:"tls_mode,omitempty"`
	ConnectionPool   map[string]any `json:"connection_pool,omitempty"`
	OutlierDetection map[string]any `json:"outlier_detection,omitempty"`
}

type IstioSubset struct {
	Name          string              `json:"name"`
	Labels        map[string]string   `json:"labels,omitempty"`
	TrafficPolicy *IstioTrafficPolicy `json:"traffic_policy,omitempty"`
}

type IstioAuthorizationPolicy struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	// Action defaults to ALLOW when unset in the spec.
	Action         string            `json:"action"`
	Provider       string            `json:"provider,omitempty"`
	Selector       map[string]string `json:"selector,omitempty"`
	TargetRefs     []ObjectRefShort  `json:"target_refs,omitempty"`
	RuleCount      int               `json:"rule_count"`
	Rules          []IstioAuthzRule  `json:"rules,omitempty"`
	RulesTruncated bool              `json:"rules_truncated,omitempty"`
	// Effect is a human-readable hint: e.g. an ALLOW policy with no rules
	// denies every request to the selected workloads.
	Effect string `json:"effect,omitempty"`
	Age    string `json:"age,omitempty"`
}

type IstioAuthzRule struct {
	FromPrincipals []string `json:"from_principals,omitempty"`
	FromNamespaces []string `json:"from_namespaces,omitempty"`
	FromIPBlocks   []string `json:"from_ip_blocks,omitempty"`
	NotFrom        bool     `json:"not_from,omitempty"`
	ToMethods      []string `json:"to_methods,omitempty"`
	ToPaths        []string `json:"to_paths,omitempty"`
	ToPorts        []string `json:"to_ports,omitempty"`
	ToHosts        []string `json:"to_hosts,omitempty"`
	NotTo          bool     `json:"not_to,omitempty"`
	WhenKeys       []string `json:"when_keys,omitempty"`
}

func (s *Service) listIstio(ctx context.Context, gvr schema.GroupVersionResource, namespace string) ([]unstructured.Unstructured, bool, error) {
	if s.dynamic == nil {
		return nil, false, fmt.Errorf("dynamic client is not configured")
	}
	list, err := s.dynamic.Resource(gvr).Namespace(namespace).List(ctx, metav1.ListOptions{Limit: MaxListItems})
	if err != nil {
		// A namespaced list on a served resource never 404s (an absent
		// namespace yields an empty list), so NotFound means the CRD or the
		// v1 version is not served.
		if apierrors.IsNotFound(err) || meta.IsNoMatchError(err) {
			return nil, false, ErrIstioCRDNotInstalled
		}
		return nil, false, err
	}
	items, truncated := capSlice(list.Items, MaxListItems)
	return items, truncated || list.GetContinue() != "", nil
}

func (s *Service) ListIstioVirtualServices(ctx context.Context, namespace string) ([]IstioVirtualService, bool, error) {
	items, truncated, err := s.listIstio(ctx, IstioVirtualServiceGVR, namespace)
	if err != nil {
		return nil, false, err
	}
	out := make([]IstioVirtualService, 0, len(items))
	for i := range items {
		out = append(out, toVirtualService(&items[i]))
	}
	return out, truncated, nil
}

func (s *Service) ListIstioDestinationRules(ctx context.Context, namespace string) ([]IstioDestinationRule, bool, error) {
	items, truncated, err := s.listIstio(ctx, IstioDestinationRuleGVR, namespace)
	if err != nil {
		return nil, false, err
	}
	out := make([]IstioDestinationRule, 0, len(items))
	for i := range items {
		out = append(out, toDestinationRule(&items[i]))
	}
	return out, truncated, nil
}

func (s *Service) ListIstioAuthorizationPolicies(ctx context.Context, namespace string) ([]IstioAuthorizationPolicy, bool, error) {
	items, truncated, err := s.listIstio(ctx, IstioAuthorizationPolicyGVR, namespace)
	if err != nil {
		return nil, false, err
	}
	out := make([]IstioAuthorizationPolicy, 0, len(items))
	for i := range items {
		out = append(out, toAuthorizationPolicy(&items[i]))
	}
	return out, truncated, nil
}

func toVirtualService(obj *unstructured.Unstructured) IstioVirtualService {
	spec := nestedMap(obj.Object, "spec")
	out := IstioVirtualService{
		Name:      obj.GetName(),
		Namespace: obj.GetNamespace(),
		Hosts:     capStrings(nestedStrings(spec, "hosts")),
		Gateways:  capStrings(nestedStrings(spec, "gateways")),
		Age:       age(obj.GetCreationTimestamp().Time),
	}
	out.TCPRouteCount = len(nestedSlice(spec, "tcp"))
	out.TLSRouteCount = len(nestedSlice(spec, "tls"))
	routes, truncated := capSlice(nestedSlice(spec, "http"), MaxNestedItems)
	out.RoutesTruncated = truncated
	for _, raw := range routes {
		route, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		entry := IstioHTTPRoute{
			Name:    capString(nestedString(route, "name")),
			Timeout: nestedString(route, "timeout"),
		}
		matches, _ := capSlice(nestedSlice(route, "match"), MaxNestedItems)
		for _, rawMatch := range matches {
			if m, ok := rawMatch.(map[string]any); ok {
				entry.Match = append(entry.Match, summarizeHTTPMatch(m))
			}
		}
		dests, _ := capSlice(nestedSlice(route, "route"), MaxNestedItems)
		for _, rawDest := range dests {
			d, ok := rawDest.(map[string]any)
			if !ok {
				continue
			}
			dest := nestedMap(d, "destination")
			entry.Destinations = append(entry.Destinations, IstioDestination{
				Host:   capString(nestedString(dest, "host")),
				Subset: nestedString(dest, "subset"),
				Port:   nestedInt(nestedMap(dest, "port"), "number"),
				Weight: nestedInt(d, "weight"),
			})
		}
		if retries := nestedMap(route, "retries"); retries != nil {
			entry.Retries = &IstioRetries{
				Attempts:      nestedInt(retries, "attempts"),
				PerTryTimeout: nestedString(retries, "perTryTimeout"),
				RetryOn:       capString(nestedString(retries, "retryOn")),
			}
		}
		fault := nestedMap(route, "fault")
		if delay := nestedMap(fault, "delay"); delay != nil {
			entry.FaultDelay = &IstioFaultDelay{
				FixedDelay: nestedString(delay, "fixedDelay"),
				Percentage: faultPercentage(delay),
			}
		}
		if abort := nestedMap(fault, "abort"); abort != nil {
			entry.FaultAbort = &IstioFaultAbort{
				HTTPStatus: nestedInt(abort, "httpStatus"),
				GRPCStatus: nestedString(abort, "grpcStatus"),
				Percentage: faultPercentage(abort),
			}
		}
		entry.Redirect = nestedMap(route, "redirect") != nil
		entry.DirectResponseStatus = nestedInt(nestedMap(route, "directResponse"), "status")
		out.HTTPRoutes = append(out.HTTPRoutes, entry)
	}
	return out
}

// faultPercentage returns the injected percentage. When it is unset Istio
// applies the fault to 100% of requests.
func faultPercentage(fault map[string]any) float64 {
	if pct := nestedMap(fault, "percentage"); pct != nil {
		if value, ok := pct["value"]; ok {
			return toFloat(value)
		}
	}
	if value, ok := fault["percent"]; ok {
		return toFloat(value)
	}
	return 100
}

func summarizeHTTPMatch(match map[string]any) string {
	summary := ""
	add := func(part string) {
		if summary != "" {
			summary += " "
		}
		summary += part
	}
	if name := nestedString(match, "name"); name != "" {
		add("name=" + name)
	}
	for _, field := range []string{"uri", "authority", "method", "scheme"} {
		for _, kind := range []string{"exact", "prefix", "regex"} {
			if value := nestedString(nestedMap(match, field), kind); value != "" {
				add(field + " " + kind + "=" + value)
			}
		}
	}
	// Header names only: header values may carry user data or tokens.
	if headers := nestedMap(match, "headers"); len(headers) > 0 {
		add("headers=" + joinSortedKeys(headers))
	}
	if port := nestedInt(match, "port"); port != 0 {
		add(fmt.Sprintf("port=%d", port))
	}
	if gateways := nestedStrings(match, "gateways"); len(gateways) > 0 {
		add(fmt.Sprintf("gateways=%v", gateways))
	}
	if summary == "" {
		return "*"
	}
	return capString(summary)
}

func toDestinationRule(obj *unstructured.Unstructured) IstioDestinationRule {
	spec := nestedMap(obj.Object, "spec")
	out := IstioDestinationRule{
		Name:          obj.GetName(),
		Namespace:     obj.GetNamespace(),
		Host:          capString(nestedString(spec, "host")),
		ExportTo:      capStrings(nestedStrings(spec, "exportTo")),
		TrafficPolicy: toTrafficPolicy(nestedMap(spec, "trafficPolicy")),
		Age:           age(obj.GetCreationTimestamp().Time),
	}
	subsets, truncated := capSlice(nestedSlice(spec, "subsets"), MaxNestedItems)
	out.SubsetsTruncated = truncated
	for _, raw := range subsets {
		subset, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		out.Subsets = append(out.Subsets, IstioSubset{
			Name:          nestedString(subset, "name"),
			Labels:        nestedStringMap(subset, "labels"),
			TrafficPolicy: toTrafficPolicy(nestedMap(subset, "trafficPolicy")),
		})
	}
	return out
}

func toTrafficPolicy(policy map[string]any) *IstioTrafficPolicy {
	if len(policy) == 0 {
		return nil
	}
	out := &IstioTrafficPolicy{
		TLSMode:          nestedString(nestedMap(policy, "tls"), "mode"),
		ConnectionPool:   scalarTree(nestedMap(policy, "connectionPool"), 2),
		OutlierDetection: scalarTree(nestedMap(policy, "outlierDetection"), 1),
	}
	lb := nestedMap(policy, "loadBalancer")
	switch {
	case nestedString(lb, "simple") != "":
		out.LoadBalancer = nestedString(lb, "simple")
	case nestedMap(lb, "consistentHash") != nil:
		out.LoadBalancer = "CONSISTENT_HASH"
	}
	return out
}

func toAuthorizationPolicy(obj *unstructured.Unstructured) IstioAuthorizationPolicy {
	spec := nestedMap(obj.Object, "spec")
	action := nestedString(spec, "action")
	if action == "" {
		action = "ALLOW"
	}
	rawRules := nestedSlice(spec, "rules")
	out := IstioAuthorizationPolicy{
		Name:      obj.GetName(),
		Namespace: obj.GetNamespace(),
		Action:    action,
		Provider:  nestedString(nestedMap(spec, "provider"), "name"),
		Selector:  nestedStringMap(nestedMap(spec, "selector"), "matchLabels"),
		RuleCount: len(rawRules),
		Age:       age(obj.GetCreationTimestamp().Time),
	}
	refs := nestedSlice(spec, "targetRefs")
	if ref := nestedMap(spec, "targetRef"); ref != nil {
		refs = append(refs, any(ref))
	}
	refs, _ = capSlice(refs, MaxNestedItems)
	for _, raw := range refs {
		if ref, ok := raw.(map[string]any); ok {
			out.TargetRefs = append(out.TargetRefs, ObjectRefShort{Kind: nestedString(ref, "kind"), Name: nestedString(ref, "name")})
		}
	}
	rules, truncated := capSlice(rawRules, MaxNestedItems)
	out.RulesTruncated = truncated
	for _, raw := range rules {
		rule, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		entry := IstioAuthzRule{}
		for _, rawFrom := range nestedSlice(rule, "from") {
			source := nestedMap(asMap(rawFrom), "source")
			entry.FromPrincipals = append(entry.FromPrincipals, nestedStrings(source, "principals")...)
			entry.FromNamespaces = append(entry.FromNamespaces, nestedStrings(source, "namespaces")...)
			entry.FromIPBlocks = append(entry.FromIPBlocks, nestedStrings(source, "ipBlocks")...)
			for _, key := range []string{"notPrincipals", "notNamespaces", "notIpBlocks", "notRequestPrincipals", "notRemoteIpBlocks"} {
				if len(nestedStrings(source, key)) > 0 {
					entry.NotFrom = true
				}
			}
		}
		for _, rawTo := range nestedSlice(rule, "to") {
			operation := nestedMap(asMap(rawTo), "operation")
			entry.ToMethods = append(entry.ToMethods, nestedStrings(operation, "methods")...)
			entry.ToPaths = append(entry.ToPaths, nestedStrings(operation, "paths")...)
			entry.ToPorts = append(entry.ToPorts, nestedStrings(operation, "ports")...)
			entry.ToHosts = append(entry.ToHosts, nestedStrings(operation, "hosts")...)
			for _, key := range []string{"notMethods", "notPaths", "notPorts", "notHosts"} {
				if len(nestedStrings(operation, key)) > 0 {
					entry.NotTo = true
				}
			}
		}
		// Condition keys only: values can contain JWT claims or IPs.
		for _, rawWhen := range nestedSlice(rule, "when") {
			if key := nestedString(asMap(rawWhen), "key"); key != "" {
				entry.WhenKeys = append(entry.WhenKeys, key)
			}
		}
		entry.FromPrincipals = capStrings(entry.FromPrincipals)
		entry.FromNamespaces = capStrings(entry.FromNamespaces)
		entry.FromIPBlocks = capStrings(entry.FromIPBlocks)
		entry.ToMethods = capStrings(entry.ToMethods)
		entry.ToPaths = capStrings(entry.ToPaths)
		entry.ToPorts = capStrings(entry.ToPorts)
		entry.ToHosts = capStrings(entry.ToHosts)
		entry.WhenKeys = capStrings(entry.WhenKeys)
		out.Rules = append(out.Rules, entry)
	}
	switch {
	case action == "ALLOW" && out.RuleCount == 0:
		out.Effect = "denies all requests to selected workloads (ALLOW policy with no rules)"
	case action == "DENY" && out.RuleCount == 0:
		out.Effect = "no effect (DENY policy with no rules matches nothing)"
	case action == "DENY":
		out.Effect = "denies requests matching any rule"
	case action == "ALLOW":
		out.Effect = "allows only requests matching a rule; other requests to selected workloads are denied"
	}
	return out
}

// ---- unstructured helpers (tolerant of missing or mistyped fields) ----

func asMap(value any) map[string]any {
	m, _ := value.(map[string]any)
	return m
}

func nestedMap(obj map[string]any, key string) map[string]any {
	if obj == nil {
		return nil
	}
	return asMap(obj[key])
}

func nestedSlice(obj map[string]any, key string) []any {
	if obj == nil {
		return nil
	}
	s, _ := obj[key].([]any)
	return s
}

func nestedString(obj map[string]any, key string) string {
	if obj == nil {
		return ""
	}
	switch v := obj[key].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func nestedStrings(obj map[string]any, key string) []string {
	var out []string
	for _, item := range nestedSlice(obj, key) {
		switch v := item.(type) {
		case string:
			out = append(out, v)
		default:
			out = append(out, fmt.Sprint(v))
		}
	}
	return out
}

func nestedStringMap(obj map[string]any, key string) map[string]string {
	m := nestedMap(obj, key)
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = capString(s)
		}
	}
	return out
}

func nestedInt(obj map[string]any, key string) int64 {
	if obj == nil {
		return 0
	}
	return int64(toFloat(obj[key]))
}

func toFloat(value any) float64 {
	switch v := value.(type) {
	case int64:
		return float64(v)
	case int32:
		return float64(v)
	case int:
		return float64(v)
	case float64:
		return v
	case float32:
		return float64(v)
	}
	return 0
}

func capStrings(values []string) []string {
	values, _ = capSlice(values, MaxNestedItems)
	for i := range values {
		values[i] = capString(values[i])
	}
	return values
}

func joinSortedKeys(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := ""
	for i, k := range keys {
		if i > 0 {
			out += ","
		}
		out += k
	}
	return out
}

// scalarTree keeps only scalar leaves (numbers, strings, bools) up to depth
// nested maps, so connection-pool and outlier-detection settings are visible
// without echoing arbitrary nested structures.
func scalarTree(obj map[string]any, depth int) map[string]any {
	if len(obj) == 0 {
		return nil
	}
	out := map[string]any{}
	for k, v := range obj {
		switch value := v.(type) {
		case string:
			out[k] = capString(value)
		case bool, int64, int32, int, float64, float32:
			out[k] = value
		case map[string]any:
			if depth > 0 {
				if nested := scalarTree(value, depth-1); nested != nil {
					out[k] = nested
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
