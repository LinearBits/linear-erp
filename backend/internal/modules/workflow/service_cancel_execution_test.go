package workflow

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// cancelPool answers the two statements of a cancel: the scoped UPDATE affects
// updated rows, and the follow-up existence check finds the run when visible.
type cancelPool struct {
	emptyPool
	updated int64
	visible bool
}

func (p cancelPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	if p.updated == 0 {
		return pgconn.NewCommandTag("UPDATE 0"), nil
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (p cancelPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return mockRow{scanFunc: func(...any) error {
		if !p.visible {
			return pgx.ErrNoRows
		}
		return nil
	}}
}

// Cancel used to stop the run in this process first and ask the repository
// afterwards. The repository is where tenant, company and private-workflow
// visibility are applied, so a caller it answered "not found" had already
// stopped the run: knowing an execution id was enough.
func TestCancelExecution_StopsTheRunOnlyAfterTheRowIsCancelled(t *testing.T) {
	cases := []struct {
		name          string
		pool          cancelPool
		wantCancelled bool
		wantNotFound  bool
	}{
		{name: "a run the caller cannot reach is left running", pool: cancelPool{}, wantNotFound: true},
		{name: "a run that already ended is not touched", pool: cancelPool{visible: true}},
		{name: "a running run the caller may cancel is stopped", pool: cancelPool{updated: 1, visible: true}, wantCancelled: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newUnitService()
			s.repo = NewRepository(tc.pool)
			runCtx, stopRun := context.WithCancel(context.Background())
			defer stopRun()
			s.cancels.Store("exec-1", stopRun)

			caller := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "manager"})
			cancelled, err := s.CancelExecution(caller, "exec-1")
			if cancelled != tc.wantCancelled || errors.Is(err, workflowrepo.NotFound()) != tc.wantNotFound || (err != nil && !tc.wantNotFound) {
				t.Fatalf("CancelExecution = %v, %v; want cancelled=%v notFound=%v", cancelled, err, tc.wantCancelled, tc.wantNotFound)
			}
			if stopped := runCtx.Err() != nil; stopped != tc.wantCancelled {
				t.Fatalf("in-process run stopped = %v, want %v", stopped, tc.wantCancelled)
			}
		})
	}
}
