package kube

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func TestPodLogQueryAndCoverage(t *testing.T) {
	since := int64(180)
	for _, tc := range []struct {
		name      string
		container string
		since     *int64
		query     string
		body      string
		tail      int64
		maxBytes  int64
		lines     int64
		limited   bool
		truncated bool
	}{
		{"default tail", "", &since, "sinceSeconds=10800&tailLines=200&timestamps=true", "2026-12-17T20:00:00.123Z line\n", 200, 100, 1, false, false},
		{"tail only", "app", nil, "container=app&tailLines=2", "one\ntwo\n", 2, 100, 2, true, false},
		{"completed sidecar", "sidecar", &since, "container=sidecar&sinceSeconds=10800&tailLines=2&timestamps=true", "2026-12-17T20:00:00Z line\n", 2, 100, 1, false, false},
		{"empty window", "app", &since, "container=app&sinceSeconds=10800&tailLines=2&timestamps=true", "", 2, 100, 0, false, false},
		{"byte cap", "", nil, "tailLines=2", "long line\nmore\n", 2, 5, 1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/v1/namespaces/dev/pods/batch/log" || r.URL.RawQuery != tc.query {
					t.Errorf("unexpected log request: %s", r.URL)
				}
				_, _ = fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			client, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			result, err := NewService(client).GetPodLogs(t.Context(), "dev", "batch", tc.container, tc.tail, tc.since, tc.maxBytes)
			if err != nil {
				t.Fatal(err)
			}
			if tc.since != nil && tc.lines > 0 {
				if result.Logs != "line\n" || result.Coverage.FirstTimestamp == nil ||
					result.Coverage.LastTimestamp == nil || result.Coverage.FirstTimestamp.Hour() != 20 {
					t.Fatalf("timestamp or returned line was lost: %+v", result)
				}
			}
			got := result.Coverage
			if got.ReturnedLines != tc.lines || got.LineLimitReached != tc.limited || got.ByteTruncated != tc.truncated || result.Truncated != tc.truncated {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}
