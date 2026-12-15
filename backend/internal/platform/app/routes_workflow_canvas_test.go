//go:build !erp_custom || erp_automation

package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	workflowmodule "github.com/LinearBits/linear-erp/internal/modules/workflow"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// TestMountFeatureModuleRoutes_WorkflowCanvasDocuments ensures the canvas document
// list route is wired through mountFeatureModuleRoutes at the /api/v1 root
// (frontend calls GET /api/v1/workflow/{tenantId}/canvas/documents).
func TestMountFeatureModuleRoutes_WorkflowCanvasDocuments(t *testing.T) {
	host, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		t.Fatalf("plugin host: %v", err)
	}

	deps := depstest.New(crud.NewCRUDPort(testutil.NewMockEntityRepository()))
	deps.DB = unreachablePool{}
	deps.JWT = platformauth.NewJWTManager("test-secret-at-least-32-bytes-long", time.Hour)
	modRegistry := NewModuleRegistry()
	modRegistry.Register(workflowmodule.NewModule(deps))

	r := chi.NewRouter()
	if err := mountFeatureModuleRoutes(r, &authenticatedRouteDeps{
		moduleRegistry:         modRegistry,
		pluginHost:             host,
		pluginEnablementReader: nil,
	}); err != nil {
		t.Fatalf("mount feature module routes: %v", err)
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/workflow/3fe04af4-c111-55e1-950d-90b8d9fd3534/canvas/documents",
		nil,
	)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code == http.StatusNotFound {
		t.Fatalf("canvas/documents route not mounted under /workflow, got 404")
	}
}

// unreachablePool is a database every call to which fails.
type unreachablePool struct{}

var errUnreachablePool = errors.New("database unreachable")

type unreachableRow struct{}

func (unreachableRow) Scan(...any) error { return errUnreachablePool }

func (unreachablePool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errUnreachablePool
}
func (unreachablePool) QueryRow(context.Context, string, ...any) pgx.Row { return unreachableRow{} }
func (unreachablePool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errUnreachablePool
}
func (unreachablePool) Begin(context.Context) (pgx.Tx, error) { return nil, errUnreachablePool }
func (unreachablePool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errUnreachablePool
}
