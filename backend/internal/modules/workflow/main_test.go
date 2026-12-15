package workflow

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	workflowplatform "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/platform"
	workflowservice "github.com/LinearBits/linear-erp/internal/modules/workflow/service"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// TestMain wires a real RBAC-backed AuthorizationPort into every package that
// holds package-level auth state (see handler_helpers.go, logic/platform, and
// service/permissions.go for the rationale), so unit tests that build a
// *Handler or *Service directly — without going through the plugin host —
// exercise real allow/deny decisions instead of the fail-closed Noop default.
func TestMain(m *testing.M) {
	authz := authztest.RealAuthorizationPort()
	SetAuthorizationPort(authz)
	workflowservice.SetAuthorizationPort(authz)
	workflowplatform.SetAuthorizationPort(authz)
	os.Exit(m.Run())
}

// emptyPool is a database with no rows: queries return nothing and single-row
// reads return pgx.ErrNoRows.
type emptyPool struct{}

func (emptyPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &sliceRows{done: true}, nil
}
func (emptyPool) QueryRow(context.Context, string, ...any) pgx.Row {
	return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
}
func (emptyPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (emptyPool) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("emptyPool: no transactions")
}
func (emptyPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return emptyPool{}.Begin(ctx)
}

// emptyRepo is a workflow repository over a database with no rows.
func emptyRepo() *Repository { return NewRepository(emptyPool{}) }

// newUnitService is a Service over an empty database, without the background
// process worker that NewService starts.
func newUnitService() *Service {
	s := &Service{
		repo:    emptyRepo(),
		flagSvc: features.NewService(testutil.NewMockEntityRepository()),
		revs:    coderevision.NewStore(emptyPool{}, testutil.NoOpTxManager{}),
	}
	s.logic = logicsvc.NewService(logicRepoAdapter{repo: s.repo}, newLogicHooks(s))
	return s
}
