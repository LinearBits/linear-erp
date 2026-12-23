//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	adaptershttp "github.com/LinearBits/linear-erp/internal/adapters/http"
	"github.com/LinearBits/linear-erp/internal/adapters/outbox"
	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/customers/accountsport"
	customersservice "github.com/LinearBits/linear-erp/internal/modules/customers/service"
	loyaltymodule "github.com/LinearBits/linear-erp/internal/modules/loyalty"
	loyaltyrepo "github.com/LinearBits/linear-erp/internal/modules/loyalty/repository"
	loyaltyservice "github.com/LinearBits/linear-erp/internal/modules/loyalty/service"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/extensions"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

// loyaltyExtensionIT is entityRolesIT with the loyalty module extending the
// customer record, switched on and off by loyaltyOn.
type loyaltyExtensionIT struct {
	*entityRolesIT
	bus        *events.Bus
	loyaltyOn  atomic.Bool
	extensions *extensions.Registry
	points     interface {
		TakeBackPoints(ctx context.Context, tenantID, customerID string, points float64, referenceType, referenceID string) error
	}
}

func newLoyaltyExtensionIT(ctx context.Context, t *testing.T) *loyaltyExtensionIT {
	t.Helper()
	f := &loyaltyExtensionIT{entityRolesIT: newEntityRolesIT(ctx, t), bus: events.NewBus()}
	f.loyaltyOn.Store(true)
	t.Cleanup(func() {
		for _, table := range []string{"loyalty_ledgers", "loyalty_accounts", "loyalty_programs", "entity_revisions", "audit_logs", "customers"} {
			_, _ = f.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, f.tenantID)
		}
	})
	enabled := func(_ context.Context, _, module string) (bool, error) {
		return module != "loyalty" || f.loyaltyOn.Load(), nil
	}
	f.extensions = extensions.NewRegistry(enabled)

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(f.db))
	txMgr := typedrepo.NewTxManager(f.db)
	deps := httpTestDepsWith(crudPort, pluginkit.ServiceDeps{
		Config: testutil.Config(), TxMgr: txMgr, DB: f.db, PluginEnabled: enabled, Extensions: f.extensions,
	})
	points := loyaltyservice.NewService(deps, loyaltyrepo.NewPostgresRepository(f.db, accountsport.New(f.db)))
	f.points = points
	module := loyaltymodule.NewModule(deps, points, loyaltyservice.NewDomain(deps))
	if err := f.extensions.Register("loyalty", module.Manifest().Extends, module.RecordHooks()); err != nil {
		t.Fatal(err)
	}
	module.RegisterSubscribers(f.bus)

	registry := crud.NewServiceRegistry()
	registry.Register("Customer", customersservice.NewService(deps))
	f.entities = adaptershttp.NewEntityHandler(crudPort, txMgr, nil, outbox.NewPostgresOutbox(f.db), authztest.RealAuthorizationPort()).
		WithRegistry(registry).Routes()
	return f
}

func (f *loyaltyExtensionIT) program(ctx context.Context, t *testing.T, tenantID, companyID, status string, welcome float64, block bool) {
	t.Helper()
	f.exec(ctx, t, `INSERT INTO loyalty_programs (id, tenant_id, company_id, name, status, is_active, points_per_unit, redemption_rate, welcome_points, block_archive_with_points)
		VALUES ($1, $2, $3, 'Points', $4, $4 = 'active', 1, 0.01, $5, $6)`, uuid.NewString(), tenantID, companyID, status, welcome, block)
}

func (f *loyaltyExtensionIT) addCustomer(t *testing.T, name string) string {
	t.Helper()
	return dataOf[struct {
		ID string `json:"id"`
	}](t, f.post(t, customFieldOwner, "/Customer", map[string]any{"full_name": name})).ID
}

// held returns the points on the account, on the customer's copy, and the
// number of ledger rows.
func (f *loyaltyExtensionIT) held(ctx context.Context, t *testing.T, id string) (account, copied float64, entries int) {
	t.Helper()
	if err := f.db.QueryRow(ctx, `
		SELECT COALESCE((SELECT SUM(total_points) FROM loyalty_accounts WHERE customer_id = c.id), 0),
			COALESCE(c.loyalty_points, 0), (SELECT COUNT(*) FROM loyalty_ledgers WHERE customer_id = c.id)
		FROM customers c WHERE c.id = $1`, id).Scan(&account, &copied, &entries); err != nil {
		t.Fatal(err)
	}
	return account, copied, entries
}

func (f *loyaltyExtensionIT) wantHeld(ctx context.Context, t *testing.T, id string, points float64, entries int) {
	t.Helper()
	if account, copied, n := f.held(ctx, t, id); account != points || copied != points || n != entries {
		t.Fatalf("account %v, customer %v, %d ledger rows; want %v points and %d rows", account, copied, n, points, entries)
	}
}

func (f *loyaltyExtensionIT) archived(ctx context.Context, t *testing.T, id string) bool {
	t.Helper()
	var archived bool
	if err := f.db.QueryRow(ctx, `SELECT archived FROM customers WHERE id = $1`, id).Scan(&archived); err != nil {
		t.Fatal(err)
	}
	return archived
}

func (f *loyaltyExtensionIT) scoped(ctx context.Context) context.Context {
	return tenant.WithScope(ctx, tenant.Scope{TenantID: f.tenantID, CompanyID: f.companyID, UserID: "it-owner", Role: "tenant_admin"})
}

func (f *loyaltyExtensionIT) deliverCreated(ctx context.Context, id string) bool {
	ok, _ := f.bus.PublishSkipping(ctx, events.Event{
		Type: events.CustomerCreated, TenantID: f.tenantID, CompanyID: f.companyID, EntityID: id, Payload: map[string]any{"id": id},
	}, nil)
	return ok
}

func TestLoyaltyExtendsTheCustomerRecordIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	t.Run("a program that asks for nothing changes nothing", func(t *testing.T) {
		f := newLoyaltyExtensionIT(ctx, t)
		f.program(ctx, t, f.tenantID, f.companyID, "active", 0, false)
		id := f.addCustomer(t, "Plain")
		f.wantHeld(ctx, t, id, 0, 0)
		f.exec(ctx, t, `INSERT INTO loyalty_accounts (id, tenant_id, company_id, customer_id, status, total_points, total_earned) VALUES ($1, $2, $3, $4, 'active', 10, 10)`,
			uuid.NewString(), f.tenantID, f.companyID, id)
		if resp := f.post(t, customFieldOwner, "/Customer/"+id+"/archive", nil); resp.Code != http.StatusOK || !f.archived(ctx, t, id) {
			t.Fatalf("archive: %d %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("welcome points are given once, however often they are asked for", func(t *testing.T) {
		f := newLoyaltyExtensionIT(ctx, t)
		if resp := f.post(t, customFieldOwner, "/LoyaltyProgram", map[string]any{
			"name": "Points", "status": "active", "is_active": true, "points_per_unit": 1, "redemption_rate": 0.01, "welcome_points": 50,
		}); resp.Code >= http.StatusBadRequest {
			t.Fatalf("add the program: %d %s", resp.Code, resp.Body.String())
		}
		id := f.addCustomer(t, "Sara")
		f.wantHeld(ctx, t, id, 50, 1)
		if !f.deliverCreated(ctx, id) || !f.deliverCreated(ctx, id) {
			t.Fatal("a repeated customer.created failed")
		}
		f.wantHeld(ctx, t, id, 50, 1)

		// The hook missed one: the event gives them, also when two deliveries race.
		f.loyaltyOn.Store(false)
		missed := f.addCustomer(t, "Omar")
		f.wantHeld(ctx, t, missed, 0, 0)
		f.loyaltyOn.Store(true)
		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() { f.deliverCreated(ctx, missed) })
		}
		wg.Wait()
		if !f.deliverCreated(ctx, missed) {
			t.Fatal("the outbox could not finish the event")
		}
		f.wantHeld(ctx, t, missed, 50, 1)
	})

	t.Run("a bulk create gives every customer theirs", func(t *testing.T) {
		f := newLoyaltyExtensionIT(ctx, t)
		f.program(ctx, t, f.tenantID, f.companyID, "active", 5, false)
		resp := f.post(t, customFieldOwner, "/Customer/bulk-create", map[string]any{
			"items": []map[string]any{{"full_name": "One"}, {"full_name": "Two"}},
		})
		if resp.Code >= http.StatusBadRequest {
			t.Fatalf("bulk create: %d %s", resp.Code, resp.Body.String())
		}
		var customers, points int
		if err := f.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(loyalty_points), 0)::int FROM customers WHERE tenant_id = $1`, f.tenantID).Scan(&customers, &points); err != nil {
			t.Fatal(err)
		}
		if customers != 2 || points != 10 {
			t.Fatalf("%d customers hold %d points", customers, points)
		}
	})

	t.Run("points keep a customer from being archived until they are gone", func(t *testing.T) {
		f := newLoyaltyExtensionIT(ctx, t)
		f.program(ctx, t, f.tenantID, f.companyID, "active", 50, true)
		id := f.addCustomer(t, "Sara")
		resp := f.post(t, customFieldOwner, "/Customer/"+id+"/archive", nil)
		var refusal struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(resp.Body.Bytes(), &refusal)
		if resp.Code != http.StatusConflict || !strings.HasPrefix(refusal.Error.Message, "This customer still has 50 loyalty points.") {
			t.Fatalf("archive: %d %s", resp.Code, resp.Body.String())
		}
		if f.archived(ctx, t, id) {
			t.Fatal("a refused archive was saved")
		}

		f.loyaltyOn.Store(false)
		if resp := f.post(t, customFieldOwner, "/Customer/"+id+"/archive", nil); resp.Code != http.StatusOK {
			t.Fatalf("archive with loyalty off: %d %s", resp.Code, resp.Body.String())
		}
		f.loyaltyOn.Store(true)
		if resp := f.post(t, customFieldOwner, "/Customer/"+id+"/restore", nil); resp.Code != http.StatusOK {
			t.Fatalf("restore: %d %s", resp.Code, resp.Body.String())
		}
		if err := f.points.TakeBackPoints(f.scoped(ctx), f.tenantID, id, 50, "correction", "it-1"); err != nil {
			t.Fatal(err)
		}
		if resp := f.post(t, customFieldOwner, "/Customer/"+id+"/archive", nil); resp.Code != http.StatusOK {
			t.Fatalf("archive without points: %d %s", resp.Code, resp.Body.String())
		}
	})

	t.Run("only the company's own active program counts", func(t *testing.T) {
		f := newLoyaltyExtensionIT(ctx, t)
		other := newLoyaltyExtensionIT(ctx, t)
		f.program(ctx, t, other.tenantID, other.companyID, "active", 50, true)
		f.program(ctx, t, f.tenantID, f.companyID, "draft", 70, true)
		f.wantHeld(ctx, t, f.addCustomer(t, "Here"), 0, 0)
		other.wantHeld(ctx, t, other.addCustomer(t, "There"), 50, 1)
	})
}

// A before hook works in the write's own transaction, and an after hook that
// fails leaves the saved record alone.
func TestExtensionHooksAndTheTransactionIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := newLoyaltyExtensionIT(ctx, t)
	before := extensions.Declaration{Entity: "customer", Point: extensions.Before}
	after := extensions.Declaration{Entity: "customer", Point: extensions.After}
	if err := f.extensions.Register("warranty", []extensions.Declaration{before, after}, []extensions.Hook{
		{Declaration: before, Run: func(ctx context.Context, w extensions.Write) error {
			if _, err := typedrepo.Querier(ctx, f.db).Exec(ctx,
				`INSERT INTO loyalty_programs (id, tenant_id, company_id, name, status, is_active) VALUES ($1, $2, $3, $4, 'draft', false)`,
				uuid.NewString(), f.tenantID, f.companyID, w.Values["full_name"]); err != nil {
				return err
			}
			if w.Values["full_name"] == "Refused" {
				return apperr.Validation("not this one")
			}
			return nil
		}},
		{Declaration: after, Run: func(context.Context, extensions.Write) error { panic("broken module") }},
	}); err != nil {
		t.Fatal(err)
	}

	if resp := f.post(t, customFieldOwner, "/Customer", map[string]any{"full_name": "Refused"}); resp.Code != http.StatusBadRequest && resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("refused create: %d %s", resp.Code, resp.Body.String())
	}
	f.addCustomer(t, "Kept")
	var programs, customers string
	if err := f.db.QueryRow(ctx, `SELECT
			(SELECT string_agg(name, ',') FROM loyalty_programs WHERE tenant_id = $1),
			(SELECT string_agg(full_name, ',') FROM customers WHERE tenant_id = $1)`, f.tenantID).Scan(&programs, &customers); err != nil {
		t.Fatal(err)
	}
	if programs != "Kept" || customers != "Kept" {
		t.Fatalf("saved %q beside %q; a refused write keeps neither", programs, customers)
	}
}
