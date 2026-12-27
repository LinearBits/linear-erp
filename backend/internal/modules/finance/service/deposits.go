package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/paymentflow"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	"github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/taxsettings"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Money taken before the sale. A deposit is a completed payment of type
// customer_deposit that names the document it was paid for. It is owed back on
// the customer credit liability account, with the store credit customers hold,
// until it is used, and only its own document uses it: the readers of the
// receivable list the payment types they count and leave this one out, so it is
// not offered to another invoice of the customer, refunded with their credit or
// netted off what they owe. deposit_uses says what became of it (applied,
// refunded, kept), and what it holds is its amount less its live uses.
//
// Applying it to an invoice moves the money from the liability to the
// receivable; that journal belongs to the use and is reversed with it.
const depositLiability = "customer_credit_liability"

// depositScope is the company a deposit is worked on in.
type depositScope struct {
	tenantID, companyID string
	base                string
	decimals            int
}

func (d depositScope) round(v float64) float64 { return money.Round(v, d.decimals) }

func (d depositScope) minor(v float64) int64 { return money.ToMinor(v, d.decimals) }

func (d depositScope) text(v float64) string {
	return fmt.Sprintf("%s %.*f", d.base, d.decimals, v)
}

func (s *DefaultService) depositScope(ctx context.Context) (depositScope, error) {
	resolved, err := tenant.ResolveScope(ctx, "", "")
	if err != nil {
		return depositScope{}, err
	}
	if resolved.CompanyID == "" {
		return depositScope{}, apperr.Validation("choose a company to work with deposits")
	}
	base, err := s.companyBaseCurrency(ctx, resolved.TenantID, resolved.CompanyID)
	if err != nil {
		return depositScope{}, err
	}
	return depositScope{tenantID: resolved.TenantID, companyID: resolved.CompanyID, base: base, decimals: money.Decimals(base)}, nil
}

// depositAmount checks an amount of money is whole minor units of the
// company's currency.
func (d depositScope) amount(v float64) (float64, error) {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, apperr.Validation("amount must be positive")
	}
	if _, whole := ledgerMinor(v, d.decimals); !whole {
		return 0, apperr.Validation(fmt.Sprintf("amount must be a whole number of %s minor units (%d decimals)", d.base, d.decimals))
	}
	return d.round(v), nil
}

// depositDay is the day a deposit is taken or let go of: the one asked for,
// else today, never later than today.
func (s *DefaultService) depositDay(ctx context.Context, companyID, asked string) (time.Time, error) {
	today := s.voidDay(ctx, companyID)
	if asked = strings.TrimSpace(asked); asked == "" {
		return today, nil
	}
	day, err := time.Parse(time.DateOnly, asked)
	if err != nil {
		return time.Time{}, apperr.Validation("the date must be a YYYY-MM-DD date")
	}
	if day.After(today) {
		return time.Time{}, apperr.Validation("The date is in the future. Use today or an earlier date.")
	}
	return day, nil
}

func validDepositOwner(o plugincaps.DepositOwner) (plugincaps.DepositOwner, error) {
	o.Type, o.ID, o.Number = lowerStatus(o.Type), strings.TrimSpace(o.ID), strings.TrimSpace(o.Number)
	if o.Type == "" || o.ID == "" {
		return o, apperr.Validation("a deposit names the document it is for")
	}
	return o, nil
}

// heldDeposit is a deposit with what became of it.
type heldDeposit struct {
	row    map[string]any
	id     string
	number string
	// amount and tax are what came in and the tax booked of it; held and
	// taxHeld what is left of them.
	amount, tax, held, taxHeld float64
	day                        time.Time
	liability, taxAccount      string
	uses                       []types.DepositUse
}

func (h *heldDeposit) live() bool {
	return paymentStatusPostable(crud.Stringify(h.row["status"])) && !conv.ToBool(h.row["voided"]) && h.row["voided_at"] == nil
}

// taxOf is the tax in take of what the deposit holds: all that is left with the
// last of it, so a deposit used in parts takes back exactly the tax it booked.
func (h *heldDeposit) taxOf(take float64, d depositScope) float64 {
	if h.taxHeld <= 0 || h.amount <= 0 {
		return 0
	}
	if d.minor(take) >= d.minor(h.held) {
		return h.taxHeld
	}
	return math.Min(d.round(h.tax*take/h.amount), h.taxHeld)
}

func (h *heldDeposit) use(u types.DepositUse, d depositScope) {
	h.uses = append(h.uses, u)
	h.held, h.taxHeld = d.round(h.held-u.Amount), d.round(h.taxHeld-u.TaxAmount)
}

// depositColumns are the payment columns a deposit is read from.
var depositColumns = []string{
	"id", "tenant_id", "company_id", "payment_number", "payment_type", "payment_method", "status", "voided", "voided_at",
	"amount", "currency", "paid_at", "reference_type", "reference_id", "reference_number", "customer_id", "customer_name",
	"raw_payload", "created_at", "updated_at",
}

// depositsOf lists a document's deposits, oldest first, voided ones among them
// with nothing held. With lock they are locked for the caller's transaction.
func (s *DefaultService) depositsOf(ctx context.Context, d depositScope, owner plugincaps.DepositOwner, lock bool) ([]*heldDeposit, error) {
	var rows []map[string]any
	const pageSize int32 = 200
	for offset := int32(0); ; offset += pageSize {
		filters := map[string]any{
			"tenant_id": d.tenantID, "company_id": d.companyID, "payment_type": types.PaymentTypeCustomerDeposit,
			"reference_type": owner.Type, "reference_id": owner.ID, "__skip_total": true, "__fields": depositColumns,
		}
		list := s.payments.Repo().List
		if lock {
			list = s.payments.Repo().ListForUpdate
		}
		page, _, err := list(ctx, "Payment", filters, pageSize, offset)
		if err != nil {
			return nil, fmt.Errorf("list deposits: %w", err)
		}
		rows = append(rows, page...)
		if int32(len(page)) < pageSize {
			break
		}
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, crud.Stringify(row["id"]))
	}
	uses, err := s.financeRepo.DepositUses(ctx, d.tenantID, d.companyID, ids)
	if err != nil {
		return nil, fmt.Errorf("deposit uses: %w", err)
	}
	out := make([]*heldDeposit, 0, len(rows))
	for _, row := range rows {
		out = append(out, readDeposit(row, uses, d))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].day.Equal(out[j].day) {
			return out[i].day.Before(out[j].day)
		}
		return out[i].number < out[j].number
	})
	return out, nil
}

func readDeposit(row map[string]any, uses []types.DepositUse, d depositScope) *heldDeposit {
	raw := decodeRefundRawPayload(row["raw_payload"])
	h := &heldDeposit{
		row: row, id: crud.Stringify(row["id"]), number: crud.Stringify(row["payment_number"]),
		amount: d.round(conv.ToFloat64(row["amount"])), tax: d.round(conv.ToFloat64(raw["tax_amount"])),
		day:       parseJournalDate(row["paid_at"]),
		liability: crud.Stringify(raw["liability_account_id"]), taxAccount: crud.Stringify(raw["tax_account_id"]),
	}
	if h.live() {
		h.held, h.taxHeld = h.amount, h.tax
	}
	for _, u := range uses {
		if u.DepositID != h.id {
			continue
		}
		if u.Voided || !h.live() {
			h.uses = append(h.uses, u)
			continue
		}
		h.use(u, d)
	}
	return h
}

func heldTotal(deposits []*heldDeposit, d depositScope) float64 {
	var total float64
	for _, h := range deposits {
		total += h.held
	}
	return d.round(total)
}

// HoldDeposit takes money for a document: the payment, the journal (the
// tender's account against the liability) and, for cash at a till, its drawer.
// A deposit for a sales order that already has unpaid invoices settles them.
func (s *DefaultService) HoldDeposit(ctx context.Context, req plugincaps.HoldDepositRequest) (*plugincaps.Deposit, error) {
	ctx = s.ContextWithOp(ctx, "HoldDeposit")
	owner, err := validDepositOwner(req.For)
	if err != nil {
		return nil, err
	}
	key := strings.TrimSpace(req.IdempotencyKey)
	if key == "" {
		return nil, apperr.Validation("idempotency_key is required")
	}
	method := strings.ToLower(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "cash"
	}
	if _, err := paymentMethodPostingSymbol(method); err != nil {
		return nil, apperr.Validation("a deposit is paid in cash, by card, or by bank transfer or check")
	}
	d, err := s.depositScope(ctx)
	if err != nil {
		return nil, err
	}
	amount, err := d.amount(req.Amount)
	if err != nil {
		return nil, err
	}
	day, err := s.depositDay(ctx, d.companyID, req.PaidOn)
	if err != nil {
		return nil, err
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(d.tenantID+"|"+d.companyID+"|deposit|"+key)).String()
	req.For, req.Amount, req.PaymentMethod = owner, amount, method

	if err := s.lockCustomerBeforeJournal(ctx, req.CustomerID); err != nil {
		return nil, err
	}
	var out *plugincaps.Deposit
	err = s.withJournalPostingTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		existing, err := s.payments.Repo().Get(txCtx, "Payment", id)
		if err != nil && !apperr.IsNotFound(err) {
			return fmt.Errorf("load deposit: %w", err)
		}
		if existing != nil {
			out, err = s.replayDeposit(txCtx, d, req, existing)
			return err
		}
		if err := s.recordDeposit(txCtx, d, req, id, day); err != nil {
			return err
		}
		if owner.Type == plugincaps.DepositForSalesOrder {
			if err := s.applyOrderDeposits(txCtx, d, owner.ID); err != nil {
				return err
			}
			if err := s.syncOrderPaymentStatus(txCtx, d.tenantID, d.companyID, owner.ID, true); err != nil {
				return err
			}
		}
		out, err = s.depositByID(txCtx, d, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !out.Replayed {
		logging.LogAuditTrail(ctx, "finance.deposit.received", "Payment", out.ID, "hold_deposit",
			slog.String("reference_type", owner.Type), slog.String("reference_id", owner.ID))
	}
	return out, nil
}

func (s *DefaultService) replayDeposit(ctx context.Context, d depositScope, req plugincaps.HoldDepositRequest, stored map[string]any) (*plugincaps.Deposit, error) {
	same := rowInScope(stored, d.tenantID, d.companyID) &&
		crud.Stringify(stored["payment_type"]) == types.PaymentTypeCustomerDeposit &&
		strings.EqualFold(crud.Stringify(stored["payment_method"]), req.PaymentMethod) &&
		d.minor(conv.ToFloat64(stored["amount"])) == d.minor(req.Amount)
	// A quotation's deposit is its order's once it is converted.
	if owner := crud.Stringify(stored["reference_id"]); same && owner != req.For.ID && req.For.Type != plugincaps.DepositForQuotation {
		same = false
	}
	if !same {
		return nil, apperr.Conflict("idempotency_key already belongs to a different payment")
	}
	out, err := s.depositByID(ctx, d, crud.Stringify(stored["id"]))
	if err != nil {
		return nil, err
	}
	out.Replayed = true
	return out, nil
}

func (s *DefaultService) depositByID(ctx context.Context, d depositScope, id string) (*plugincaps.Deposit, error) {
	row, err := s.payments.Repo().Get(ctx, "Payment", id)
	if err != nil {
		return nil, fmt.Errorf("load deposit: %w", err)
	}
	uses, err := s.financeRepo.DepositUses(ctx, d.tenantID, d.companyID, []string{id})
	if err != nil {
		return nil, fmt.Errorf("deposit uses: %w", err)
	}
	out := publicDeposit(readDeposit(row, uses, d), depositNames{})
	return &out, nil
}

// recordDeposit writes the payment, its journal and the drawer's pay-in.
func (s *DefaultService) recordDeposit(ctx context.Context, d depositScope, req plugincaps.HoldDepositRequest, id string, day time.Time) error {
	customerID := strings.TrimSpace(req.CustomerID)
	customerName := ""
	if customerID != "" {
		customer, err := s.lockDepositCustomer(ctx, d, customerID)
		if err != nil {
			return err
		}
		customerName = strings.TrimSpace(crud.Stringify(customer["full_name"]))
	}
	account, accountType, err := s.paymentCashAccount(ctx, d.tenantID, d.companyID,
		&types.Payment{PaymentMethod: req.PaymentMethod, PaymentAccountID: strings.TrimSpace(req.PaymentAccountID)}, false)
	if err != nil {
		return err
	}
	liability, err := s.postingAccount(ctx, d.tenantID, d.companyID, depositLiability)
	if err != nil {
		return err
	}
	tax, taxAccount, err := s.depositTax(ctx, d, req)
	if err != nil {
		return err
	}
	number, err := allocatePaymentNumber(ctx, s.deps.DB, d.tenantID, d.companyID, docnumber.PaymentSeries, docnumber.PaymentPrefix)
	if err != nil {
		return fmt.Errorf("payment number: %w", err)
	}
	reference := strings.TrimSpace(req.Reference)
	now := time.Now()
	row := map[string]any{
		"id": id, "tenant_id": d.tenantID, "company_id": d.companyID,
		"payment_type": types.PaymentTypeCustomerDeposit, "payment_number": number, "direction": paymentflow.In, "status": "completed",
		"reference_type": req.For.Type, "reference_id": req.For.ID, "reference_number": reference,
		"amount": req.Amount, "currency": d.base, "exchange_rate": 1, "paid_at": day, "payment_method": req.PaymentMethod,
		"raw_payload": map[string]any{
			"source": types.PaymentTypeCustomerDeposit, "document_number": req.For.Number, "notes": strings.TrimSpace(req.Notes),
			"liability_account_id": liability, "tax_account_id": taxAccount, "tax_amount": tax,
			"register_id": strings.TrimSpace(req.RegisterID), "session_id": strings.TrimSpace(req.SessionID),
			"idempotency_key": strings.TrimSpace(req.IdempotencyKey),
		},
		"created_at": now, "updated_at": now,
	}
	if ref := strings.TrimSpace(req.PaymentAccountID); ref != "" {
		row["payment_account_id"], row["bank_account"] = account, account
	}
	if customerID != "" {
		row["customer_id"], row["customer_name"] = customerID, customerName
	}
	if caller := strings.TrimSpace(tenant.FromContext(ctx).UserID); caller != "" {
		row["created_by"], row["created_by_id"] = caller, caller
	}
	if _, err := s.payments.Repo().Create(ctx, "Payment", row); err != nil {
		return fmt.Errorf("record deposit: %w", err)
	}
	what := "Deposit " + number + depositFor(req.For)
	cashNote := what
	if reference != "" {
		cashNote += " (" + reference + ")"
	}
	lines := []types.TransactionLedger{
		{AccountID: account, AccountType: accountType, Debit: req.Amount, Notes: cashNote},
		{AccountID: liability, AccountType: depositLiability, CustomerID: customerID, Credit: d.round(req.Amount - tax), Notes: what},
	}
	if tax > 0 {
		lines = append(lines, types.TransactionLedger{AccountID: taxAccount, AccountType: "sales_tax_payable", Credit: tax, Notes: "Tax in " + strings.ToLower(what[:1]) + what[1:]})
	}
	if err := s.postDepositJournal(ctx, d, depositJournal{
		key: documentJournalKey("payment", id), paymentID: id, number: number, day: day,
		description: what, registerID: strings.TrimSpace(req.RegisterID),
	}, lines); err != nil {
		return err
	}
	if err := s.moveDepositCash(ctx, d, depositCash{
		paymentID: id, number: number, method: req.PaymentMethod, registerID: req.RegisterID, sessionID: req.SessionID,
		movement: "pay_in", paymentType: types.PaymentTypeCustomerDeposit, notes: what, amount: req.Amount,
	}); err != nil {
		return err
	}
	if req.For.Type == plugincaps.DepositForOnlineOrder {
		// The card provider has the guest's money already.
		ctx = rulehooks.Settled(ctx)
	}
	return s.announce(ctx, "Payment", id, events.PaymentReceived, nil, map[string]any{
		"id": id, "payment_number": number, "payment_type": types.PaymentTypeCustomerDeposit, "direction": paymentflow.In,
		"amount": req.Amount, "currency": d.base, "payment_method": req.PaymentMethod, "customer_id": customerID,
		"reference_type": req.For.Type, "reference_id": req.For.ID, "reference_number": reference,
	})
}

func depositFor(o plugincaps.DepositOwner) string {
	if o.Number == "" {
		return ""
	}
	return " for " + o.Number
}

// lockDepositCustomer locks the customer, so the settlements of one customer
// take turns.
func (s *DefaultService) lockDepositCustomer(ctx context.Context, d depositScope, id string) (map[string]any, error) {
	rows, _, err := s.Repo().ListForUpdate(ctx, "Customer", map[string]any{
		"id": id, "tenant_id": d.tenantID, "company_id": d.companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock customer: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("Customer", id)
	}
	return rows[0], nil
}

// depositTax is the output tax a deposit books when it comes in: nothing
// unless the company books tax on deposits (Settings, Tax), else its share of
// the tax in the document.
func (s *DefaultService) depositTax(ctx context.Context, d depositScope, req plugincaps.HoldDepositRequest) (float64, string, error) {
	if req.DocumentTotal <= 0 || req.DocumentTax <= 0 || req.DocumentTax >= req.DocumentTotal {
		return 0, "", nil
	}
	settings, err := taxsettings.Load(ctx, s.Repo(), d.companyID)
	if err != nil {
		return 0, "", fmt.Errorf("tax settings: %w", err)
	}
	if !settings.TaxOnDeposits {
		return 0, "", nil
	}
	tax := d.round(req.Amount * req.DocumentTax / req.DocumentTotal)
	if tax <= 0 || tax >= req.Amount {
		return 0, "", nil
	}
	account, err := s.postingAccount(ctx, d.tenantID, d.companyID, "sales_tax_payable")
	return tax, account, err
}

type depositJournal struct {
	key, paymentID, number, description, registerID string
	day                                             time.Time
}

// postDepositJournal posts one of a deposit's journals. All of them reference
// the deposit's (or the refund's) payment, which is how the tax report tells
// the tax on deposits from the tax on invoices.
func (s *DefaultService) postDepositJournal(ctx context.Context, d depositScope, j depositJournal, lines []types.TransactionLedger) error {
	var total float64
	posted := lines[:0]
	for _, l := range lines {
		if l.Debit == 0 && l.Credit == 0 {
			continue
		}
		l.Status = "posted"
		total += l.Debit
		posted = append(posted, l)
	}
	total = d.round(total)
	now := time.Now()
	journal := &types.Journal{
		BaseModel:   types.BaseModel{ID: uuid.New().String(), TenantID: d.tenantID, CompanyID: d.companyID, CreatedAt: now, UpdatedAt: now},
		JournalType: "payment", Status: "posted", ReferenceType: "payment", ReferenceID: j.paymentID, ReferenceNumber: j.number,
		DedupeKey: j.key, TotalDebit: total, TotalCredit: total, IsAutoGenerated: true, Description: j.description, JournalDate: &j.day,
	}
	if j.registerID != "" {
		journal.CostSource = plugincaps.CostSource{RegisterID: j.registerID}
	}
	stampLedgerLines(posted, journal)
	if err := s.persistJournal(ctx, journal, posted); err != nil {
		return fmt.Errorf("post deposit journal: %w", err)
	}
	return nil
}

type depositCash struct {
	paymentID, number, method, registerID, sessionID string
	movement, paymentType, notes                     string
	amount                                           float64
}

// moveDepositCash puts cash taken at a till into its drawer, or takes a cash
// refund out of it. The rules of the company are asked about the payment after
// that, and the audit trail has the movement only when they let it through.
func (s *DefaultService) moveDepositCash(ctx context.Context, d depositScope, m depositCash) error {
	registerID := strings.TrimSpace(m.registerID)
	if registerID == "" || tender.Classify(m.method) != tender.Cash {
		return nil
	}
	_, err := s.posOps.AdjustRegisterCash(audit.OnlyCommitted(ctx), plugincaps.AdjustRegisterCashOpsRequest{
		RegisterID: registerID, SessionID: strings.TrimSpace(m.sessionID), Type: m.movement, Amount: m.amount,
		Reason: m.paymentType, TenantID: d.tenantID, CompanyID: d.companyID,
		ReferenceType: m.paymentType, ReferenceID: m.paymentID, ReferenceNumber: m.number, Notes: m.notes,
		IdempotencyKey: "deposit-cash:" + m.paymentID,
	})
	return err
}
