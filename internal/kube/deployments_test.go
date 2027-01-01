package kube

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/utils/ptr"
)

func TestGetRolloutStatusComplete(t *testing.T) {
	tests := []struct {
		name    string
		desired int32
		status  appsv1.DeploymentStatus
		want    bool
	}{
		{"finished", 1, appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}, true},
		// The old pod keeps ready/available at the desired count while the new one crash-loops.
		{"new pod crash-looping during surge", 1, appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 2, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1, UnavailableReplicas: 1}, false},
		{"new pod not created yet", 1, appsv1.DeploymentStatus{ObservedGeneration: 2, Replicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}, false},
		{"generation not observed", 1, appsv1.DeploymentStatus{ObservedGeneration: 1, Replicas: 1, UpdatedReplicas: 1, ReadyReplicas: 1, AvailableReplicas: 1}, false},
		{"scaled to zero", 0, appsv1.DeploymentStatus{ObservedGeneration: 2}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := fake.NewSimpleClientset(&appsv1.Deployment{
				ObjectMeta: metav1.ObjectMeta{Name: "details-v1", Namespace: "demo", Generation: 2},
				Spec:       appsv1.DeploymentSpec{Replicas: ptr.To(tt.desired)},
				Status:     tt.status,
			})
			got, err := NewService(client).GetRolloutStatus(context.Background(), "demo", "details-v1")
			if err != nil {
				t.Fatal(err)
			}
			if got.Complete != tt.want {
				t.Fatalf("Complete = %v, want %v (%+v)", got.Complete, tt.want, got)
			}
		})
	}
}
