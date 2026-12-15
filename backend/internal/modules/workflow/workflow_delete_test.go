package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// deleteRecordingPool holds one workflow and records every statement of a
// delete with its arguments. beginCount and committed show how many
// transactions the delete used and whether the last one was kept.
type deleteRecordingPool struct {
	emptyPool
	workflowExists bool
	failSecret     error

	execs      []recordedExec
	beginCount int
	committed  bool
}

type recordedExec struct {
	sql  string
	args []any
}

func (p *deleteRecordingPool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.execs = append(p.execs, recordedExec{sql, args})
	switch {
	case strings.Contains(sql, "UPDATE workflows SET deleted_at"):
		if !p.workflowExists {
			return pgconn.NewCommandTag("UPDATE 0"), nil
		}
		return pgconn.NewCommandTag("UPDATE 1"), nil
	case strings.Contains(sql, "DELETE FROM workflow_secrets"):
		return pgconn.NewCommandTag("DELETE 1"), p.failSecret
	}
	return pgconn.NewCommandTag("DELETE 0"), nil
}

func (p *deleteRecordingPool) Begin(context.Context) (pgx.Tx, error) {
	p.beginCount++
	p.committed = false
	return &deleteTx{passthroughTx: passthroughTx{db: p}, pool: p}, nil
}

func (p *deleteRecordingPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

type deleteTx struct {
	passthroughTx
	pool *deleteRecordingPool
}

func (t *deleteTx) Commit(context.Context) error {
	t.pool.committed = true
	return nil
}

func (p *deleteRecordingPool) secretDeletes() []recordedExec {
	var out []recordedExec
	for _, exec := range p.execs {
		if strings.Contains(exec.sql, "DELETE FROM workflow_secrets") {
			out = append(out, exec)
		}
	}
	return out
}

// Deleting a workflow left the signing secret of its webhook behind in
// workflow_secrets. The secret now goes with the workflow, in the same
// transaction as the row and its trigger bindings, scoped to the workflow's
// tenant and company.
func TestDeleteWorkflow_RemovesItsWebhookSigningSecret(t *testing.T) {
	pool := &deleteRecordingPool{workflowExists: true}
	repo := newWorkflowRepoAdapter(NewRepository(pool), nil)

	if err := repo.DeleteWorkflow(extendedDelegateCtx(), "wf-1"); err != nil {
		t.Fatalf("DeleteWorkflow: %v", err)
	}
	deleted := pool.secretDeletes()
	if len(deleted) != 1 {
		t.Fatalf("secret deletes = %d, want 1 (statements: %+v)", len(deleted), pool.execs)
	}
	wantArgs := []any{"t1", "c1", "trigger:webhook:wf-1"}
	if got := deleted[0].args; len(got) != 3 || got[0] != wantArgs[0] || got[1] != wantArgs[1] || got[2] != wantArgs[2] {
		t.Fatalf("secret delete args = %v, want %v", got, wantArgs)
	}
	if !strings.Contains(deleted[0].sql, "tenant_id = $1 AND company_id = $2 AND name = $3") {
		t.Fatalf("secret delete is not scoped by tenant, company and name: %s", deleted[0].sql)
	}
	if pool.beginCount != 1 || !pool.committed {
		t.Fatalf("transactions=%d committed=%v, want the whole delete in one committed transaction", pool.beginCount, pool.committed)
	}
}

func TestDeleteWorkflow_MissingWorkflowTouchesNoSecret(t *testing.T) {
	pool := &deleteRecordingPool{}
	repo := newWorkflowRepoAdapter(NewRepository(pool), nil)

	err := repo.DeleteWorkflow(extendedDelegateCtx(), "wf-404")
	if !apperr.IsNotFound(err) || !strings.Contains(err.Error(), "workflow not found") {
		t.Fatalf("err = %v, want workflow not found", err)
	}
	if len(pool.secretDeletes()) != 0 || pool.committed {
		t.Fatalf("a failed delete removed a secret or committed: %+v", pool.execs)
	}
}

// A secret that cannot be removed fails the delete as a whole: the workflow
// must not be reported deleted while its signing secret is still stored.
func TestDeleteWorkflow_FailsWhenTheSecretCannotBeRemoved(t *testing.T) {
	pool := &deleteRecordingPool{workflowExists: true, failSecret: errors.New("connection reset")}
	repo := newWorkflowRepoAdapter(NewRepository(pool), nil)

	if err := repo.DeleteWorkflow(extendedDelegateCtx(), "wf-1"); err == nil {
		t.Fatal("DeleteWorkflow succeeded although the secret was not removed")
	}
	if pool.committed {
		t.Fatal("the delete was committed without removing the secret")
	}
}

func TestDeleteTriggerSecret_RefusesCompanySecretNames(t *testing.T) {
	pool := &deleteRecordingPool{}
	if err := NewRepository(pool).DeleteTriggerSecret(extendedDelegateCtx(), "stripe_api_key"); err == nil {
		t.Fatal("a company secret was deleted through the trigger secret path")
	}
	if len(pool.execs) != 0 {
		t.Fatalf("statements ran: %+v", pool.execs)
	}
}
