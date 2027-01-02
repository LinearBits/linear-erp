//go:build integration

package erp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// checkoutShop is one shop with a paired till, an open shift and a catalog
// that covers each kind of sale line. labels names its rows in snapshots.
type checkoutShop struct {
	t          *testing.T
	rt         *Runtime
	pool       *pgxpool.Pool
	tracer     *checkoutTracer
	tenantID   string
	companyID  string
	registerID string
	sessionID  string
	token      string
	customerID string
	idPrefix   string
	remoteAddr string // the shop's own, as pairing a till is limited per address
	labels     map[string]string
	device     []*http.Cookie // the paired till's
	// permissions is what the last sign-in told the till the cashier may do.
	permissions string
}

// openCheckoutShop provisions the shop on the runtime production uses, over a
// pool whose statements tracer sees.
func openCheckoutShop(ctx context.Context, t *testing.T) *checkoutShop {
	t.Helper()
	return openCheckoutShopWithout(ctx, t)
}

func openCheckoutShopWithout(ctx context.Context, t *testing.T, disabledApps ...string) *checkoutShop {
	t.Helper()
	tracer := &checkoutTracer{}
	dsn := testutil.RequireIntegrationDB(t)
	cfg, err := pgxpool.ParseConfig(dsn)
	require.NoError(t, err)
	db.ApplyDefaultRuntimeParams(cfg.ConnConfig.RuntimeParams, 0)
	cfg.ConnConfig.Tracer = tracer
	// holdEventDelivery keeps the server's jobs waiting on their connections. The
	// default pool is one per processor, which on a small machine is all of them.
	cfg.MaxConns = max(cfg.MaxConns, 20)
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	s := &checkoutShop{t: t, rt: openIntegrationRuntimeOn(ctx, t, pool, dsn), pool: pool, tracer: tracer, idPrefix: uuid.NewString()[:24], labels: map[string]string{}}
	from := uuid.New()
	s.remoteAddr = fmt.Sprintf("10.%d.%d.%d:1234", from[0], from[1], from[2])

	email, profileID := uniqueEmail("checkout-owner"), uuid.NewString()
	s.exec(ctx, `INSERT INTO identity.users (id, email, display_name) VALUES ($1, $2, 'Checkout Owner')`, profileID, email)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM identity.users WHERE id = $1`, profileID) })
	rate, inclusive := 10.0, false
	ws, err := s.rt.ProvisionWorkspaceForPadUser(ctx, ProvisionWorkspaceRequest{
		ProfileID: profileID, Email: email, DisplayName: "Checkout Owner",
		StoreName: "Checkout Shop", Host: "checkout-" + strings.ToLower(uuid.NewString()[:6]),
		Currency: "USD", Timezone: "UTC", Country: "US",
		SalesTaxRate: &rate, PricesIncludeTax: &inclusive, OwnerPOSPIN: "9999",
	})
	require.NoError(t, err)
	s.tenantID, s.companyID = ws.TenantID, ws.CompanyID
	s.labels[ws.TenantID], s.labels[ws.CompanyID] = "tenant", "company"

	// Apps a shop turns on itself, for the whole tenant and for the company.
	s.exec(ctx, `INSERT INTO tenant_modules (id, tenant_id, company_id, module_id, module_code, enabled, status, subscription_type)
		SELECT gen_random_uuid()::text, $1::uuid, c.company_id, m.id, m.code, true, 'active', 'included'
		FROM modules m CROSS JOIN (VALUES ($2::text), (NULL)) c(company_id)
		WHERE m.code IN ('promotions', 'loyalty', 'tips', 'giftcards')
		ON CONFLICT DO NOTHING`, s.tenantID, s.companyID)
	s.exec(ctx, `UPDATE tenant_modules SET enabled = true, status = 'active' WHERE tenant_id = $1::uuid AND module_code IN ('promotions', 'loyalty', 'tips', 'giftcards')`, s.tenantID)
	s.seedCatalog(ctx)
	for _, app := range disabledApps {
		setTenantAppEnabled(ctx, t, pool, s.tenantID, app, false)
	}
	s.openTill(ctx, email, profileID)
	return s
}

func (s *checkoutShop) exec(ctx context.Context, sql string, args ...any) {
	s.t.Helper()
	_, err := s.pool.Exec(ctx, sql, args...)
	// A job of the running server may write the same row at that moment.
	for range 5 {
		if pgErr := (*pgconn.PgError)(nil); !errors.As(err, &pgErr) || pgErr.Code != "40001" {
			break
		}
		_, err = s.pool.Exec(ctx, sql, args...)
	}
	require.NoError(s.t, err, sql)
}

// id returns the shop's row id for a name. The ids of one shop always sort the
// same way, so locks taken in id order can be compared between runs.
func (s *checkoutShop) id(name string) string {
	sum := sha256.Sum256([]byte(name))
	id := s.idPrefix + hex.EncodeToString(sum[:6])
	s.labels[id] = name
	return id
}

func (s *checkoutShop) seedCatalog(ctx context.Context) {
	s.exec(ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2::uuid, $3, 'Shop floor', 'WH-CO', true)`,
		s.id("warehouse"), s.tenantID, s.companyID)
	s.registerID = s.id("register")
	s.exec(ctx, `INSERT INTO registers (id, tenant_id, company_id, warehouse_id, name, code, is_active, status) VALUES ($1, $2::uuid, $3, $4, 'Till 1', 'REG-CO', true, 'active')`,
		s.registerID, s.tenantID, s.companyID, s.id("warehouse"))
	product := func(n int, extra string) string {
		name := fmt.Sprintf("product-%02d", n)
		s.exec(ctx, `
			INSERT INTO products (id, tenant_id, company_id, name, sku, price, cost_price, track_inventory, allow_negative_stock, min_price)
			VALUES ($1, $2::uuid, $3, $4, $5, $6, 4, true, false, 5)`,
			s.id(name), s.tenantID, s.companyID, "Checkout "+name, "CO-"+name, 10+n)
		if extra != "" {
			s.exec(ctx, `UPDATE products SET `+extra+` WHERE id = $1`, s.id(name))
		}
		return s.id(name)
	}
	stock := func(name, productID, variantID string) {
		s.exec(ctx, `
			INSERT INTO stock_levels (id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, quantity_on_hand, quantity_available)
			VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''), $6, 100000, 100000)`,
			s.id("stock-"+name), s.tenantID, s.companyID, productID, variantID, s.id("warehouse"))
	}
	for n := 1; n <= 12; n++ {
		stock(fmt.Sprintf("%02d", n), product(n, ""), "")
	}
	shirt := product(13, "")
	for _, v := range []string{"variant-red", "variant-blue"} {
		s.exec(ctx, `INSERT INTO product_variants (id, tenant_id, company_id, product_id, name, sku, price, cost_price, allow_negative_stock, pricing_mode) VALUES ($1, $2::uuid, $3, $4, $5, $6, 30, 9, false, 'fixed')`,
			s.id(v), s.tenantID, s.companyID, shirt, v, "CO-"+v)
		stock(v, shirt, s.id(v))
	}
	serial := product(14, "track_serial_numbers = true")
	stock("14", serial, "")
	batch := product(15, "track_batches = true")
	stock("15", batch, "")
	s.exec(ctx, `INSERT INTO batches (id, tenant_id, company_id, product_id, batch_number, quantity, status) VALUES ($1, $2::uuid, $3, $4, 'LOT-1', 100000, 'active')`,
		s.id("batch"), s.tenantID, s.companyID, batch)
	s.exec(ctx, `INSERT INTO batch_stock (tenant_id, company_id, batch_id, warehouse_id, quantity) VALUES ($1::uuid, $2, $3, $4, 100000)`,
		s.tenantID, s.companyID, s.id("batch"), s.id("warehouse"))
	stock("16", product(16, ""), "")
	s.exec(ctx, `INSERT INTO pos_modifier_groups (id, tenant_id, company_id, name) VALUES ($1, $2::uuid, $3, 'Extras')`, s.id("modifier-group"), s.tenantID, s.companyID)
	s.exec(ctx, `INSERT INTO pos_modifier_options (id, tenant_id, company_id, group_id, name, price_delta) VALUES ($1, $2::uuid, $3, $4, 'Gift wrap', 2)`,
		s.id("modifier"), s.tenantID, s.companyID, s.id("modifier-group"))
	product(17, "track_inventory = false")
	stock("18", product(18, ""), "")

	s.exec(ctx, `INSERT INTO price_lists (id, tenant_id, company_id, name, currency, status, is_active, approval_status, raw_payload)
		VALUES ($1, $2::uuid, $3, 'Shelf offers', 'USD', 'active', true, 'approved', jsonb_build_object('priority', 1, 'items', jsonb_build_array(jsonb_build_object('product_id', $4::text, 'price', 20))))`,
		s.id("price-list"), s.tenantID, s.companyID, s.id("product-18"))
	s.exec(ctx, `INSERT INTO promotions (id, tenant_id, company_id, name, status, promotion_type, discount_value, applies_to, product_ids, max_uses)
		VALUES ($1, $2::uuid, $3, 'Ten off product 2', 'active', 'percentage', 10, 'products', jsonb_build_array($4::text), 100000)`,
		s.id("promotion"), s.tenantID, s.companyID, s.id("product-02"))

	s.customerID = s.id("customer")
	s.exec(ctx, `INSERT INTO customers (id, tenant_id, company_id, full_name, status, allow_credit, credit_limit, store_credit_balance) VALUES ($1, $2::uuid, $3, 'Regular Customer', 'active', true, 100000, 100000)`,
		s.customerID, s.tenantID, s.companyID)
	s.exec(ctx, `DELETE FROM loyalty_programs WHERE company_id = $1`, s.companyID)
	s.exec(ctx, `INSERT INTO loyalty_programs (id, tenant_id, company_id, name, points_per_unit, redemption_rate, status) VALUES ($1, $2::uuid, $3, 'Points', 1, 0.01, 'active')`,
		s.id("loyalty-program"), s.tenantID, s.companyID)
	s.exec(ctx, `INSERT INTO loyalty_accounts (id, tenant_id, company_id, customer_id, status, total_points, total_earned) VALUES ($1, $2::uuid, $3, $4, 'active', 1000000, 1000000)`,
		s.id("loyalty-account"), s.tenantID, s.companyID, s.customerID)
}

// addSerial registers one more unit of the serial-tracked product.
func (s *checkoutShop) addSerial(ctx context.Context) string {
	serial := "SN-" + uuid.NewString()
	s.labels[serial] = "serial"
	s.exec(ctx, `INSERT INTO serial_numbers (id, tenant_id, company_id, product_id, warehouse_id, serial, status) VALUES ($1, $2::uuid, $3, $4, $5, $6, 'available')`,
		uuid.NewString(), s.tenantID, s.companyID, s.id("product-14"), s.id("warehouse"), serial)
	return serial
}

// openTill pairs a terminal, signs a cashier in with their PIN and opens a shift.
func (s *checkoutShop) openTill(ctx context.Context, email, profileID string) {
	t := s.t
	t.Helper()
	owner := map[string]string{"X-Test-Pad-Email": email, "X-Test-Pad-Profile": profileID, "X-Tenant-ID": s.tenantID, "X-Company-ID": s.companyID}
	device := map[string]string{"X-POS-Device-Fingerprint": base64.StdEncoding.EncodeToString([]byte(`{"timezone_offset":0,"user_agent":"checkout-till"}`))}

	staff, _ := s.post(ctx, "/api/v1/functions/createPosStaff", owner, nil, map[string]any{
		"company_id": s.companyID, "full_name": "Cara Cashier", "pos_role": "cashier", "pin": "1111", "badge_id": "BADGE-CO",
		"allowed_warehouse_ids": []string{s.id("warehouse")},
	})
	userID, _ := staff["user_id"].(string)
	employeeID, _ := staff["employee_id"].(string)
	require.NotEmpty(t, userID)
	s.labels[userID], s.labels[employeeID] = "cashier-user", "cashier-employee"

	link, _ := s.post(ctx, "/api/v1/auth/device-link/generate", owner, nil, map[string]any{"register_id": s.registerID, "register_name": "Till 1", "method": "numeric"})
	code, _ := link["pairing_token"].(string)
	if display, ok := link["display"].(map[string]any); ok && code == "" {
		code, _ = display["numeric_code"].(string)
	}
	_, cookies := s.post(ctx, "/api/v1/public/auth/device-link/claim", device, nil, map[string]any{
		"pairing_token": strings.ReplaceAll(code, " ", ""),
		"fingerprint":   map[string]any{"timezone_offset": 0, "user_agent": "checkout-till"},
	})
	s.device = cookies
	s.signIn(ctx, userID)

	shift, _ := s.post(ctx, "/api/v1/functions/openPosSession", s.till(), nil, map[string]any{"register_id": s.registerID, "opening_balance": 100.0})
	session, _ := shift["session"].(map[string]any)
	s.sessionID, _ = session["id"].(string)
	require.NotEmpty(t, s.sessionID)
	s.labels[s.sessionID] = "session"
	number, _ := session["session_number"].(string)
	require.NotEmpty(t, number)
	s.labels[number] = "session-number"
}

// signIn signs the cashier in at the paired till with their PIN.
func (s *checkoutShop) signIn(ctx context.Context, userID string) {
	s.t.Helper()
	fingerprint := map[string]string{"X-POS-Device-Fingerprint": base64.StdEncoding.EncodeToString([]byte(`{"timezone_offset":0,"user_agent":"checkout-till"}`))}
	login, _ := s.post(ctx, "/api/v1/public/pos/sessions/cashier-login", fingerprint, s.device, map[string]any{"user_id": userID, "pin": "1111"})
	s.token, _ = login["session_token"].(string)
	require.NotEmpty(s.t, s.token)
	s.permissions = asJSON(s.t, login["effective_permissions"])
}

func (s *checkoutShop) till() map[string]string {
	return map[string]string{"Authorization": "Bearer " + s.token, "X-Tenant-ID": s.tenantID, "X-Company-ID": s.companyID}
}

func (s *checkoutShop) post(ctx context.Context, path string, headers map[string]string, cookies []*http.Cookie, body any) (map[string]any, []*http.Cookie) {
	s.t.Helper()
	raw, err := json.Marshal(body)
	require.NoError(s.t, err)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw)).WithContext(ctx)
	req.RemoteAddr = s.remoteAddr
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", testOrigin)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	s.rt.Handler().ServeHTTP(rec, req)
	require.Equal(s.t, http.StatusOK, rec.Code, "%s: %s", path, rec.Body.String())
	var parsed map[string]any
	require.NoError(s.t, json.Unmarshal(rec.Body.Bytes(), &parsed))
	for _, key := range []string{"data", "result"} {
		if inner, ok := parsed[key].(map[string]any); ok {
			return inner, rec.Result().Cookies()
		}
	}
	return parsed, rec.Result().Cookies()
}

type checkoutLine struct {
	item     map[string]any
	unit     int64
	qty      int64
	discount decimal.Decimal
}

// cart is a 20-line cart: plain products, one of them on two lines, variants,
// a serial, a batch, a modifier, an untracked product and a price-list price.
func (s *checkoutShop) cart(ctx context.Context) []checkoutLine {
	var lines []checkoutLine
	add := func(product string, unit, qty int64, extra map[string]any) {
		item := map[string]any{"product_id": s.id(product), "product_name": product, "quantity": qty, "unit_price": unit}
		for k, v := range extra {
			item[k] = v
		}
		lines = append(lines, checkoutLine{item: item, unit: unit, qty: qty})
	}
	// Descending ids of names, so the cart order is not the lock order.
	for n := 12; n >= 1; n-- {
		add(fmt.Sprintf("product-%02d", n), int64(10+n), int64(1+n%3), nil)
	}
	add("product-13", 30, 1, map[string]any{"variant_id": s.id("variant-red")})
	add("product-13", 30, 2, map[string]any{"variant_id": s.id("variant-blue")})
	add("product-14", 24, 1, map[string]any{"serial_numbers": []string{s.addSerial(ctx)}})
	add("product-15", 25, 2, map[string]any{"batches": []map[string]any{{"batch_number": "LOT-1", "quantity": 2}}})
	add("product-16", 28, 1, map[string]any{"modifier_option_ids": []string{s.id("modifier")}})
	add("product-17", 27, 1, nil)
	add("product-18", 20, 1, nil)
	add("product-01", 11, 1, nil)
	return lines
}

// saleBody is the checkout request the till sends for lines, at 10% tax on top.
func (s *checkoutShop) saleBody(lines []checkoutLine) (body map[string]any, total decimal.Decimal) {
	subtotal, discount, tax := decimal.Zero, decimal.Zero, decimal.Zero
	items := make([]map[string]any, 0, len(lines))
	for _, l := range lines {
		gross := decimal.NewFromInt(l.unit * l.qty)
		net := gross.Sub(l.discount)
		lineTax := net.Mul(decimal.RequireFromString("0.1")).Round(2)
		subtotal, discount, tax = subtotal.Add(gross), discount.Add(l.discount), tax.Add(lineTax)
		l.item["tax_total"], l.item["line_total"] = lineTax, net
		items = append(items, l.item)
	}
	total = subtotal.Sub(discount).Add(tax)
	return map[string]any{
		"register_id": s.registerID, "session_id": s.sessionID, "currency": "USD", "customer_name": "Walk-in customer",
		"subtotal": subtotal, "discount": discount, "tax": tax, "total": total,
		"idempotency_key": "checkout-" + uuid.NewString(), "items": items,
	}, total
}

func (s *checkoutShop) cashSale(ctx context.Context) map[string]any {
	body, total := s.saleBody(s.cart(ctx))
	body["payment_method"], body["amount_received"], body["change_given"] = "cash", total, 0
	return body
}

// edgeSale sells what the stock rules treat specially: units this cart holds
// (one line whole, one in part), items whose sale takes them to their reorder
// level (one counting its stock in another warehouse), one oversold and one
// with no stock row yet.
func (s *checkoutShop) edgeSale(ctx context.Context) map[string]any {
	stock := func(name string, onHand, reserved int) {
		s.exec(ctx, `UPDATE stock_levels SET quantity_on_hand = $2::numeric, quantity_reserved = $3::numeric, quantity_available = $2::numeric - $3::numeric WHERE id = $1`, s.id("stock-"+name), onHand, reserved)
	}
	hold := func(name, product, variant, reference string, quantity int) {
		s.exec(ctx, `INSERT INTO stock_reservations (id, tenant_id, company_id, product_id, product_variant_id, warehouse_id, quantity, status, reference_id, expires_at)
			VALUES ($1, $2::uuid, $3, $4, NULLIF($5, ''), $6, $7, 'active', $8, now() + interval '1 hour')`,
			s.id("hold-"+name), s.tenantID, s.companyID, s.id(product), variant, s.id("warehouse"), quantity, reference)
	}
	s.exec(ctx, `INSERT INTO warehouses (id, tenant_id, company_id, name, code, is_active) VALUES ($1, $2::uuid, $3, 'Back room', 'WH-BACK', true)`, s.id("back-room"), s.tenantID, s.companyID)
	s.exec(ctx, `INSERT INTO stock_levels (id, tenant_id, company_id, product_id, warehouse_id, quantity_on_hand, quantity_available) VALUES ($1, $2::uuid, $3, $4, $5, 4, 4)`,
		s.id("stock-back-04"), s.tenantID, s.companyID, s.id("product-04"), s.id("back-room"))
	s.exec(ctx, `INSERT INTO products (id, tenant_id, company_id, name, sku, price, cost_price, track_inventory, allow_negative_stock) VALUES ($1, $2::uuid, $3, 'Checkout product-19', 'CO-product-19', 29, 4, true, true)`,
		s.id("product-19"), s.tenantID, s.companyID)
	s.exec(ctx, `UPDATE products SET allow_negative_stock = true WHERE id = $1`, s.id("product-06"))
	s.exec(ctx, `UPDATE products SET reorder_level = 8 WHERE id = ANY($1)`, []string{s.id("product-04"), s.id("product-05")})
	s.exec(ctx, `UPDATE product_variants SET reorder_level = 5 WHERE id = $1`, s.id("variant-red"))
	stock("02", 100, 9)
	stock("04", 6, 0)
	stock("05", 100, 0)
	stock("06", 1, 0)
	stock("variant-red", 6, 2)
	stock("variant-blue", 100, 3)
	hold("02", "product-02", "", s.sessionID, 5)
	hold("02-other-cart", "product-02", "", uuid.NewString(), 4)
	hold("red", "product-13", s.id("variant-red"), s.sessionID, 2)
	hold("blue", "product-13", s.id("variant-blue"), s.sessionID, 3)

	line := func(product string, unit, qty int64, extra map[string]any) checkoutLine {
		item := map[string]any{"product_id": s.id(product), "product_name": product, "quantity": qty, "unit_price": unit}
		for k, v := range extra {
			item[k] = v
		}
		return checkoutLine{item: item, unit: unit, qty: qty}
	}
	body, total := s.saleBody([]checkoutLine{
		line("product-19", 29, 2, nil),
		line("product-06", 16, 3, nil),
		line("product-05", 15, 2, nil),
		line("product-04", 14, 3, nil),
		line("product-02", 12, 3, nil),
		line("product-13", 30, 2, map[string]any{"variant_id": s.id("variant-red")}),
		line("product-13", 30, 3, map[string]any{"variant_id": s.id("variant-blue")}),
		line("product-01", 11, 2, nil),
	})
	body["payment_method"], body["amount_received"], body["change_given"] = "cash", total, 0
	return body
}

// mixedSale is the cart for a known customer with a loyalty account: a
// promotion, store credit, card, cash and a tip, and points when asked for.
func (s *checkoutShop) mixedSale(ctx context.Context, points int64) map[string]any {
	lines := s.cart(ctx)
	for i := range lines {
		if lines[i].item["product_id"] == s.id("product-02") {
			lines[i].discount = decimal.NewFromInt(lines[i].unit * lines[i].qty).Div(decimal.NewFromInt(10))
		}
	}
	body, total := s.saleBody(lines)
	for _, l := range lines {
		delete(l.item, "discount_total")
	}
	tip := decimal.NewFromInt(3)
	value := decimal.NewFromInt(points).Div(decimal.NewFromInt(100))
	cash := total.Add(tip).Sub(value).Sub(decimal.NewFromInt(40 + 100))
	body["customer_id"], body["customer_name"] = s.customerID, "Regular Customer"
	body["payment_method"] = "split"
	body["applied_promotions"] = []map[string]any{{"promotion_id": s.id("promotion"), "promotion_name": "Ten off product 2", "discount": body["discount"]}}
	if points > 0 {
		body["loyalty_points_redeemed"], body["loyalty_discount"] = points, value
	}
	body["split_payments"] = []map[string]any{
		{"method": "store_credit", "amount": 40}, {"method": "card", "amount": 100}, {"method": "cash", "amount": cash.InexactFloat64()},
	}
	body["tip_amount"], body["amount_received"] = tip, total.Add(tip)
	return body
}

// checkout rings up body at the till and returns the sale's id with what the
// request sent to the database.
func (s *checkoutShop) checkout(ctx context.Context, body map[string]any) (string, []tracedStatement, int) {
	s.t.Helper()
	s.tracer.start()
	res, _ := s.post(context.WithValue(ctx, checkoutTraceKey{}, true), "/api/v1/functions/processSaleTransaction", s.till(), nil, body)
	statements, trips := s.tracer.stop()
	saleID, _ := res["sale_id"].(string)
	require.NotEmpty(s.t, saleID)
	s.labels[saleID] = "sale"
	return saleID, statements, trips
}
