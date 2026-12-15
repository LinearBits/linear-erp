package logging

import (
	"context"
	"errors"
	"fmt"
	"testing"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

func TestLogInfraErrorPreservesClassifiedFailures(t *testing.T) {
	for _, source := range []error{apperr.Validation("payment exceeds balance"), apperr.NotFound("Invoice", "missing"), apperr.Forbidden("company mismatch"), apperr.Conflict("already posted"), apperr.ServiceUnavailable("provider offline")} {
		t.Run(source.Error(), func(t *testing.T) {
			wrapped := fmt.Errorf("transaction failed: %w", source)
			got := LogInfraErrorAndReturn(context.Background(), "finance.payment.failed", "finance.service", "post", wrapped)
			if apperr.HTTPStatus(got) != apperr.HTTPStatus(source) {
				t.Fatalf("status changed from %d to %d: %v", apperr.HTTPStatus(source), apperr.HTTPStatus(got), got)
			}
			if !errors.Is(got, source) {
				t.Fatal("original classified error was lost")
			}
		})
	}
	source := errors.New("connection reset")
	got := LogInfraErrorAndReturn(context.Background(), "finance.payment.failed", "finance.service", "post", source)
	if apperr.HTTPStatus(got) != 500 || !errors.Is(got, source) {
		t.Fatalf("unclassified failure: %v", got)
	}
}
