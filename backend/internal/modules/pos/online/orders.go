package online

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/possettings"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
	"github.com/LinearBits/linear-erp/internal/platform/openinghours"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/publicpage"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Limits on what one page takes, on top of the per-address request limits: how
// many orders one phone number may have under way, and how many a page takes in
// an hour. A guest who hits one is asked to call, without being told which.
const (
	maxOpenPerPhone = 3
	maxPerHour      = 60

	maxLines    = 40
	maxQuantity = 50
	maxNote     = 300
	maxLineNote = 140
	maxAddress  = 300

	// aheadFor is how far ahead a guest can ask for an order, timeStep how far
	// apart the times are.
	aheadFor = 24 * time.Hour
	timeStep = 15 * time.Minute
	// linkFor is how long the link to an order works.
	linkFor = 30 * 24 * time.Hour
)

const (
	orderSeries = "online_order"
	orderPrefix = "WEB"
)

var (
	errNoOrder = apperr.NotFoundMsg("This order link is not valid.")
	errFull    = apperr.Conflict("This page cannot take your order right now. Please call us.")
	errReload  = apperr.Validation("Reload the page and try again.")
)

// LineRequest is what a guest puts in the basket. It carries no price.
type LineRequest struct {
	ProductID string   `json:"product_id"`
	VariantID string   `json:"variant_id"`
	Quantity  int      `json:"quantity"`
	OptionIDs []string `json:"option_ids"`
	Note      string   `json:"note"`
}

// QuoteRequest asks what a basket costs.
type QuoteRequest struct {
	OrderType string        `json:"order_type"`
	Lines     []LineRequest `json:"lines"`
}

// Request is what a guest sends to order.
type Request struct {
	QuoteRequest
	// Total is what the page showed. The order is refused when it costs
	// something else by now.
	Total float64 `json:"total"`
	// WantedAt is one of the page's times; empty for as soon as possible.
	WantedAt string `json:"wanted_at"`
	Name     string `json:"name"`
	Phone    string `json:"phone"`
	Address  string `json:"address"`
	Note     string `json:"note"`
	// RequestID is made by the page once per order, so sending the form again
	// returns the order it made.
	RequestID string `json:"request_id"`
	// Website is hidden on the page: a program fills it in, a person does not.
	Website string `json:"website"`
}

func (r *Request) check() (*time.Time, error) {
	r.Name, r.Phone, r.RequestID = mailqueue.SingleLine(r.Name), mailqueue.SingleLine(r.Phone), strings.TrimSpace(r.RequestID)
	r.Address, r.Note = strings.TrimSpace(r.Address), strings.TrimSpace(r.Note)
	n := len(digits(r.Phone))
	switch {
	case r.Website != "" || len(r.RequestID) < 32 || len(r.RequestID) > 64:
		return nil, errReload
	case r.Name == "" || len([]rune(r.Name)) > 100:
		return nil, apperr.Validation("Enter your name.")
	case n < 6 || n > 20 || len([]rune(r.Phone)) > 40:
		return nil, apperr.Validation("Enter your phone number.")
	case r.OrderType == possettings.OrderDelivery && (len([]rune(r.Address)) < 5 || len([]rune(r.Address)) > maxAddress):
		return nil, apperr.Validation("Enter the address to deliver to.")
	case len([]rune(r.Note)) > maxNote:
		return nil, apperr.Validation(fmt.Sprintf("Keep the note under %d characters.", maxNote))
	}
	if r.OrderType != possettings.OrderDelivery {
		r.Address = ""
	}
	if strings.TrimSpace(r.WantedAt) == "" {
		return nil, nil
	}
	at, err := time.Parse(time.RFC3339, strings.TrimSpace(r.WantedAt))
	if err != nil {
		return nil, apperr.Validation("Choose a time.")
	}
	return &at, nil
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

// Modifier is a choice made on a line.
type Modifier struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	PriceDelta float64 `json:"price_delta"`
}

// Line is a line of an order at the price the server worked out.
type Line struct {
	ProductID   string     `json:"product_id"`
	VariantID   string     `json:"variant_id,omitempty"`
	Name        string     `json:"name"`
	Quantity    int        `json:"quantity"`
	Modifiers   []Modifier `json:"modifiers,omitempty"`
	Note        string     `json:"note,omitempty"`
	Unit        float64    `json:"unit"`
	Gross       float64    `json:"gross"`
	DeliveryFee bool       `json:"delivery_fee,omitempty"`
}

// Priced is what a basket costs. Tax is in Total either way; PricesIncludeTax
// says whether it is also in the lines.
type Priced struct {
	Lines            []Line  `json:"lines"`
	Currency         string  `json:"currency"`
	PricesIncludeTax bool    `json:"prices_include_tax"`
	Subtotal         float64 `json:"subtotal"`
	ServiceCharge    float64 `json:"service_charge"`
	Tax              float64 `json:"tax"`
	Total            float64 `json:"total"`
	// Missing is how much more the basket needs before it can be ordered.
	Missing float64 `json:"missing"`
}

// PublicPage is the page a guest opens.
type PublicPage struct {
	Company          publicpage.CompanyCard `json:"company"`
	Currency         string                 `json:"currency,omitempty"`
	PricesIncludeTax bool                   `json:"prices_include_tax"`
	Message          string                 `json:"message,omitempty"`
	Takeaway         bool                   `json:"takeaway"`
	Delivery         bool                   `json:"delivery"`
	DeliveryFee      float64                `json:"delivery_fee"`
	MinOrder         float64                `json:"min_order"`
	PrepMinutes      int                    `json:"prep_minutes"`
	// OpenNow: an order can be made as soon as possible. Times are the others.
	OpenNow    bool       `json:"open_now"`
	Times      []string   `json:"times"`
	Categories []Category `json:"categories"`
	Items      []Item     `json:"items"`
	Groups     []Group    `json:"groups"`
}

// Show returns the page behind link.
func (s *Service) Show(ctx context.Context, link string) (*PublicPage, error) {
	ctx, page, err := s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	card, loc, err := publicpage.Card(ctx, s.deps)
	if err != nil {
		return nil, err
	}
	company, err := s.deps.CRUD.Get(ctx, "Company", tenant.FromContext(ctx).CompanyID)
	if err != nil {
		return nil, err
	}
	m, err := s.loadMenu(ctx, page, nil)
	if err != nil {
		return nil, err
	}
	now := s.deps.Now(ctx)
	out := &PublicPage{
		Company: card, Currency: strings.TrimSpace(conv.AsString(company["currency"])), PricesIncludeTax: conv.ToBool(company["prices_include_tax"]),
		Message: page.Message, Takeaway: page.Takeaway, Delivery: page.Delivery, MinOrder: page.MinOrder, PrepMinutes: page.PrepMinutes,
		OpenNow: openinghours.Within(page.Hours, now, loc), Times: []string{},
		Categories: m.categories, Items: m.items, Groups: m.groups,
	}
	for _, at := range page.times(now, loc) {
		out.Times = append(out.Times, at.In(loc).Format(time.RFC3339))
	}
	if page.Delivery && page.DeliveryProductID != "" {
		if out.DeliveryFee, err = s.deliveryFee(ctx, page); err != nil {
			return nil, err
		}
		// Without its fee the shop would deliver for nothing.
		out.Delivery = out.DeliveryFee > 0
	}
	return out, nil
}

func (p *Page) times(now time.Time, loc *time.Location) []time.Time {
	return openinghours.Times(p.Hours, now.Add(time.Duration(p.PrepMinutes)*time.Minute), now.Add(aheadFor), timeStep, loc)
}

// checkTime refuses an order the shop cannot have ready then.
func (p *Page) checkTime(wanted *time.Time, now time.Time, loc *time.Location) error {
	if wanted == nil {
		if !openinghours.Within(p.Hours, now, loc) {
			return apperr.Validation("We are closed right now. Choose a time.")
		}
		return nil
	}
	if !slices.ContainsFunc(p.times(now, loc), wanted.Equal) {
		return apperr.Validation("That time is no longer free. Choose another one.")
	}
	return nil
}

// deliveryFee is the list price of the fee's product, 0 when it cannot be sold.
func (s *Service) deliveryFee(ctx context.Context, page *Page) (float64, error) {
	rows, err := s.products(ctx, []string{page.DeliveryProductID})
	if err != nil {
		return 0, err
	}
	if row := rows[page.DeliveryProductID]; row == nil || notOrderable(row) != "" {
		return 0, nil
	}
	quotes, err := s.quotes.Resolve(ctx)
	if err != nil {
		return 0, err
	}
	prices, err := quotes.ListPrices(ctx, []plugincaps.OrderQuoteLine{{ProductID: page.DeliveryProductID}})
	if err != nil || len(prices) == 0 {
		return 0, err
	}
	return prices[0], nil
}

// Quote returns what a basket costs right now.
func (s *Service) Quote(ctx context.Context, link string, req QuoteRequest) (*Priced, error) {
	ctx, page, err := s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	return s.price(ctx, page, req)
}

// price checks a basket against the menu and prices it as the till would.
func (s *Service) price(ctx context.Context, page *Page, req QuoteRequest) (*Priced, error) {
	switch req.OrderType {
	case possettings.OrderTakeaway:
		if !page.Takeaway {
			return nil, apperr.Validation("Orders are delivered only.")
		}
	case possettings.OrderDelivery:
		if !page.Delivery {
			return nil, apperr.Validation("Orders are for collection only.")
		}
	default:
		return nil, errReload
	}
	lines, err := s.lines(ctx, page, req.Lines)
	if err != nil {
		return nil, err
	}
	if req.OrderType == possettings.OrderDelivery && page.DeliveryProductID != "" {
		rows, err := s.products(ctx, []string{page.DeliveryProductID})
		if err != nil {
			return nil, err
		}
		row := rows[page.DeliveryProductID]
		if row == nil || notOrderable(row) != "" {
			return nil, apperr.Validation("Delivery is not available right now. Please call us.")
		}
		lines = append(lines, Line{ProductID: page.DeliveryProductID, Name: conv.AsString(row["name"]), Quantity: 1, DeliveryFee: true})
	}
	quotes, err := s.quotes.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	ask := make([]plugincaps.OrderQuoteLine, 0, len(lines))
	for _, l := range lines {
		q := plugincaps.OrderQuoteLine{ProductID: l.ProductID, VariantID: l.VariantID, Quantity: float64(l.Quantity)}
		for _, m := range l.Modifiers {
			q.ModifierOptionIDs = append(q.ModifierOptionIDs, m.ID)
		}
		ask = append(ask, q)
	}
	quote, err := quotes.QuoteOrder(ctx, req.OrderType, ask)
	if err != nil {
		return nil, err
	}
	out := &Priced{
		Lines: lines, Currency: quote.Currency, PricesIncludeTax: quote.PricesIncludeTax,
		Subtotal: quote.Subtotal, ServiceCharge: quote.ServiceCharge, Tax: quote.Tax, Total: quote.Total,
	}
	decimals := money.Decimals(quote.Currency)
	var goods float64
	for i := range lines {
		lines[i].Unit, lines[i].Gross = quote.Lines[i].Unit, quote.Lines[i].Gross
		if !lines[i].DeliveryFee {
			goods += lines[i].Gross
		}
		if lines[i].Unit <= 0 {
			return nil, menuChanged(lines[i].Name + " cannot be ordered right now.")
		}
	}
	out.Missing = max(0, money.Round(page.MinOrder-goods, decimals))
	return out, nil
}

// menuChanged is an answer that also tells the page to read its menu again.
func menuChanged(message string) error {
	return apperr.Validation(message).WithDetails(map[string]any{"reason": "menu_changed"})
}

// lines checks what a guest chose against the menu, by the till's own rules for
// modifiers. The same thing twice is one line, as it is on the till.
func (s *Service) lines(ctx context.Context, page *Page, asked []LineRequest) ([]Line, error) {
	if len(asked) == 0 {
		return nil, apperr.Validation("Your basket is empty.")
	}
	if len(asked) > maxLines {
		return nil, apperr.Validation(fmt.Sprintf("Order at most %d different things at once.", maxLines))
	}
	ids := make([]string, 0, len(asked))
	for _, l := range asked {
		ids = append(ids, strings.TrimSpace(l.ProductID))
	}
	m, err := s.loadMenu(ctx, page, distinct(ids))
	if err != nil {
		return nil, err
	}
	out, at := []Line{}, map[string]int{}
	for _, l := range asked {
		line, err := m.line(l)
		if err != nil {
			return nil, err
		}
		key := line.key()
		if i, ok := at[key]; ok {
			out[i].Quantity += line.Quantity
			line = out[i]
		} else {
			at[key] = len(out)
			out = append(out, line)
		}
		if line.Quantity > maxQuantity {
			return nil, apperr.Validation(fmt.Sprintf("Order at most %d of %s, or call us.", maxQuantity, line.Name))
		}
	}
	return out, nil
}

func (l Line) key() string {
	ids := make([]string, 0, len(l.Modifiers))
	for _, m := range l.Modifiers {
		ids = append(ids, m.ID)
	}
	slices.Sort(ids)
	return strings.Join([]string{l.ProductID, l.VariantID, strings.Join(ids, ","), l.Note}, "\x00")
}

func (m *menu) line(asked LineRequest) (Line, error) {
	item := m.item(strings.TrimSpace(asked.ProductID))
	if item == nil {
		return Line{}, menuChanged("Something in your basket is no longer on the menu.")
	}
	line := Line{ProductID: item.ID, Name: item.Name, Quantity: asked.Quantity, Note: mailqueue.SingleLine(asked.Note)}
	switch {
	case item.SoldOut:
		return Line{}, menuChanged(item.Name + " is sold out today.")
	case asked.Quantity < 1 || asked.Quantity > maxQuantity:
		return Line{}, apperr.Validation(fmt.Sprintf("Order 1 to %d of %s.", maxQuantity, item.Name))
	case len([]rune(line.Note)) > maxLineNote:
		return Line{}, apperr.Validation(fmt.Sprintf("Keep the note on %s under %d characters.", item.Name, maxLineNote))
	}
	variantID := strings.TrimSpace(asked.VariantID)
	switch i := slices.IndexFunc(item.Variants, func(v Variant) bool { return v.ID == variantID }); {
	case len(item.Variants) == 0 && variantID == "":
	case i < 0:
		return Line{}, menuChanged("Choose which " + item.Name + " you want.")
	default:
		line.VariantID, line.Name = variantID, item.Name+" · "+item.Variants[i].Name
	}
	chosen := distinct(asked.OptionIDs)
	if len(chosen) != len(asked.OptionIDs) {
		return Line{}, errReload
	}
	for _, id := range item.GroupIDs {
		g := m.groups[slices.IndexFunc(m.groups, func(g Group) bool { return g.ID == id })]
		n := 0
		for _, o := range g.Options {
			if slices.Contains(chosen, o.ID) {
				line.Modifiers = append(line.Modifiers, Modifier{ID: o.ID, Name: o.Name, PriceDelta: o.Price})
				n++
			}
		}
		if n < g.Min {
			return Line{}, menuChanged(fmt.Sprintf("Choose at least %d of %s for %s.", g.Min, g.Name, item.Name))
		}
		if g.Max > 0 && n > g.Max {
			return Line{}, menuChanged(fmt.Sprintf("Choose at most %d of %s for %s.", g.Max, g.Name, item.Name))
		}
	}
	if len(line.Modifiers) != len(chosen) {
		return Line{}, menuChanged("A choice for " + item.Name + " is no longer on the menu.")
	}
	return line, nil
}

// Visit is an order as its guest sees it.
type Visit struct {
	Company publicpage.CompanyCard `json:"company"`
	Number  string                 `json:"number"`
	// Status is new, accepted, ready, completed, declined or cancelled.
	Status    string `json:"status"`
	OrderType string `json:"order_type"`
	Priced
	CreatedAt string `json:"created_at"`
	// WantedAt is the time the guest asked for, ReadyAt when the shop says it is.
	WantedAt string `json:"wanted_at,omitempty"`
	ReadyAt  string `json:"ready_at,omitempty"`
	Reason   string `json:"reason,omitempty"`
	// Token opens the order again. It is given once, to who just sent it.
	Token string `json:"token,omitempty"`
}

// Send makes an order on the page behind link. Orders on one page are taken one
// at a time, so the limits hold and a repeated request finds the first.
func (s *Service) Send(ctx context.Context, link string, req Request) (*Visit, error) {
	wanted, err := req.check()
	if err != nil {
		return nil, err
	}
	ctx, _, err = s.open(ctx, link)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	// The guest's link is made from the request the browser keeps, so the answer
	// to a repeated request can give it again although only its hash is stored.
	token := secretOf(req.RequestID)
	var id string
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		page, err := s.companyPage(ctx, true)
		if err != nil {
			return err
		}
		if !page.takesOrders(ctx) {
			return errNoPage
		}
		q := db.Querier(ctx, s.deps.DB)
		var phone string
		err = q.QueryRow(ctx, `SELECT id, phone FROM online_orders WHERE tenant_id = $1 AND company_id = $2 AND request_hash = $3`,
			scope.TenantID, scope.CompanyID, publicpage.Hash(req.RequestID)).Scan(&id, &phone)
		if err == nil {
			if phone != req.Phone {
				return errReload
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("look for the same request: %w", err)
		}
		if err := s.checkLimits(ctx, q, req.Phone); err != nil {
			return err
		}
		loc := companyday.Location(ctx, s.deps.CRUD, scope.CompanyID)
		if err := page.checkTime(wanted, s.deps.Now(ctx), loc); err != nil {
			return err
		}
		priced, err := s.price(ctx, page, req.QuoteRequest)
		if err != nil {
			return err
		}
		decimals := money.Decimals(priced.Currency)
		if priced.Missing > 0 {
			return apperr.Validation(fmt.Sprintf("Your order is %.*f %s short of the smallest order we take.", decimals, priced.Missing, priced.Currency))
		}
		if math.IsNaN(req.Total) || money.ToMinor(req.Total, decimals) != money.ToMinor(priced.Total, decimals) {
			return apperr.Conflict("The price changed while you were ordering. Look at the new total and send it again.").
				WithDetails(map[string]any{"reason": "price_changed", "total": priced.Total})
		}
		id, err = s.insert(ctx, q, page, req, priced, wanted, token)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := s.visit(ctx, id)
	if err != nil {
		return nil, err
	}
	out.Token = token
	return out, nil
}

func (s *Service) checkLimits(ctx context.Context, q db.DBTX, phone string) error {
	scope := tenant.FromContext(ctx)
	var underWay, lately int
	if err := q.QueryRow(ctx, `SELECT
			count(*) FILTER (WHERE finished_at IS NULL AND regexp_replace(phone, '\D', '', 'g') = $3),
			count(*) FILTER (WHERE created_at > now() - interval '1 hour')
		FROM online_orders WHERE tenant_id = $1 AND company_id = $2 AND (finished_at IS NULL OR created_at > now() - interval '1 hour')`,
		scope.TenantID, scope.CompanyID, digits(phone)).Scan(&underWay, &lately); err != nil {
		return fmt.Errorf("count online orders: %w", err)
	}
	if underWay >= maxOpenPerPhone || lately >= maxPerHour {
		return errFull
	}
	return nil
}

func (s *Service) insert(ctx context.Context, q db.DBTX, page *Page, req Request, priced *Priced, wanted *time.Time, token string) (string, error) {
	scope := tenant.FromContext(ctx)
	number, err := docnumber.NextFormatted(ctx, q, scope.TenantID, scope.CompanyID, orderSeries, orderPrefix)
	if err != nil {
		return "", err
	}
	var id string
	if err := q.QueryRow(ctx, `INSERT INTO online_orders (tenant_id, company_id, order_number, secret_hash, request_hash, order_type, guest_name,
			phone, address, note, lines, currency, prices_include_tax, subtotal, service_charge, tax, total, wanted_at, warehouse_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, NULLIF($19, '')) RETURNING id`,
		scope.TenantID, scope.CompanyID, number, publicpage.Hash(token), publicpage.Hash(req.RequestID), req.OrderType, req.Name,
		req.Phone, req.Address, req.Note, priced.Lines, priced.Currency, priced.PricesIncludeTax, priced.Subtotal, priced.ServiceCharge,
		priced.Tax, priced.Total, wanted, page.WarehouseID).Scan(&id); err != nil {
		return "", fmt.Errorf("save the online order: %w", err)
	}
	return id, nil
}

// secretOf is the token of the order made by a request: only who made up the
// request's id, at random, can work it out.
func secretOf(requestID string) string {
	sum := sha256.Sum256([]byte("online-order:" + requestID))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// order resolves the secret link of one order, like open does a page. It works
// while the page is closed: the order is still to be collected.
func (s *Service) order(ctx context.Context, token string) (context.Context, string, error) {
	if !publicpage.IsSecret(token) {
		return nil, "", errNoOrder
	}
	return publicpage.Open(ctx, s.deps, pluginID, `SELECT tenant_id::text, company_id, id FROM online_orders WHERE secret_hash = $1
		AND created_at > now() - interval '`+fmt.Sprint(int(linkFor.Hours()))+` hours'`, publicpage.Hash(token), errNoOrder)
}

// Visit returns the order behind a guest's link.
func (s *Service) Visit(ctx context.Context, token string) (*Visit, error) {
	ctx, id, err := s.order(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.visit(ctx, id)
}

// Cancel calls the order off, until the shop accepted it.
func (s *Service) Cancel(ctx context.Context, token string) (*Visit, error) {
	ctx, id, err := s.order(ctx, token)
	if err != nil {
		return nil, err
	}
	err = db.WithReadCommittedTx(ctx, s.deps.TxMgr, func(ctx context.Context, _ db.Tx) error {
		o, err := s.load(ctx, id, true)
		if err != nil {
			return err
		}
		switch o.Status {
		case statusCancelled:
			return nil
		case statusNew:
		default:
			return apperr.Conflict("We already have your order in hand. Please call us to change it.")
		}
		scope := tenant.FromContext(ctx)
		if _, err := db.Querier(ctx, s.deps.DB).Exec(ctx, `UPDATE online_orders SET status = 'cancelled', finished_at = now(), updated_at = now()
			WHERE tenant_id = $1 AND company_id = $2 AND id = $3`, scope.TenantID, scope.CompanyID, id); err != nil {
			return fmt.Errorf("cancel the online order: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.visit(ctx, id)
}

func (s *Service) visit(ctx context.Context, id string) (*Visit, error) {
	o, err := s.load(ctx, id, false)
	if err != nil {
		return nil, err
	}
	card, loc, err := publicpage.Card(ctx, s.deps)
	if err != nil {
		return nil, err
	}
	stamp := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.In(loc).Format(time.RFC3339)
	}
	return &Visit{
		Company: card, Number: o.Number, Status: o.Status, OrderType: o.OrderType, Priced: o.Priced,
		CreatedAt: stamp(&o.CreatedAt), WantedAt: stamp(o.WantedAt), ReadyAt: stamp(o.ReadyAt), Reason: cmp.Or(o.Reason, ""),
	}, nil
}
