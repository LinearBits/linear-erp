package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type txMarker struct{}

// approvalTx stands in for the database transaction: fn runs with a context
// that carries the marker, and the outcome is committed or rolled back.
type approvalTx struct {
	began, committed, rolledBack int
}

func (tx *approvalTx) run(ctx context.Context, fn func(context.Context) error) error {
	tx.began++
	if err := fn(context.WithValue(ctx, txMarker{}, tx)); err != nil {
		tx.rolledBack++
		return err
	}
	tx.committed++
	return nil
}

func inTx(ctx context.Context, tx *approvalTx) bool {
	got, _ := ctx.Value(txMarker{}).(*approvalTx)
	return got == tx
}

// notified records the workflows the scheduler was told about, and whether the
// transaction had committed by then.
type notified struct {
	tx          *approvalTx
	workflows   []string
	uncommitted int
}

func (n *notified) record(wf *wftypes.Workflow) {
	n.workflows = append(n.workflows, wf.ID)
	if n.tx.committed == 0 {
		n.uncommitted++
	}
}

// Approving a revision whose snapshot can no longer be applied (it fails
// validation, say) must not leave the revision published: the approval and
// the apply share one transaction, which rolls back.
func TestPublishAndApply_ApplyFailureRollsBackTheApproval(t *testing.T) {
	tx := &approvalTx{}
	scheduler := &notified{tx: tx}
	applyErr := errors.New("workflow contains a cycle")
	publishedInTx := false

	wf, err := publishAndApply(context.Background(), tx.run,
		func(ctx context.Context) (*coderevision.Revision, error) {
			publishedInTx = inTx(ctx, tx)
			return &coderevision.Revision{ID: "rev-1", Content: json.RawMessage(`{"name":"x"}`)}, nil
		},
		func(ctx context.Context, _ json.RawMessage) (*wftypes.Workflow, error) {
			if !inTx(ctx, tx) {
				t.Error("the revision was applied outside the approval's transaction")
			}
			return nil, applyErr
		},
		scheduler.record,
	)

	if !errors.Is(err, applyErr) {
		t.Fatalf("error = %v, want the apply failure", err)
	}
	if wf != nil {
		t.Fatalf("workflow = %v, want nothing applied", wf)
	}
	if !publishedInTx {
		t.Fatal("the revision was approved outside the transaction, so a failed apply cannot undo it")
	}
	if tx.began != 1 || tx.rolledBack != 1 || tx.committed != 0 {
		t.Fatalf("transaction = %+v, want one transaction that rolled back", *tx)
	}
	if len(scheduler.workflows) != 0 {
		t.Fatalf("the scheduler was told about %v although nothing was applied", scheduler.workflows)
	}
}

// The scheduler and the event listener are told about the applied workflow
// once, and only when the approval is durable.
func TestPublishAndApply_AppliesTheApprovedContentThenNotifies(t *testing.T) {
	tx := &approvalTx{}
	scheduler := &notified{tx: tx}
	content := json.RawMessage(`{"name":"Approved"}`)

	wf, err := publishAndApply(context.Background(), tx.run,
		func(context.Context) (*coderevision.Revision, error) {
			return &coderevision.Revision{ID: "rev-1", Content: content}, nil
		},
		func(_ context.Context, got json.RawMessage) (*wftypes.Workflow, error) {
			if string(got) != string(content) {
				t.Errorf("applied content = %s, want the approved snapshot %s", got, content)
			}
			return &wftypes.Workflow{ID: "wf-1", Name: "Approved"}, nil
		},
		scheduler.record,
	)
	if err != nil || wf == nil || wf.Name != "Approved" {
		t.Fatalf("wf = %+v err = %v, want the applied workflow", wf, err)
	}
	if tx.began != 1 || tx.committed != 1 || tx.rolledBack != 0 {
		t.Fatalf("transaction = %+v, want one committed transaction", *tx)
	}
	if len(scheduler.workflows) != 1 || scheduler.workflows[0] != "wf-1" {
		t.Fatalf("scheduler notifications = %v, want exactly one for wf-1", scheduler.workflows)
	}
	if scheduler.uncommitted != 0 {
		t.Fatal("the scheduler was told about the workflow before the approval committed")
	}
}

func TestPublishAndApply_RejectedApprovalAppliesNothing(t *testing.T) {
	tx := &approvalTx{}
	scheduler := &notified{tx: tx}
	denied := errors.New("approver must differ from submitter")

	_, err := publishAndApply(context.Background(), tx.run,
		func(context.Context) (*coderevision.Revision, error) { return nil, denied },
		func(context.Context, json.RawMessage) (*wftypes.Workflow, error) {
			t.Error("a revision that was not approved must not be applied")
			return nil, nil
		},
		scheduler.record,
	)
	if !errors.Is(err, denied) {
		t.Fatalf("err = %v, want the approval error", err)
	}
	if len(scheduler.workflows) != 0 {
		t.Fatalf("the scheduler was told about %v although the approval was refused", scheduler.workflows)
	}
}

// A commit that fails after the content was written rolls the workflow back.
// The scheduler must not have heard of the schedule that was never stored:
// nothing would correct it until the next reconcile.
func TestPublishAndApply_FailedCommitNotifiesNobody(t *testing.T) {
	tx := &approvalTx{}
	scheduler := &notified{tx: tx}
	commitErr := errors.New("commit failed")
	failingCommit := func(ctx context.Context, fn func(context.Context) error) error {
		if err := fn(ctx); err != nil {
			return err
		}
		return commitErr
	}
	wf, err := publishAndApply(context.Background(), failingCommit,
		func(context.Context) (*coderevision.Revision, error) { return &coderevision.Revision{}, nil },
		func(context.Context, json.RawMessage) (*wftypes.Workflow, error) {
			return &wftypes.Workflow{ID: "wf-1"}, nil
		},
		scheduler.record,
	)
	if !errors.Is(err, commitErr) || wf != nil {
		t.Fatalf("wf = %v err = %v, want no workflow and the commit error", wf, err)
	}
	if len(scheduler.workflows) != 0 {
		t.Fatalf("the scheduler was told about %v although the commit failed", scheduler.workflows)
	}
}

// updatableWorkflowPool holds one stored workflow and accepts its update.
type updatableWorkflowPool struct{ versionedWorkflowPool }

func (p *updatableWorkflowPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.execs = append(p.execs, sql)
	if strings.Contains(sql, "UPDATE workflows") {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return pgconn.NewCommandTag("DELETE 0"), nil
}

// The apply step of an approval runs inside the approval's transaction, which
// can still roll back: it writes the workflow and its trigger rows and must
// leave the scheduler alone. publishAndApply notifies after the commit.
func TestStoreWorkflowRevisionPayload_WritesWithoutNotifyingTheScheduler(t *testing.T) {
	pool := &updatableWorkflowPool{}
	svc := newDelegateTestHandler(t, txPool{pool}).svc()
	var told []string
	svc.onScheduleChange = func(workflowID, _, _, _ string, _ bool) { told = append(told, workflowID) }
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1", Role: "admin"})

	wf, err := svc.storeWorkflowRevisionPayload(ctx, "wf-1",
		json.RawMessage(`{"name":"Approved","trigger":"manual","nodes":[],"edges":[]}`))
	if err != nil {
		t.Fatalf("storeWorkflowRevisionPayload: %v", err)
	}
	if wf.Name != "Approved" || !pool.wrote("UPDATE workflows") || !pool.wrote("DELETE FROM workflow_scheduled_triggers") {
		t.Fatalf("workflow = %+v statements = %v, want the revision written with its trigger rows", wf, pool.execs)
	}
	if len(told) != 0 {
		t.Fatalf("the scheduler was told about %v inside the approval's transaction", told)
	}

	svc.notifyScheduleChange(wf)
	if len(told) != 1 || told[0] != "wf-1" {
		t.Fatalf("scheduler notifications after the commit step = %v, want one for wf-1", told)
	}
}
