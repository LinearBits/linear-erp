package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/financesettings"
	"github.com/LinearBits/linear-erp/internal/pkg/invoicekind"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// openingPlan is what posting a set of opening balances does: a journal per
// open document between receivables or payables and opening balance equity,
// and one journal with the rest of the trial balance, whose own equity line
// closes it. When the trial balance balances and agrees with the documents,
// opening balance equity ends at what the trial balance has on it.
type openingPlan struct {
	cutover   time.Time
	base      string
	decimals  int
	equity    string
	control   map[string]string // side -> control account
	lines     []types.OpeningLine
	documents []types.OpeningDocument
	entries   []types.TransactionLedger
	open      []openingInvoice
	series    map[string]int64
	check     types.OpeningCheck
}

// openingInvoice is an open document ready to become an invoice.
type openingInvoice struct {
	types.OpeningDocument
	kind      invoicekind.Kind
	date, due time.Time
	fx        documentFX
	base      float64
}

func (p *openingPlan) problem(section string, row int, format string, args ...any) {
	out := types.OpeningProblem{Section: section, Message: fmt.Sprintf(format, args...)}
	if row >= 0 {
		out.Row = &row
	}
	p.check.Problems = append(p.check.Problems, out)
}

func (p *openingPlan) note(format string, args ...any) {
	p.check.Notes = append(p.check.Notes, fmt.Sprintf(format, args...))
}

func (p *openingPlan) amount(v float64) string { return fmt.Sprintf("%.*f %s", p.decimals, v, p.base) }

var openingSideSymbols = map[string]string{
	types.SideReceivable: "accounts_receivable",
	types.SidePayable:    "accounts_payable",
}

var openingStockSymbols = []string{"inventory", "raw_materials_inventory", "finished_goods_inventory"}

// planOpeningBalances checks a set and works out its postings. A posted set
// is planned only to name its accounts and parties.
func (s *DefaultService) planOpeningBalances(ctx context.Context, resolved tenant.ResolvedScope, set *types.OpeningBalances) (*openingPlan, error) {
	p := &openingPlan{base: set.Currency, control: map[string]string{}, series: map[string]int64{}, lines: set.Lines, documents: set.Documents}
	p.check.Problems, p.check.Notes = []types.OpeningProblem{}, []string{}
	var err error
	if p.cutover, err = time.Parse(time.DateOnly, set.CutoverDate); err != nil {
		return nil, fmt.Errorf("cutover date: %w", err)
	}
	if p.decimals, err = s.ledgerDecimals(ctx, resolved.TenantID, resolved.CompanyID); err != nil {
		return nil, err
	}
	names := map[string]map[string]string{}
	for side := range openingParties {
		if names[side], err = s.openingPartyNames(ctx, resolved, side, p.documents); err != nil {
			return nil, err
		}
	}
	for i := range p.documents {
		d := &p.documents[i]
		d.PartyName = names[d.Side][d.PartyID]
	}
	ids := make([]string, 0, len(p.lines))
	for _, l := range p.lines {
		if l.AccountID != "" {
			ids = append(ids, l.AccountID)
		}
	}
	accounts, err := s.openingAccounts(ctx, resolved, append([]string{}, ids...))
	if err != nil {
		return nil, err
	}
	for i := range p.lines {
		a := accounts[p.lines[i].AccountID]
		p.lines[i].AccountCode, p.lines[i].AccountName = a.code, a.name
	}
	if set.Status != "draft" {
		return p, nil
	}

	symbols := append([]string{plugincaps.OpeningBalanceEquityAccount, "accounts_receivable", "accounts_payable", "sales_tax_payable", "input_tax"}, openingStockSymbols...)
	posting, err := s.PostingAccounts(ctx, resolved.TenantID, resolved.CompanyID, symbols)
	if err != nil {
		return nil, err
	}
	p.equity = posting[plugincaps.OpeningBalanceEquityAccount]
	for side, symbol := range openingSideSymbols {
		p.control[side] = posting[symbol]
	}
	if err := s.planOpeningDate(ctx, resolved, p); err != nil {
		return nil, err
	}
	if err := s.planOpeningDocuments(ctx, resolved, p); err != nil {
		return nil, err
	}
	stock, err := s.openingStock(ctx, resolved, p.equity, posting)
	if err != nil {
		return nil, err
	}
	p.planLines(accounts, posting, stock)
	p.check.Ready = len(p.check.Problems) == 0
	return p, nil
}

func (s *DefaultService) planOpeningDate(ctx context.Context, resolved tenant.ResolvedScope, p *openingPlan) error {
	if p.equity == "" {
		p.problem("totals", -1, "Choose the account for opening balance equity under Settings, Finance, Default accounts.")
	}
	if today := localAccountingDay(time.Now(), s.companyLocation(ctx, resolved.CompanyID)); p.cutover.After(today) {
		p.problem("date", -1, "The cutover date is in the future.")
		return nil
	}
	if _, err := s.checkPostingPeriod(ctx, resolved.TenantID, resolved.CompanyID, p.cutover); err != nil {
		if !apperr.IsBadRequest(err) {
			return err
		}
		p.problem("date", -1, "The fiscal period of the cutover date is closed. Reopen it, or choose another day.")
	}
	earlier, err := s.financeRepo.JournalsDatedThrough(ctx, resolved.TenantID, resolved.CompanyID, p.equity, p.cutover)
	if err != nil {
		return fmt.Errorf("count earlier journals: %w", err)
	}
	if earlier > 0 {
		p.note("The books already have entries dated on or before the cutover date (%d). They add to the balances you enter here.", earlier)
	}
	return nil
}

// openingStock is the opening stock already in the ledger, by inventory
// account; an inventory account without any is in it with 0.
func (s *DefaultService) openingStock(ctx context.Context, resolved tenant.ResolvedScope, equity string, posting map[string]string) (map[string]float64, error) {
	var ids []string
	for _, symbol := range openingStockSymbols {
		if posting[symbol] != "" {
			ids = append(ids, posting[symbol])
		}
	}
	booked, err := s.financeRepo.OpeningStockBooked(ctx, resolved.TenantID, resolved.CompanyID, equity, ids)
	if err != nil {
		return nil, fmt.Errorf("opening stock: %w", err)
	}
	out := make(map[string]float64, len(ids))
	for _, id := range ids {
		out[id] = booked[id]
	}
	return out, nil
}

// planLines builds the journal of the trial balance. The receivable and
// payable lines are not in it (the documents post them) and a stock line is
// in it only for what the opening stock has not put there already.
func (p *openingPlan) planLines(accounts map[string]openingAccount, posting map[string]string, stock map[string]float64) {
	entered := map[string]*float64{}
	var stockEntered, stockPosted float64
	hasStock := map[string]bool{}
	add := func(account string, debit float64, note string) {
		if debit = money.Round(debit, p.decimals); debit == 0 {
			return
		}
		entry := openingLedgerLine(account, debit)
		entry.Notes = note
		p.entries = append(p.entries, entry)
	}
	for i, l := range p.lines {
		if l.Debit == 0 && l.Credit == 0 {
			continue
		}
		name := strings.TrimSpace(l.AccountCode + " " + l.AccountName)
		account, known := accounts[l.AccountID]
		switch {
		case l.AccountID == "" && l.Label != "":
			p.problem("lines", i, "No account here is called %q. Choose the account its balance goes to.", l.Label)
		case l.AccountID == "":
			p.problem("lines", i, "Choose the account.")
		case !known:
			p.problem("lines", i, "This account no longer exists. Choose another one.")
		case !account.active:
			p.problem("lines", i, "%s is inactive. Activate it, or choose another account.", name)
		case l.AccountID == posting["sales_tax_payable"] || l.AccountID == posting["input_tax"]:
			p.problem("lines", i, "%s is for tax that goes onto the returns you file here. Put the tax you owe from your old books on Tax due on filed returns.", name)
		}
		if money.Round(l.Debit, p.decimals) != l.Debit || money.Round(l.Credit, p.decimals) != l.Credit {
			p.problem("lines", i, "Use at most %d digits after the point.", p.decimals)
		}
		p.check.Debit += l.Debit
		p.check.Credit += l.Credit
		net := l.Debit - l.Credit
		if l.AccountID != "" && (l.AccountID == p.control[types.SideReceivable] || l.AccountID == p.control[types.SidePayable]) {
			if entered[l.AccountID] == nil {
				entered[l.AccountID] = new(float64)
			}
			*entered[l.AccountID] += net
			continue
		}
		if booked, isStock := stock[l.AccountID]; isStock {
			stockEntered += net
			if !hasStock[l.AccountID] {
				hasStock[l.AccountID] = true
				net -= booked
			}
			stockPosted += net
		}
		add(l.AccountID, net, "Opening balance")
	}

	p.check.Receivable = p.controlTotal(types.SideReceivable, "Accounts receivable", "customer invoices", entered[p.control[types.SideReceivable]])
	p.check.Payable = p.controlTotal(types.SidePayable, "Accounts payable", "supplier bills", entered[p.control[types.SidePayable]])
	var booked float64
	for account, value := range stock {
		booked += value
		if !hasStock[account] {
			// Stock brought in with the products, on no line here: it is on
			// the books, so it counts as part of the trial balance.
			p.check.Debit += max(value, 0)
			p.check.Credit += max(-value, 0)
		}
	}
	booked = money.Round(booked, p.decimals)
	if len(hasStock) > 0 || booked != 0 {
		p.check.Stock = &types.OpeningStock{Entered: money.Round(stockEntered, p.decimals), Booked: booked, Posted: money.Round(stockPosted, p.decimals)}
		switch {
		case len(hasStock) == 0:
			p.note("The opening stock of your products, %s, is already in the books and counts as part of these balances.", p.amount(booked))
		case p.check.Stock.Posted != 0 && booked == 0:
			p.note("The stock value of %s is posted with no quantities behind it. If you keep stock here, bring in your products with their opening stock first.", p.amount(p.check.Stock.Posted))
		case p.check.Stock.Posted != 0:
			p.note("Your products' opening stock is %s and the trial balance has %s. The difference is posted to the stock account with no quantities behind it.", p.amount(booked), p.amount(p.check.Stock.Entered))
		}
	}

	var net float64
	for _, e := range p.entries {
		net += e.Debit - e.Credit
	}
	add(p.equity, -net, "Opening balance equity")
	p.check.Debit, p.check.Credit = money.Round(p.check.Debit, p.decimals), money.Round(p.check.Credit, p.decimals)
	p.check.Difference = money.Round(p.check.Debit-p.check.Credit, p.decimals)
	if len(p.entries) == 0 && len(p.open) == 0 && len(p.check.Problems) == 0 {
		p.problem("totals", -1, "Enter at least one balance or open invoice.")
	}
}

// controlTotal compares a control account's line of the trial balance with
// the documents of its side. Without a line the documents stand in for it.
func (p *openingPlan) controlTotal(side, account, documents string, entered *float64) types.OpeningControl {
	var total float64
	for _, d := range p.open {
		if d.Side == side {
			total += d.signedBase()
		}
	}
	out := types.OpeningControl{Documents: money.Round(total, p.decimals)}
	if entered == nil {
		debit := out.Documents
		if side == types.SidePayable {
			debit = -debit
		}
		p.check.Debit += max(debit, 0)
		p.check.Credit += max(-debit, 0)
		return out
	}
	value := *entered
	if side == types.SidePayable {
		value = -value
	}
	value = money.Round(value, p.decimals)
	out.Entered, out.Difference = &value, money.Round(value-out.Documents, p.decimals)
	if out.Difference != 0 {
		p.problem("totals", -1, "%s is %s on the trial balance, but the open %s add up to %s. They must be the same.", account, p.amount(value), documents, p.amount(out.Documents))
	}
	return out
}

// signedBase is what the document adds to its side's balance in base
// currency: a credit takes off it.
func (d openingInvoice) signedBase() float64 {
	if d.Kind == types.OpeningCredit {
		return -d.base
	}
	return d.base
}

func openingInvoiceKind(d types.OpeningDocument) invoicekind.Kind {
	switch {
	case d.Side == types.SidePayable && d.Kind == types.OpeningCredit:
		return invoicekind.PurchaseCredit
	case d.Side == types.SidePayable:
		return invoicekind.Purchase
	case d.Kind == types.OpeningCredit:
		return invoicekind.SalesCredit
	}
	return invoicekind.Sales
}

func (s *DefaultService) planOpeningDocuments(ctx context.Context, resolved tenant.ResolvedScope, p *openingPlan) error {
	if len(p.documents) == 0 {
		return nil
	}
	taken, err := s.openingNumbersTaken(ctx, resolved, p.documents)
	if err != nil {
		return err
	}
	base, settings, err := s.companyFinanceSettings(ctx, resolved.CompanyID)
	if err != nil {
		return err
	}
	rates := map[string]documentFX{}
	seen := map[string]bool{}
	for i, d := range p.documents {
		before := len(p.check.Problems)
		party, document := "customer", "invoice"
		if d.Side == types.SidePayable {
			party, document = "supplier", "bill"
		}
		if d.Kind == types.OpeningCredit {
			document = "credit"
		}
		if p.control[d.Side] == "" {
			p.problem("documents", i, "Choose the account for %s under Settings, Finance, Default accounts.", strings.ReplaceAll(openingSideSymbols[d.Side], "_", " "))
		}
		switch {
		case d.PartyID == "" && d.Label != "":
			p.problem("documents", i, "No %s here is called %q, or more than one is. Choose the %s.", party, d.Label, party)
		case d.PartyID == "":
			p.problem("documents", i, "Choose the %s.", party)
		case d.PartyName == "":
			p.problem("documents", i, "This %s no longer exists. Choose another one.", party)
		}
		key := openingNumberKey(d)
		switch {
		case d.Number == "":
			p.problem("documents", i, "Enter the %s's number.", document)
		case seen[key]:
			p.problem("documents", i, "Number %s is entered twice.", d.Number)
		case taken[key]:
			p.problem("documents", i, "Number %s is already on another document here.", d.Number)
		}
		seen[key] = true

		doc := openingInvoice{OpeningDocument: d, kind: openingInvoiceKind(d)}
		if doc.date, err = time.Parse(time.DateOnly, d.Date); err != nil {
			p.problem("documents", i, "Enter the %s's date.", document)
		} else if doc.date.After(p.cutover) {
			p.problem("documents", i, "The %s is dated after the cutover date. Enter it as a new one instead.", document)
		}
		doc.due = doc.date
		if d.DueDate != "" {
			if doc.due, err = time.Parse(time.DateOnly, d.DueDate); err != nil {
				p.problem("documents", i, "The due date is not a date.")
			} else if doc.due.Before(doc.date) {
				p.problem("documents", i, "The due date is before the %s's date.", document)
			}
		}

		currency := d.Currency
		if currency == "" {
			currency = p.base
		}
		if currency != p.base && !financesettings.CurrencyAllowed(settings, base, currency) {
			p.problem("documents", i, "%s is not one of the company's document currencies. Allow it under Settings, Finance, Currencies.", currency)
		} else if doc.fx, err = s.openingRate(ctx, resolved, p, currency, d.Rate, rates); err != nil {
			if !apperr.IsBadRequest(err) {
				return err
			}
			p.problem("documents", i, "There is no %s exchange rate on or before the cutover date. Enter the rate.", currency)
		}
		decimals := money.Decimals(currency)
		if !(d.Amount > 0) {
			p.problem("documents", i, "Enter the amount still open on the %s.", document)
		} else if money.Round(d.Amount, decimals) != d.Amount {
			p.problem("documents", i, "Use at most %d digits after the point.", decimals)
		}
		if doc.base = doc.fx.toBase(d.Amount); len(p.check.Problems) == before && doc.base == 0 {
			p.problem("documents", i, "The amount is nothing in %s at this rate.", p.base)
		}
		p.open = append(p.open, doc)
	}
	return s.planOpeningSeries(ctx, resolved, p)
}

func (s *DefaultService) openingRate(ctx context.Context, resolved tenant.ResolvedScope, p *openingPlan, currency string, rate float64, known map[string]documentFX) (documentFX, error) {
	if currency == p.base {
		return documentFX{Currency: currency, Base: p.base, Rate: 1}, nil
	}
	if rate > 0 {
		return documentFX{Currency: currency, Base: p.base, Rate: rate, RateDate: p.cutover, Foreign: true}, nil
	}
	if fx, ok := known[currency]; ok {
		return fx, nil
	}
	fx, err := s.documentFXFor(ctx, resolved.TenantID, resolved.CompanyID, currency, p.cutover, "Opening balance")
	if err == nil {
		known[currency] = fx
	}
	return fx, err
}

// openingNumberKey is what a document's number must be alone on: the company
// for a customer document, as every customer invoice's is, and the supplier
// for a bill, whose number is the supplier's own.
func openingNumberKey(d types.OpeningDocument) string {
	if d.Side == types.SidePayable {
		return d.Side + "|" + d.PartyID + "|" + d.Kind + "|" + strings.ToLower(d.Number)
	}
	return d.Side + "|" + d.Number
}

// openingNumbersTaken are the numbers of the documents that another document
// of the company already has.
func (s *DefaultService) openingNumbersTaken(ctx context.Context, resolved tenant.ResolvedScope, documents []types.OpeningDocument) (map[string]bool, error) {
	numbers := map[string][]string{}
	for _, d := range documents {
		if d.Number != "" {
			numbers[d.Side] = append(numbers[d.Side], d.Number)
		}
	}
	taken := map[string]bool{}
	for side, field := range map[string]string{types.SideReceivable: "invoice_number", types.SidePayable: "supplier_invoice_ref"} {
		for _, batch := range batches(numbers[side]) {
			filters := map[string]any{field: map[string]any{"$in": batch}, "deleted_at": nil}
			if err := s.eachRow(ctx, resolved, "Invoice", filters, []string{"id", field, "supplier_id", "invoice_type", "status"}, func(row map[string]any) {
				// A cancelled bill can be entered again; a customer
				// document keeps its number for good.
				if status := lowerStatus(row["status"]); side == types.SidePayable && (status == "cancelled" || status == "voided") {
					return
				}
				d := types.OpeningDocument{Side: side, Number: conv.AsString(row[field]), PartyID: crud.Stringify(row["supplier_id"]), Kind: types.OpeningInvoice}
				if invoicekind.Classify(crud.Stringify(row["invoice_type"])).IsCredit() {
					d.Kind = types.OpeningCredit
				}
				taken[openingNumberKey(d)] = true
			}); err != nil {
				return nil, err
			}
		}
	}
	return taken, nil
}

// planOpeningSeries finds the document numbers that this system's own series
// would give later, so posting moves the series past them.
func (s *DefaultService) planOpeningSeries(ctx context.Context, resolved tenant.ResolvedScope, p *openingPlan) error {
	for _, kind := range []invoicekind.Kind{invoicekind.Sales, invoicekind.SalesCredit, invoicekind.Purchase, invoicekind.PurchaseCredit} {
		series, format := invoiceSeries(kind)
		prefix := strings.TrimSuffix(format(0), "000000")
		var last int64
		for _, d := range p.open {
			digits, own := strings.CutPrefix(d.Number, prefix)
			n, err := strconv.ParseInt(digits, 10, 64)
			if err == nil && own && d.Side == types.SideReceivable && n > last && format(n) == d.Number {
				last = n
			}
		}
		if last == 0 {
			continue
		}
		next, err := docnumber.Peek(ctx, s.deps.DB, resolved.TenantID, resolved.CompanyID, series)
		if err != nil {
			return err
		}
		if last >= next {
			p.series[series] = last
			p.note("New documents are numbered from %s, after the ones you bring in.", format(last+1))
		}
	}
	return nil
}
