package kube

import "strconv"

// Response-size limits for the list commands added for EndpointSlices, HPAs
// and Istio resources. They mirror the existing approach (describe_pod caps
// events at 20, logs are capped by MaxLogBytes) so one command never produces
// a gateway message close to the 4 MB WebSocket read limit.
const (
	// MaxListItems is the maximum number of objects returned per namespace.
	MaxListItems = 100
	// MaxEndpointsPerSlice caps the endpoints reported for one EndpointSlice.
	MaxEndpointsPerSlice = 100
	// MaxNestedItems caps nested arrays (routes, rules, subsets, metrics).
	MaxNestedItems = 20
	// MaxStringLen caps free-form strings such as condition messages.
	MaxStringLen = 512
)

func capString(value string) string {
	if len(value) <= MaxStringLen {
		return value
	}
	return value[:MaxStringLen] + "…"
}

func capSlice[T any](items []T, limit int) ([]T, bool) {
	if len(items) <= limit {
		return items, false
	}
	return items[:limit], true
}

func itoa32(value int32) string {
	return strconv.FormatInt(int64(value), 10)
}
