//go:build integration

package http_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// pushService is where browsers fetch their notifications. slow ones do not
// answer until the test is over, gone ones were switched off.
type pushService struct {
	mu   sync.Mutex
	told []string
	over chan struct{}
}

func (p *pushService) RoundTrip(r *http.Request) (*http.Response, error) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	p.mu.Lock()
	p.told = append(p.told, name)
	p.mu.Unlock()
	status := http.StatusCreated
	switch {
	case strings.HasPrefix(name, "slow"):
		select {
		case <-p.over:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	case strings.HasPrefix(name, "gone"):
		status = http.StatusGone
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
}

func (p *pushService) names() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Sorted(slices.Values(p.told))
}

func (p *pushService) forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.told = nil
}

// wantTold waits for the browsers to be told, and a little for ones that must
// not be.
func (p *pushService) wantTold(t *testing.T, when string, want ...string) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); len(p.names()) < len(want) && time.Now().Before(deadline); {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if got := p.names(); !slices.Equal(got, want) {
		t.Fatalf("%s: told %v, want %v", when, got, want)
	}
}

// newPushedRestaurant is a paid restaurant that takes its orders in one branch,
// with a push service behind its staff's browsers.
func newPushedRestaurant(t *testing.T) (*paidRestaurant, *pushService) {
	t.Helper()
	p := newPaidRestaurant(t, "choice")
	p.save(map[string]any{"warehouse_id": testutil.SaleFixtureWarehouseID})
	pushes := &pushService{over: make(chan struct{})}
	t.Cleanup(func() { close(pushes.over) })
	p.orders.UsePushClient(&http.Client{Transport: pushes})
	return p, pushes
}

// browser switches alerts on for user at a till.
func (p *paidRestaurant) browser(user, register, name string) {
	p.t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		p.t.Fatal(err)
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	b64 := base64.RawURLEncoding
	ctx := tenant.WithScope(p.ctx, tenant.Scope{TenantID: p.tenantID, CompanyID: p.companyID, UserID: user, Role: "tenant_admin"})
	if _, err := p.ask(ctx, "subscribeOnlineOrderPush", map[string]any{
		"register_id": register, "endpoint": "https://push.example.com/" + name,
		"p256dh": b64.EncodeToString(key.PublicKey().Bytes()), "auth": b64.EncodeToString(secret),
	}); err != nil {
		p.t.Fatal(err)
	}
}

// staff are the people who may see online orders now, each with what they reach.
func (p *paidRestaurant) staff(people map[string]context.Context) {
	p.orderStaff = nil
	for user, ctx := range people {
		p.orderStaff = append(p.orderStaff, plugincaps.PermissionHolder{UserID: user, Ctx: ctx})
	}
}

// An order that is paid on the page reaches the browsers of the staff when the
// payment is kept, as one that is paid at the shop does when it is sent.
func TestOnlineOrderAlertsAfterItsPaymentIsKept(t *testing.T) {
	p, pushes := newPushedRestaurant(t)
	p.staff(map[string]context.Context{"cashier": p.till.scoped})
	p.browser("cashier", p.till.register, "till")

	p.place(p.meal("", false))
	pushes.wantTold(t, "paid at the shop", "till")
	pushes.forget()

	paid := p.place(p.meal("", true))
	pushes.wantTold(t, "not paid yet")
	p.paid(paid)
	pushes.wantTold(t, "paid online", "till")
	pushes.forget()

	// A payment that is not kept is no news.
	refused := p.place(p.meal("", true))
	session := p.checkout(refused)
	p.stripe.pay(session)
	*p.ledgerRefuse = true
	p.hooked(p.hook, p.secret, p.stripe.event("checkout.session.completed", session))
	*p.ledgerRefuse = false
	if got := p.column(refused, "paid_amount::float8"); got != "0" {
		t.Fatalf("the payment was kept: %s", got)
	}
	pushes.wantTold(t, "a payment that was not kept")
}

// Only staff who still see the order are told, at the tills of its branch, and a
// browser that does not answer holds nobody up.
func TestOnlineOrderAlertsReachWhoCanTakeIt(t *testing.T) {
	p, pushes := newPushedRestaurant(t)
	elsewhere := p.branch("Second branch")
	far, _ := p.secondTill(elsewhere)
	here := testutil.SaleFixtureWarehouseID
	p.staff(map[string]context.Context{"boss": p.till.scoped, "here": p.heldTo(here), "far": p.heldTo(elsewhere)})
	for i := range 6 {
		p.browser("boss", p.till.register, "slow-"+string(rune('a'+i)))
	}
	p.browser("boss", p.till.register, "gone")
	p.browser("boss", far, "boss-far")
	p.browser("here", p.till.register, "z-here")
	p.browser("far", p.till.register, "far-moved")
	p.browser("left", p.till.register, "left")
	// The browsers that answer are the last in line.
	p.exec(`UPDATE pos_push_subscriptions SET updated_at = now() - interval '1 hour' WHERE tenant_id = $1 AND endpoint LIKE '%/z-here'`, p.tenantID)

	p.place(p.meal("", false))
	pushes.wantTold(t, "a new order", "gone", "slow-a", "slow-b", "slow-c", "slow-d", "slow-e", "slow-f", "z-here")
	if n := p.text(`SELECT count(*)::text FROM pos_push_subscriptions WHERE tenant_id = $1 AND revoked_at IS NOT NULL AND endpoint LIKE '%/gone'`, p.tenantID); n != "1" {
		t.Fatal("a browser that was switched off is still told")
	}
}
