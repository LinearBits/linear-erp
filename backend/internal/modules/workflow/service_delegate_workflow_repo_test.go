package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func TestFirstErr_ReturnsFirst(t *testing.T) {
	errB := errors.New("b")
	if got := firstErr(nil, errB, errors.New("c")); !errors.Is(got, errB) {
		t.Fatalf("got %v", got)
	}
	if firstErr(nil, nil) != nil {
		t.Fatal("expected nil")
	}
}

type secretsPool struct {
	delegateWorkflowPool
}

func (p *secretsPool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "FROM workflow_secrets") {
		return &sliceRows{scan: func(dest ...any) error {
			now := time.Now()
			*(dest[0].(*string)) = "sec-1"
			*(dest[1].(*string)) = "webhook"
			*(dest[2].(*time.Time)) = now
			*(dest[3].(*time.Time)) = now
			return nil
		}}, nil
	}
	return p.delegateWorkflowPool.Query(context.Background(), sql)
}

func TestWorkflowRepoAdapter_ListSecrets(t *testing.T) {
	crypto := NewSecretCrypto(testAppKey)
	repo := NewRepository(&secretsPool{})
	adapter := newWorkflowRepoAdapter(repo, crypto).(*workflowRepoAdapter)
	items, err := adapter.ListSecrets(extendedDelegateCtx())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != "webhook" {
		t.Fatalf("got %+v", items)
	}
}

func TestWorkflowRepoAdapter_GetWorkflow(t *testing.T) {
	repo := NewRepository(&delegateWorkflowPool{count: 1})
	adapter := newWorkflowRepoAdapter(repo, nil).(*workflowRepoAdapter)
	wf, err := adapter.GetWorkflow(extendedDelegateCtx(), "wf-1")
	if err != nil || wf == nil || wf.ID != "wf-1" {
		t.Fatalf("GetWorkflow: %+v err=%v", wf, err)
	}
}

func TestWorkflowRepoAdapter_SetEnabled(t *testing.T) {
	repo := NewRepository(&execWorkflowPool{})
	adapter := newWorkflowRepoAdapter(repo, nil).(*workflowRepoAdapter)
	if updatedAt, err := adapter.SetEnabled(extendedDelegateCtx(), "wf-1", true, nil); err != nil || updatedAt.IsZero() {
		t.Fatalf("SetEnabled updatedAt=%v err=%v", updatedAt, err)
	}
}

type execWorkflowPool struct {
	delegateWorkflowPool
}

func (p *execWorkflowPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "UPDATE workflows") {
		return mockRow{scanFunc: func(dest ...any) error {
			*(dest[0].(*time.Time)) = time.Now().UTC()
			return nil
		}}
	}
	return p.delegateWorkflowPool.QueryRow(ctx, sql, args...)
}

func (p *execWorkflowPool) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "UPDATE workflows") {
		return pgconn.NewCommandTag("UPDATE 1"), nil
	}
	return pgconn.NewCommandTag(""), nil
}

func TestClonePtrViaJSON_Secret(t *testing.T) {
	in := &Secret{ID: "s1", Name: "n"}
	out, err := clonePtrViaJSON[Secret, workflowsvc.Secret](in)
	if err != nil || out == nil || out.ID != "s1" {
		t.Fatalf("clonePtrViaJSON: %+v err=%v", out, err)
	}
	if out, err := clonePtrViaJSON[Secret, workflowsvc.Secret](nil); err != nil || out != nil {
		t.Fatalf("nil ptr: %+v err=%v", out, err)
	}
}
