package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/suites"
	"github.com/LinearBits/linear-erp/internal/suites/profile"
)

// TestPluginHostFromRegisteredManifests verifies that the manifests registered
// via active suite init() hooks form a valid graph: dependencies resolve,
// required capabilities are provided, there are no cycles, and intra-suite
// dependencies order cleanly.
func TestPluginHostFromRegisteredManifests(t *testing.T) {
	host, err := pluginkit.NewHost(pluginkit.All())
	if err != nil {
		t.Fatalf("plugin host failed on registered manifests: %v", err)
	}

	if _, ok := host.Get("auth"); !ok {
		t.Fatal("expected kernel plugin auth to be registered")
	}

	order := host.Order()
	t.Logf("plugin startup order (%d): %v", len(order), order)

	if profile.HasSuite(suites.SuiteCommerce) {
		posIdx := indexOf(order, "pos")
		if posIdx < 0 {
			t.Fatalf("pos not in order: %v", order)
		}
		salesIdx := indexOf(order, "sales")
		if salesIdx < 0 || salesIdx > posIdx {
			t.Fatalf("dependency sales (idx %d) must precede pos (idx %d): %v", salesIdx, posIdx, order)
		}
		if psi := indexOf(order, "pos_session"); psi < 0 || psi < posIdx {
			t.Fatalf("pos_session must order after pos: %v", order)
		}
	}

	if profile.HasSuite(suites.SuiteAutomation) {
		if wfIdx := indexOf(order, "workflow"); wfIdx < 0 {
			t.Fatalf("workflow missing from order: %v", order)
		}
	}

	// Every registered manifest must appear in the host startup order.
	orderSet := make(map[string]struct{}, len(order))
	for _, id := range order {
		orderSet[id] = struct{}{}
	}
	for _, m := range pluginkit.All() {
		if _, ok := orderSet[m.ID]; !ok {
			t.Errorf("expected plugin %q to be in order but it is missing: %v", m.ID, order)
		}
	}
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

// A write asks which modules are on while it holds a connection. It asks on
// that one: writes that each waited for a second could wait for each other.
func TestModuleSwitchesAreReadInTheTransactionOfTheirTenant(t *testing.T) {
	var asked []string
	at := func(name string) *mockPool {
		return &mockPool{queryFunc: func(context.Context, string, ...any) (pgx.Rows, error) {
			asked = append(asked, name)
			return nil, errors.New("enough")
		}}
	}
	reader := newTenantModuleReader(at("pool"))
	own := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	inTx := db.ContextWithTx(own, &mockTx{pool: at("transaction")})
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		tenant string
		want   string
	}{
		{"a write of the tenant", inTx, "t1", "transaction"},
		{"a write that asks about another tenant", inTx, "t2", "pool"},
		{"a request without a transaction", own, "t1", "pool"},
	} {
		asked = nil
		_, _ = reader.EnabledPlugins(tc.ctx, tc.tenant)
		_, _ = reader.CompanyEnabledPlugins(tc.ctx, tc.tenant, "c1")
		if !slices.Equal(asked, []string{tc.want, tc.want}) {
			t.Errorf("%s: asked %v, want the %s", tc.name, asked, tc.want)
		}
	}
}
