//go:build integration

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// Somebody a rule of the company keeps does not hold the others up, and the
// night did not fail because of them, as it does when something is broken.
func TestTheNightDoesNotFailWhenARuleKeepsSomebody(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := &EmploymentDayJob{pool: testutil.OpenIntegrationPool(t, ctx)}
	kept := apperr.Validation("Bakers stay.").WithDetails(map[string]any{rulehooks.RefusedBy: "record.employee.status"})
	for name, tc := range map[string]struct {
		refusal error
		failed  bool
	}{"kept by a rule": {errors.Join(kept, nil), false}, "broken": {errors.New("connection lost"), true}} {
		t.Run(name, func(t *testing.T) {
			var seen []string
			done, err := job.each(ctx, time.Now(), "end employment", `SELECT 'tenant', 'company', person, '', $1::date - 5, '' FROM unnest(ARRAY['baker', 'seller']) AS person`, false,
				func(_ context.Context, d dueEmployment) error {
					if seen = append(seen, d.employeeID); d.employeeID == "baker" {
						return tc.refusal
					}
					return nil
				})
			if done != 1 || len(seen) != 2 || (err != nil) != tc.failed {
				t.Fatalf("%d of %v done, %v", done, seen, err)
			}
		})
	}
}
