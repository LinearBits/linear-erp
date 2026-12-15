package repository

import (
	"context"
	"testing"
)

func TestEnqueueDeliveries_EmptyIsNoop(t *testing.T) {
	r := &Repository{}
	if err := r.EnqueueDeliveries(context.Background(), nil); err != nil {
		t.Fatalf("EnqueueDeliveries empty: %v", err)
	}
}
