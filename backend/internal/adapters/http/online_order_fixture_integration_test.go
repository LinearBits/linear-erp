//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	posmodule "github.com/LinearBits/linear-erp/internal/modules/pos"
	"github.com/LinearBits/linear-erp/internal/modules/pos/online"
	posrepo "github.com/LinearBits/linear-erp/internal/modules/pos/repository"
	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	salestypes "github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/callscope"
	"github.com/LinearBits/linear-erp/internal/platform/companytext"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/platform/textqueue"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
	"github.com/LinearBits/linear-erp/internal/testutil/mailbox"
	"github.com/LinearBits/linear-erp/internal/testutil/twiliofake"
)

// restaurant is a company with one open till, its table service on, and an
// ordering page: the pos module runs as in production, held to row security.
type restaurant struct {
	commsWorld // visit, exec and text
	till       tillFixture
	flags      map[string]bool
	posOff     bool
	guests     int                           // every guest has an address of their own
	holders    []string                      // who records payments, and is told about money that needs a look
	orderStaff []plugincaps.PermissionHolder // who sees online orders

	starters, mains        string // categories
	soup, burger, delivery string // products at 40, 100 and 15
	cheese, bacon          string // the burger's extras, at 10 and 20
	large                  string // the size every burger has, one of the two is asked for
	regular                string
	link                   string
	page                   map[string]any
}

type restaurantFlags struct{ r *restaurant }

func (f restaurantFlags) IsEnabled(_ context.Context, name string) bool { return f.r.flags[name] }

// restaurantAuth lets a cashier do everything but manage somebody else's till.
type restaurantAuth struct {
	permissiveIntegrationAuthPort
	told       *[]string
	orderStaff *[]plugincaps.PermissionHolder
}

func (a restaurantAuth) PermissionHolders(ctx context.Context, req plugincaps.AuthorizeRequest) ([]plugincaps.PermissionHolder, error) {
	if req.Resource == "pos" && a.orderStaff != nil {
		return *a.orderStaff, nil
	}
	if a.told == nil {
		return nil, plugincaps.ErrPermissionHoldersUnavailable
	}
	out := make([]plugincaps.PermissionHolder, len(*a.told))
	for i, user := range *a.told {
		out[i] = plugincaps.PermissionHolder{UserID: user, Ctx: ctx}
	}
	return out, nil
}

func (restaurantAuth) CheckPermission(ctx context.Context, resource, action string) error {
	if tenant.FromContext(ctx).Role == "cashier" && resource == "pos" && action == plugincaps.ActionAdmin {
		return apperr.Forbidden("a cashier runs their own till")
	}
	return nil
}

// newRestaurant opens the restaurant; with changes what its pos module is given.
func newRestaurant(t *testing.T, with ...func(*pluginkit.ServiceDeps)) *restaurant {
	t.Helper()
	till := newTillFixture(t)
	r := &restaurant{till: till, flags: map[string]bool{"pos_hospitality_mode": true}}
	r.commsWorld = commsWorld{
		t: t, db: till.db, app: testutil.OpenIntegrationRLSDBPool(t, till.ctx), ctx: till.ctx, tenantID: till.tenantID, companyID: till.companyID,
		now: time.Now().UTC().Truncate(time.Second), registry: functions.NewRegistry(),
		box: &mailbox.Box{}, twilio: &twiliofake.Twilio{},
	}
	features.RegisterCompanyFlags(restaurantFlags{r})
	t.Cleanup(func() { features.RegisterCompanyFlags(nil) })

	crudPort := crud.NewCRUDPort(repository.NewPostgresEntityRepository(r.app))
	config, tx, clock := testutil.Config(), typedrepo.NewTxManager(r.app), func() time.Time { return r.now }
	config.AppBaseURL = "https://shop.example.com"
	texts := companytext.New(config, r.app, audit.NullWriter{}, r.twilio).WithClock(clock)
	r.deps = depstest.Complete(pluginkit.ServiceDeps{
		CRUD: crudPort, Registry: newIntegrationRegistryAs(crudPort, restaurantAuth{told: &r.holders, orderStaff: &r.orderStaff}),
		Config: config, DB: r.app, TxMgr: tx, Clock: commsClock{&r.commsWorld},
		Mail: mailqueue.New(r.app, tx, r.box, clock), Texts: textqueue.New(r.app, tx, texts, clock), CompanyText: texts,
		PluginEnabled: func(context.Context, string, string) (bool, error) { return !r.posOff, nil },
	})
	r.deps.Registry.Register(plugincaps.CapOrderQuotes, till.services.sales)
	for _, change := range with {
		change(&r.deps)
	}
	module := posmodule.NewModule(posservice.NewService(r.deps, posrepo.NewRepository(r.app)), r.deps)
	module.RegisterFunctions(r.registry)
	module.RegisterCapabilities(r.deps.Registry, nil)
	open := chi.NewRouter()
	module.RegisterPublicRoutes(open)
	r.public = open
	r.registry.SetCallGuard(callscope.Guard(repository.NewPostgresEntityRepository(r.app)))
	orders, err := pluginkit.Resolve[plugincaps.OnlineOrderSalesPort](till.scoped, r.deps.Registry, plugincaps.CapOnlineOrders)
	if err != nil {
		t.Fatal(err)
	}
	till.services.deps.Registry.Register(plugincaps.CapOnlineOrders, orders)
	authcore.SetBranchRegisters(pluginkit.NewPort(r.deps.Registry, pluginkit.POSRegistersCapability).Resolve)
	t.Cleanup(func() { authcore.SetBranchRegisters(nil) })

	clean := func() {
		for _, table := range []string{"online_orders", "online_order_pages", "pos_push_subscriptions"} {
			if _, err := r.db.Exec(context.Background(), `DELETE FROM `+table+` WHERE tenant_id = $1`, r.tenantID); err != nil {
				t.Error(err)
			}
		}
	}
	clean()
	t.Cleanup(clean)
	r.menu()
	return r
}

func (r *restaurant) menu() {
	r.t.Helper()
	category := func(name string) string {
		id := uuid.NewString()
		r.exec(`INSERT INTO categories (id, tenant_id, company_id, name) VALUES ($1, $2, $3, $4)`, id, r.tenantID, r.companyID, name+" "+id)
		return id
	}
	r.starters, r.mains = category("Starters"), category("Mains")
	r.soup, r.burger, r.delivery = r.till.product(r.t, "Soup", 40), r.till.product(r.t, "Burger", 100), r.till.product(r.t, "Delivery", 15)
	r.exec(`UPDATE products SET category_id = $2 WHERE id = $1`, r.soup, r.starters)
	r.exec(`UPDATE products SET category_id = $2 WHERE id = $1`, r.burger, r.mains)
	size := r.group("Size", `{"selection_mode": "single", "required": true}`)
	r.regular, r.large = r.option(size, "Regular", 0), r.option(size, "Large", 30)
	extras := r.group("Extras", `{"selection_mode": "multiple", "max_select": 2}`)
	r.cheese, r.bacon = r.option(extras, "Cheese", 10), r.option(extras, "Bacon", 20)
	r.option(extras, "Egg", 5)

	hours := []map[string]any{}
	for day := range 7 {
		hours = append(hours, map[string]any{"day": day, "from": "00:00", "to": "24:00"})
	}
	r.page = map[string]any{
		"open": true, "takeaway": true, "delivery": true, "hours": hours, "prep_minutes": 20, "min_order": 0, "message": "Ring the bell.",
		"category_ids": []string{r.starters, r.mains}, "product_ids": []string{}, "sold_out_ids": []string{},
		"delivery_product_id": r.delivery, "warehouse_id": "",
	}
	r.link = r.save(nil)["link"].(string)
}

// group adds a modifier group on burgers.
func (r *restaurant) group(name, rules string) string {
	r.t.Helper()
	var spec struct {
		Mode     string `json:"selection_mode"`
		Required bool   `json:"required"`
		Min      int    `json:"min_select"`
		Max      *int   `json:"max_select"`
	}
	if err := json.Unmarshal([]byte(rules), &spec); err != nil {
		r.t.Fatal(err)
	}
	id := uuid.NewString()
	r.exec(`INSERT INTO pos_modifier_groups (id, tenant_id, company_id, name, selection_mode, required, min_select, max_select, product_ids)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, jsonb_build_array($9::text))`,
		id, r.tenantID, r.companyID, name, spec.Mode, spec.Required, spec.Min, spec.Max, r.burger)
	r.t.Cleanup(func() {
		r.exec(`DELETE FROM pos_modifier_options WHERE group_id = $1 AND tenant_id = $2 AND company_id = $3`, id, r.tenantID, r.companyID)
		r.exec(`DELETE FROM pos_modifier_groups WHERE id = $1 AND tenant_id = $2 AND company_id = $3`, id, r.tenantID, r.companyID)
	})
	return id
}

func (r *restaurant) option(group, name string, price int) string {
	r.t.Helper()
	id := uuid.NewString()
	r.exec(`INSERT INTO pos_modifier_options (id, tenant_id, company_id, group_id, name, price_delta) VALUES ($1, $2, $3, $4, $5, $6)`,
		id, r.tenantID, r.companyID, group, name, price)
	return id
}

// ask calls a function of the module as somebody at the till.
func (r *restaurant) ask(ctx context.Context, name string, body any) (map[string]any, error) {
	r.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		r.t.Fatal(err)
	}
	res, err := r.registry.Dispatch(ctx, name, raw)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if raw, err = json.Marshal(res); err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func (r *restaurant) do(name string, body any) map[string]any {
	r.t.Helper()
	out, err := r.ask(r.till.scoped, name, body)
	if err != nil {
		r.t.Fatalf("%s: %v", name, err)
	}
	return out
}

// save stores the page with some settings changed.
func (r *restaurant) save(change map[string]any) map[string]any {
	r.t.Helper()
	for key, value := range change {
		r.page[key] = value
	}
	return r.do("saveOnlineOrderPage", r.page)
}

// dish is quantity of a product with options.
func dish(product string, quantity int, options ...string) map[string]any {
	return map[string]any{"product_id": product, "quantity": quantity, "option_ids": append([]string{}, options...)}
}

func (r *restaurant) quote(orderType string, lines ...map[string]any) map[string]any {
	r.t.Helper()
	code, out, raw := r.visit("10.0.0.1", http.MethodPost, "/order-pages/"+r.link+"/quote", map[string]any{"order_type": orderType, "lines": lines})
	if code != http.StatusOK {
		r.t.Fatalf("quote: %d %s", code, raw)
	}
	return out
}

// basket is what a guest sends for lines at the price the page shows.
func (r *restaurant) basket(orderType string, lines ...map[string]any) map[string]any {
	r.t.Helper()
	id := uuid.NewString()
	return map[string]any{
		"order_type": orderType, "lines": lines, "total": r.quote(orderType, lines...)["total"],
		"name": "Nour Private", "phone": fmt.Sprintf("0100 %09d", time.Now().UnixNano()%1e9), "address": "12 Nile Street",
		"note": "Third floor", "request_id": id,
	}
}

func (r *restaurant) send(ip string, body map[string]any) (int, map[string]any, string) {
	r.t.Helper()
	return r.visit(ip, http.MethodPost, "/order-pages/"+r.link, body)
}

// placed is an order a guest just sent.
type placed struct{ id, number, token string }

func (r *restaurant) place(body map[string]any) placed {
	r.t.Helper()
	r.guests++
	code, out, raw := r.send(fmt.Sprintf("10.1.0.%d", r.guests), body)
	if code != http.StatusOK {
		r.t.Fatalf("order: %d %s", code, raw)
	}
	number := out["number"].(string)
	return placed{
		id:     r.text(`SELECT id FROM online_orders WHERE tenant_id = $1 AND company_id = $2 AND order_number = $3`, r.tenantID, r.companyID, number),
		number: number, token: out["token"].(string),
	}
}

func (r *restaurant) guest(token string) map[string]any {
	r.t.Helper()
	code, out, raw := r.visit("10.0.0.2", http.MethodPost, "/order-visits/view", map[string]any{"token": token})
	if code != http.StatusOK {
		r.t.Fatalf("the guest's page: %d %s", code, raw)
	}
	return out
}

func (r *restaurant) at(order placed) map[string]any {
	return map[string]any{"register_id": r.till.register, "session_id": r.till.session, "order_id": order.id}
}

func (r *restaurant) accept(order placed) map[string]any {
	r.t.Helper()
	body := r.at(order)
	body["minutes"] = 25
	return r.do("acceptOnlineOrder", body)
}

func (r *restaurant) status(order placed) string {
	r.t.Helper()
	return r.text(`SELECT status FROM online_orders WHERE id = $1`, order.id)
}

// sale rings the order up as the till does: its lines at its prices, paid in cash.
func (r *restaurant) sale(order placed) salestypes.ProcessSaleRequest {
	r.t.Helper()
	var lines []online.Line
	if err := json.Unmarshal([]byte(r.text(`SELECT lines::text FROM online_orders WHERE id = $1`, order.id)), &lines); err != nil {
		r.t.Fatal(err)
	}
	amount := func(column string) decimal.Decimal {
		return decimal.RequireFromString(r.text(`SELECT `+column+`::text FROM online_orders WHERE id = $1`, order.id))
	}
	req := r.till.cashSale(0)
	req.OnlineOrderID, req.OrderType = order.id, r.text(`SELECT order_type FROM online_orders WHERE id = $1`, order.id)
	for _, l := range lines {
		item := salestypes.ProcessSaleItem{
			ProductID: l.ProductID, VariantID: l.VariantID, Quantity: float64(l.Quantity),
			UnitPrice: decimal.NewFromFloat(l.Unit), LineTotal: decimal.NewFromFloat(l.Gross),
		}
		for _, m := range l.Modifiers {
			item.ModifierOptionIDs = append(item.ModifierOptionIDs, m.ID)
		}
		req.Items = append(req.Items, item)
	}
	req.Subtotal, req.Tax, req.Total = amount("subtotal"), amount("tax"), amount("total")
	if charge := amount("service_charge"); charge.IsPositive() {
		req.ServiceCharge = &charge
	}
	req.AmountReceived = req.Total
	return req
}

func (r *restaurant) sell(req salestypes.ProcessSaleRequest) (string, error) {
	res, err := r.till.services.sales.ProcessSaleTransaction(r.till.scoped, req)
	if err != nil {
		return "", err
	}
	return res.SaleID, nil
}

// secondTill opens another till, in warehouse.
func (r *restaurant) secondTill(warehouse string) (register, session string) {
	r.t.Helper()
	register, session = seedOpenRegisterSession(r.ctx, r.t, r.db, r.tenantID, r.companyID)
	r.exec(`UPDATE registers SET warehouse_id = $2 WHERE id = $1`, register, warehouse)
	return register, session
}

func (r *restaurant) branch(name string) string {
	r.t.Helper()
	id := uuid.NewString()
	r.exec(`INSERT INTO warehouses (id, tenant_id, company_id, name, code) VALUES ($1, $2, $3, $4, $5)`, id, r.tenantID, r.companyID, name, id[:8])
	return id
}

// heldTo is somebody whose role works in one branch only.
func (r *restaurant) heldTo(warehouse string) context.Context {
	scope := tenant.Scope{TenantID: r.tenantID, CompanyID: r.companyID, UserID: "it-branch-user", Role: "cashier"}
	scope.Held = tenant.Held([]string{warehouse}, nil)
	return tenant.WithScope(r.ctx, scope)
}
