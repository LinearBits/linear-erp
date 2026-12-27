// Package online is a restaurant's public ordering page: a guest with the
// company's link picks from the menu and sends an order for collection or
// delivery, without an account. The tills see it, accept or decline it, and
// take the money for it like for any other order, unless the guest paid by card
// on the page (pay.go): then the till's sale takes what they paid.
//
// The link is the only thing that names a company, and the page answers "not
// available" alike for a link that never existed, one that was replaced, a page
// that is switched off and a company whose tills do not serve tables. Prices
// are the server's own: the guest sends what they want and the total they were
// shown, never a price.
package online

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	posservice "github.com/LinearBits/linear-erp/internal/modules/pos/service"
	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/captcha"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/onlinepay"
	"github.com/LinearBits/linear-erp/internal/platform/openinghours"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	pluginID = "pos"
	// tableServiceFlag is Settings > POS "Table service": online orders go
	// through its kitchen tickets and order types.
	tableServiceFlag = "pos_hospitality_mode"

	maxMessage  = 500
	maxPrep     = 600
	maxChosen   = 500
	maxMinOrder = 1e9
	// soldOutUntil is how long after midnight something marked sold out today
	// still is: the evening of a restaurant ends after the day does.
	soldOutUntil = 4 * time.Hour
)

var errNoPage = apperr.NotFoundMsg("This ordering page is not available.")

// Till is what the point of sale does for an online order: it says who runs a
// till session, and makes the kitchen tickets.
type Till interface {
	AuthorizeSaleSession(ctx context.Context, sessionID string, queuedAt *time.Time) (plugincaps.SaleSession, error)
	FireKitchenTicket(ctx context.Context, req posservice.FireKitchenTicketRequest) (map[string]any, error)
	UpdateKitchenTicketStatus(ctx context.Context, req posservice.KitchenTicketStatusRequest) (map[string]any, error)
}

// Service is the ordering page and the orders it took.
type Service struct {
	deps      pluginkit.ServiceDeps
	till      Till
	auth      plugincaps.AuthorizationPort
	catalog   plugincaps.CatalogLookupPort
	inventory plugincaps.InventoryLookupPort
	quotes    pluginkit.Port[plugincaps.OrderQuotePort]
	deposits  pluginkit.Port[plugincaps.DepositHoldingPort]
	pay       *onlinepay.Service
	turnstile *captcha.Turnstile
	// pushClient is webpush's own when nil.
	pushClient *http.Client
}

const onlineOrderCaptchaAction = "online_order"

func onlineOrderCaptchaExpectations(cfg config.Config) captcha.Expectations {
	if cfg.AppEnv.IsLocal() {
		return captcha.Expectations{}
	}
	hosts := append([]string(nil), cfg.CORSOrigins...)
	if base := strings.TrimSpace(cfg.AppBaseURL); base != "" {
		hosts = append(hosts, base)
	}
	return captcha.Expectations{Action: onlineOrderCaptchaAction, Hostnames: hosts}
}

// New returns the ordering page over deps.
func New(deps pluginkit.ServiceDeps, till Till) *Service {
	var verifier *captcha.Turnstile
	if deps.Config.TurnstileSecret != "" {
		verifier = captcha.NewTurnstile(deps.Config.TurnstileSiteKey, deps.Config.TurnstileSecret).
			WithExpectations(onlineOrderCaptchaExpectations(deps.Config))
	}
	return &Service{
		deps: deps, till: till,
		auth:      pluginkit.AuthorizationFromRegistry(deps.Registry),
		catalog:   pluginkit.CatalogLookupFromRegistry(deps.Registry),
		inventory: pluginkit.InventoryLookupFromRegistry(deps.Registry),
		quotes:    pluginkit.NewPort(deps.Registry, pluginkit.OrderQuotesCapability),
		deposits:  pluginkit.NewPort(deps.Registry, pluginkit.DepositHoldingCapability),
		pay:       deps.OnlinePay,
		turnstile: verifier,
	}
}

// Page is a company's ordering page.
type Page struct {
	Link        string               `json:"link"`
	Open        bool                 `json:"open"`
	Takeaway    bool                 `json:"takeaway"`
	Delivery    bool                 `json:"delivery"`
	Hours       []openinghours.Hours `json:"hours"`
	PrepMinutes int                  `json:"prep_minutes"`
	MinOrder    float64              `json:"min_order"`
	Message     string               `json:"message"`
	// CategoryIDs and ProductIDs are what is on the menu, in this order.
	CategoryIDs []string `json:"category_ids"`
	ProductIDs  []string `json:"product_ids"`
	// SoldOutIDs are products on the menu that cannot be ordered today.
	SoldOutIDs []string `json:"sold_out_ids"`
	// DeliveryProductID is the product a delivery is charged with; empty for none.
	DeliveryProductID string `json:"delivery_product_id"`
	// WarehouseID is the branch whose tills get the orders; empty for every till.
	WarehouseID string `json:"warehouse_id"`
	// Payment is how guests pay: shop (at the shop or on delivery), choice (as
	// they like) or online (by card on the page only).
	Payment string `json:"payment"`
}

// PageSettings is the page as its settings screen reads it.
type PageSettings struct {
	Page
	// TableService: the tills serve tables (Settings > POS), without which the
	// page stays closed.
	TableService bool `json:"table_service"`
	// PayOnlineReady: the company can take its guests' payments on the page
	// (Settings > Online payments). Without it guests pay at the shop, and a
	// page that takes online payments only takes no orders.
	PayOnlineReady bool `json:"pay_online_ready"`
}

const pageColumns = `link_token, is_open, takeaway, delivery, hours, prep_minutes, min_order::float8, message, category_ids, product_ids,
	sold_out_ids, COALESCE(delivery_product_id, ''), COALESCE(warehouse_id, ''), payment`

// companyPage is the page of ctx's company, nil when it never had one. lock
// holds it for the caller's transaction, so orders on it come one at a time.
func (s *Service) companyPage(ctx context.Context, lock bool) (*Page, error) {
	scope := tenant.FromContext(ctx)
	q := `SELECT ` + pageColumns + `, sold_out_day FROM online_order_pages WHERE tenant_id = $1 AND company_id = $2`
	if lock {
		q += ` FOR UPDATE`
	}
	p := &Page{}
	var soldOutDay *time.Time
	err := db.Querier(ctx, s.deps.DB).QueryRow(ctx, q, scope.TenantID, scope.CompanyID).Scan(
		&p.Link, &p.Open, &p.Takeaway, &p.Delivery, &p.Hours, &p.PrepMinutes, &p.MinOrder, &p.Message, &p.CategoryIDs, &p.ProductIDs,
		&p.SoldOutIDs, &p.DeliveryProductID, &p.WarehouseID, &p.Payment, &soldOutDay)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the ordering page: %w", err)
	}
	if soldOutDay == nil || soldOutDay.Format(time.DateOnly) != s.soldOutDay(ctx) {
		p.SoldOutIDs = []string{}
	}
	return p, nil
}

// soldOutDay is the company day that "sold out today" is about now.
func (s *Service) soldOutDay(ctx context.Context) string {
	loc := companyday.Location(ctx, s.deps.CRUD, tenant.FromContext(ctx).CompanyID)
	return companyday.Date(s.deps.Now(ctx).Add(-soldOutUntil), loc).Format(time.DateOnly)
}

func tableService(ctx context.Context) bool {
	return features.CompanyFlagEnabled(ctx, tableServiceFlag)
}

// PageSettings returns the page, or the one a company starts from: closed,
// with no link yet.
func (s *Service) PageSettings(ctx context.Context) (*PageSettings, error) {
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, err
	}
	if page == nil {
		page = &Page{
			Takeaway: true, Hours: []openinghours.Hours{}, PrepMinutes: 30, CategoryIDs: []string{}, ProductIDs: []string{}, SoldOutIDs: []string{},
			Payment: paymentShop,
		}
	}
	ready, err := s.companyPayReady(ctx)
	if err != nil {
		return nil, err
	}
	return &PageSettings{Page: *page, TableService: tableService(ctx), PayOnlineReady: ready}, nil
}

// companyPayReady reports whether the company in ctx can take payments for
// orders in its own currency.
func (s *Service) companyPayReady(ctx context.Context) (bool, error) {
	company, err := s.deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return false, err
	}
	return s.payReady(ctx, probeAmount, conv.AsString(company["currency"]))
}

// SavePage stores the page. The link is made on the first save and is changed
// by ReplaceLink only.
func (s *Service) SavePage(ctx context.Context, p Page) (*PageSettings, error) {
	if err := s.checkPage(ctx, &p); err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `INSERT INTO online_order_pages (tenant_id, company_id, link_token, is_open, takeaway, delivery,
				hours, prep_minutes, min_order, message, category_ids, product_ids, sold_out_ids, sold_out_day, delivery_product_id, warehouse_id,
				created_by_id, updated_by_id, payment)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14::date, NULLIF($15, ''), NULLIF($16, ''), NULLIF($17, ''), NULLIF($17, ''), $18)
			ON CONFLICT (tenant_id, company_id) DO UPDATE SET is_open = EXCLUDED.is_open, takeaway = EXCLUDED.takeaway, delivery = EXCLUDED.delivery,
				hours = EXCLUDED.hours, prep_minutes = EXCLUDED.prep_minutes, min_order = EXCLUDED.min_order, message = EXCLUDED.message,
				category_ids = EXCLUDED.category_ids, product_ids = EXCLUDED.product_ids, sold_out_ids = EXCLUDED.sold_out_ids,
				sold_out_day = EXCLUDED.sold_out_day, delivery_product_id = EXCLUDED.delivery_product_id, warehouse_id = EXCLUDED.warehouse_id,
				payment = EXCLUDED.payment, updated_by_id = EXCLUDED.updated_by_id, updated_at = now()`,
			scope.TenantID, scope.CompanyID, publicpage.NewToken(12), p.Open, p.Takeaway, p.Delivery, p.Hours, p.PrepMinutes, p.MinOrder, p.Message,
			p.CategoryIDs, p.ProductIDs, p.SoldOutIDs, s.soldOutDay(ctx), p.DeliveryProductID, p.WarehouseID, scope.UserID, p.Payment); err != nil {
			return apperr.Internal("save the ordering page", err)
		}
		return s.audit(ctx, "Company", scope.CompanyID, "online_ordering_saved", map[string]any{"open": p.Open, "payment": p.Payment})
	})
	if err != nil {
		return nil, err
	}
	return s.PageSettings(ctx)
}

func (s *Service) checkPage(ctx context.Context, p *Page) error {
	var err error
	if p.Hours, err = openinghours.Check(p.Hours); err != nil {
		return err
	}
	if p.Hours == nil {
		p.Hours = []openinghours.Hours{}
	}
	p.Message = strings.TrimSpace(p.Message)
	switch {
	case len([]rune(p.Message)) > maxMessage:
		return apperr.Validation(fmt.Sprintf("keep the message under %d characters", maxMessage))
	case p.PrepMinutes < 0 || p.PrepMinutes > maxPrep:
		return apperr.Validation(fmt.Sprintf("an order takes 0 to %d minutes to prepare", maxPrep))
	case math.IsNaN(p.MinOrder) || p.MinOrder < 0 || p.MinOrder > maxMinOrder:
		return apperr.Validation("the smallest order must be zero or more")
	}
	p.CategoryIDs, p.ProductIDs, p.SoldOutIDs = distinct(p.CategoryIDs), distinct(p.ProductIDs), distinct(p.SoldOutIDs)
	p.DeliveryProductID, p.WarehouseID = strings.TrimSpace(p.DeliveryProductID), strings.TrimSpace(p.WarehouseID)
	if len(p.CategoryIDs) > maxChosen || len(p.ProductIDs) > maxChosen || len(p.SoldOutIDs) > maxChosen {
		return apperr.Validation(fmt.Sprintf("choose at most %d", maxChosen))
	}
	if err := s.checkChosen(ctx, p); err != nil {
		return err
	}
	if err := s.checkPayment(ctx, p); err != nil {
		return err
	}
	if !p.Open {
		return nil
	}
	switch {
	case !tableService(ctx):
		return apperr.Validation("turn on “Hospitality & KDS mode” in the point of sale settings before you open the page")
	case !p.Takeaway && !p.Delivery:
		return apperr.Validation("offer collection, delivery or both before you open the page")
	case len(p.Hours) == 0:
		return apperr.Validation("give your opening hours before you open the page")
	case len(p.CategoryIDs) == 0 && len(p.ProductIDs) == 0:
		return apperr.Validation("choose what is on the menu before you open the page")
	}
	menu, err := s.loadMenu(ctx, p, nil)
	if err != nil {
		return err
	}
	if menu.tooLong {
		return apperr.Validation(fmt.Sprintf("the menu is too long: choose categories and products with at most %d items", maxMenuItems))
	}
	if len(menu.items) == 0 {
		return apperr.Validation("nothing you chose can be ordered online: it needs a price, and cannot be age-restricted, sold by weight, or tracked by serial number or batch")
	}
	return nil
}

// checkPayment lets a page ask its guests to pay online only once the company
// can take the money. A page that already does keeps its choice while the
// account is away, so saving something else on it is not refused.
func (s *Service) checkPayment(ctx context.Context, p *Page) error {
	switch p.Payment = strings.TrimSpace(p.Payment); p.Payment {
	case "":
		p.Payment = paymentShop
		return nil
	case paymentShop:
		return nil
	case paymentChoice, paymentOnline:
	default:
		return apperr.Validation("choose how guests pay: at the shop, online, or as they like")
	}
	before, err := s.companyPage(ctx, false)
	if err != nil || (before != nil && before.Payment == p.Payment) {
		return err
	}
	ready, err := s.companyPayReady(ctx)
	if err != nil || ready {
		return err
	}
	return apperr.Validation("connect your payment account under Settings > Online payments and let guests pay online orders there, before you offer it on this page")
}

// checkChosen takes categories and products that are gone off the page, and
// refuses a delivery fee or a branch that is.
func (s *Service) checkChosen(ctx context.Context, p *Page) error {
	names, err := s.categoryNames(ctx)
	if err != nil {
		return err
	}
	p.CategoryIDs = slices.DeleteFunc(p.CategoryIDs, func(id string) bool { _, ok := names[id]; return !ok })
	products, err := s.products(ctx, distinct(slices.Concat(p.ProductIDs, p.SoldOutIDs, []string{p.DeliveryProductID})))
	if err != nil {
		return err
	}
	gone := func(id string) bool { return products[id] == nil }
	p.ProductIDs, p.SoldOutIDs = slices.DeleteFunc(p.ProductIDs, gone), slices.DeleteFunc(p.SoldOutIDs, gone)
	if p.DeliveryProductID != "" {
		row := products[p.DeliveryProductID]
		if row == nil {
			return apperr.Validation("the product chosen as the delivery fee no longer exists")
		}
		if why := notOrderable(row); why != "" {
			return apperr.Validation(conv.AsString(row["name"]) + " cannot be the delivery fee: it " + why)
		}
		if has, err := s.variants(ctx, []string{p.DeliveryProductID}); err != nil {
			return err
		} else if len(has) > 0 {
			return apperr.Validation(conv.AsString(row["name"]) + " cannot be the delivery fee: it has variants")
		}
	}
	if p.WarehouseID == "" {
		return nil
	}
	branches, _, err := s.inventory.ListWarehouses(ctx, map[string]any{
		"id": p.WarehouseID, "company_id": tenant.FromContext(ctx).CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return err
	}
	if len(branches) == 0 {
		return apperr.Validation("the chosen branch no longer exists")
	}
	return nil
}

// ReplaceLink gives the page a new link; the old one stops working at once.
// The links guests have for their own orders stay.
func (s *Service) ReplaceLink(ctx context.Context) (*PageSettings, error) {
	scope := tenant.FromContext(ctx)
	err := db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		tag, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_order_pages SET link_token = $3, updated_by_id = NULLIF($4, ''), updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2`, scope.TenantID, scope.CompanyID, publicpage.NewToken(12), scope.UserID)
		if err != nil {
			return apperr.Internal("replace the ordering link", err)
		}
		if tag.RowsAffected() == 0 {
			return apperr.Validation("save the page first")
		}
		return s.audit(ctx, "Company", scope.CompanyID, "online_ordering_link_replaced", nil)
	})
	if err != nil {
		return nil, err
	}
	return s.PageSettings(ctx)
}

// open resolves link to a page that takes orders.
func (s *Service) open(ctx context.Context, link string) (context.Context, *Page, error) {
	link = strings.TrimSpace(link)
	if len(link) < 12 || len(link) > 64 {
		return nil, nil, errNoPage
	}
	ctx, _, err := publicpage.Open(ctx, s.deps, pluginID, `SELECT tenant_id::text, company_id, id FROM online_order_pages WHERE link_token = $1`, link, errNoPage)
	if err != nil {
		return nil, nil, err
	}
	page, err := s.companyPage(ctx, false)
	if err != nil {
		return nil, nil, err
	}
	if !page.takesOrders(ctx) {
		return nil, nil, errNoPage
	}
	return ctx, page, nil
}

func (p *Page) takesOrders(ctx context.Context) bool { return p != nil && p.Open && tableService(ctx) }

func (s *Service) audit(ctx context.Context, entity, id, action string, details map[string]any) error {
	scope := tenant.FromContext(ctx)
	return audit.Insert(ctx, db.Querier(ctx, s.deps.DB), audit.Entry{
		EntityType: entity, EntityID: id, Action: action, TenantID: scope.TenantID, CompanyID: scope.CompanyID, UserID: scope.UserID,
		PluginID: pluginID, Metadata: details, Timestamp: time.Now(),
	})
}

// distinct returns ids without blanks and repeats, in the given order.
func distinct(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
