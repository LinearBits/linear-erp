package onlinepay

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
)

func TestEnqueueRefundJobValidation(t *testing.T) {
	t.Parallel()
	if err := EnqueueRefundJob(context.Background(), nil, RefundJob{}); err == nil {
		t.Fatal("expected error when database handle is nil")
	}
}

func TestListAndRetryRefundJobWhenUnconfigured(t *testing.T) {
	t.Parallel()
	var s *Service
	list, err := s.ListRefundJobs(context.Background(), "")
	if err != nil || len(list) != 0 {
		t.Fatalf("expected empty list when unconfigured, got %+v err=%v", list, err)
	}
	if _, err := s.RetryRefundJob(context.Background(), "job-1"); err == nil {
		t.Fatal("expected unavailable error when unconfigured")
	}
	if err := s.ProcessRefundJobs(context.Background(), nil); err != nil {
		t.Fatalf("expected nil error for unconfigured ProcessRefundJobs, got %v", err)
	}
	_ = decimal.NewFromInt(1)
}
