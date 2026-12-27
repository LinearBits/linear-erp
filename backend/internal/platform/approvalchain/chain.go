// Package approvalchain routes approval requests through approval chains: for
// one record type and an optional amount range, a request passes through
// ordered stages, each decided by a role or a named user. A request keeps a
// snapshot of the chain it was routed by, so editing a chain never changes a
// request already in flight. Without a matching active chain a record is
// routed as before (the approval.route rule, or the record's own approve
// action).
package approvalchain

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// Entity is the entity name of approval chains; RequestEntity that of the
// approval requests a chain routes.
const (
	Entity        = "ApprovalChain"
	RequestEntity = "ApprovalWorkflow"
)

// Record types a chain can route: the records whose submission creates an
// approval request.
const (
	RecordPurchaseOrder = "purchase_order"
	RecordExpense       = "expense"
	// RecordLeaveRequest is a leave request; its amount is its working days.
	RecordLeaveRequest = "leave_request"
	// RecordPayrollRun is a calculated payroll run; its amount is its net pay.
	RecordPayrollRun = "payroll_run"
	// RecordStockCount is a submitted stock count; its amount is the value of
	// its variances at average cost (gains and losses both count).
	RecordStockCount = "stock_count"
	// RecordStockAdjustment is a stock adjustment above the user's role
	// limit; its amount is the value it moves at average cost.
	RecordStockAdjustment = "stock_adjustment"
	// RecordTimesheet is a submitted timesheet; its amount is its hours.
	RecordTimesheet = "timesheet"
	// RecordSalesOrder is a sales order being confirmed; its amount is its
	// total.
	RecordSalesOrder = "sales_order"
	// RecordCustomerCreditLimit is a customer credit limit change; its amount
	// is the limit asked for.
	RecordCustomerCreditLimit = "customer_credit_limit"
	// RecordJournalEntry is a manual journal being posted; its amount is its
	// total debit.
	RecordJournalEntry = "journal_entry"
	// RecordBudget is a budget being approved; its amount is its total.
	RecordBudget = "budget"
	// RecordSupplierBill is a supplier bill being issued; its amount is its
	// total in the company's base currency (at the bill's own exchange rate,
	// else today's), or the combined total of the bills issued with it as the
	// supplier's one invoice (Batch).
	RecordSupplierBill = "supplier_bill"
	// RecordSupplierPayment is a supplier payment (a disbursement) or supplier
	// credit refund being completed; its amount is the payment's amount in
	// the company's base currency (at its own exchange rate, else today's).
	RecordSupplierPayment = "supplier_payment"
	// RecordCustomerRefund is a refund of a customer's credit balance being
	// paid out; its amount is the refund's amount in the company's base
	// currency, at the refund day's rate.
	RecordCustomerRefund = "customer_refund"
)

// RecordTypes lists the record types a chain can be set up for.
var RecordTypes = []string{RecordPurchaseOrder, RecordExpense, RecordLeaveRequest, RecordPayrollRun, RecordStockCount, RecordStockAdjustment, RecordTimesheet, RecordSalesOrder, RecordCustomerCreditLimit, RecordJournalEntry, RecordBudget, RecordSupplierBill, RecordSupplierPayment, RecordCustomerRefund}

// Limits of a chain, shared with the editor.
const (
	MaxNameRunes      = 120
	MaxStageNameRunes = 80
	MaxStages         = 10
	MaxApprovals      = 10
	MaxSLAHours       = 720
)

// Approver types.
const (
	ApproverRole = "role"
	ApproverUser = "user"
)

// Approver is who decides a stage: everyone holding a role, or one user. A
// role is a built-in approver role (ApproverRoles), or a custom role of the
// company stored by its id with the built-in role it is based on and its name.
type Approver struct {
	Type   string `json:"type"`
	Role   string `json:"role,omitempty"`
	UserID string `json:"user_id,omitempty"`
	// BaseRole is the built-in role a custom role is based on; empty for a
	// built-in role.
	BaseRole string `json:"base_role,omitempty"`
	// Name is the custom role's name, for people reading the chain.
	Name string `json:"name,omitempty"`
}

// Token is how the approver is listed in a request's required_approvers: the
// role name, or "user:<id>".
func (a Approver) Token() string {
	if a.Type == ApproverUser {
		return "user:" + a.UserID
	}
	return a.Role
}

// Stage is one step of a chain.
type Stage struct {
	Name     string   `json:"name"`
	Approver Approver `json:"approver"`
	// Others may decide the stage as well as Approver. Only a route the
	// approval rule made has them.
	Others []Approver `json:"others,omitempty"`
	// RequiredApprovals is how many different approvers must approve before
	// the request moves on; 1 means any one of them.
	RequiredApprovals int `json:"required_approvals"`
	// SLAHours is how long the stage may stay open; 0 means no limit.
	SLAHours int `json:"sla_hours,omitempty"`
	// EscalateTo may also decide the stage once it is overdue.
	EscalateTo *Approver `json:"escalate_to,omitempty"`
}

// Chain is a stored approval chain.
type Chain struct {
	ID         string
	Name       string
	RecordType string
	MinAmount  *float64
	MaxAmount  *float64
	Active     bool
	Stages     []Stage
	CreatedAt  time.Time
}

// FromRow reads a chain from its entity row.
func FromRow(row map[string]any) (Chain, error) {
	chain := Chain{
		ID:         strings.TrimSpace(conv.AsString(row["id"])),
		Name:       strings.TrimSpace(conv.AsString(row["name"])),
		RecordType: strings.TrimSpace(conv.AsString(row["record_type"])),
		MinAmount:  optionalAmount(row["min_amount"]),
		MaxAmount:  optionalAmount(row["max_amount"]),
		Active:     conv.ToBool(row["is_active"]),
		CreatedAt:  conv.ToTime(row["created_at"]),
	}
	if err := decodeJSON(row["stages"], &chain.Stages); err != nil {
		return Chain{}, fmt.Errorf("read stages of approval chain %s: %w", chain.ID, err)
	}
	return chain, nil
}

func optionalAmount(value any) *float64 {
	if value == nil {
		return nil
	}
	amount, ok := conv.AsFloat64(value)
	if !ok {
		return nil
	}
	return &amount
}

// Covers reports whether amount falls in the chain's range; both ends are
// inclusive and an empty end is open.
func (c Chain) Covers(amount float64) bool {
	if c.MinAmount != nil && amount < *c.MinAmount {
		return false
	}
	if c.MaxAmount != nil && amount > *c.MaxAmount {
		return false
	}
	return true
}

// Select returns the chain that routes a record of recordType for amount: of
// the active chains covering it, the most specific one. A range closed at both
// ends is more specific than one closed at one end, which is more specific
// than an open one; then the narrower range, the higher floor and the lower
// ceiling win; equal chains are settled by the older one, then by id. It
// returns nil when no active chain covers the record.
func Select(chains []Chain, recordType string, amount float64) *Chain {
	var best *Chain
	for i := range chains {
		chain := &chains[i]
		if !chain.Active || chain.RecordType != recordType || len(chain.Stages) == 0 || !chain.Covers(amount) {
			continue
		}
		if best == nil || moreSpecific(chain, best) {
			best = chain
		}
	}
	return best
}

func moreSpecific(a, b *Chain) bool {
	if ab, bb := bounds(a), bounds(b); ab != bb {
		return ab > bb
	}
	if aw, bw := width(a), width(b); aw != bw {
		return aw < bw
	}
	if af, bf := floor(a), floor(b); af != bf {
		return af > bf
	}
	if ac, bc := ceiling(a), ceiling(b); ac != bc {
		return ac < bc
	}
	if !a.CreatedAt.Equal(b.CreatedAt) {
		return a.CreatedAt.Before(b.CreatedAt)
	}
	return a.ID < b.ID
}

func bounds(c *Chain) int {
	n := 0
	if c.MinAmount != nil {
		n++
	}
	if c.MaxAmount != nil {
		n++
	}
	return n
}

func width(c *Chain) float64 { return ceiling(c) - floor(c) }

func floor(c *Chain) float64 {
	if c.MinAmount == nil {
		return math.Inf(-1)
	}
	return *c.MinAmount
}

func ceiling(c *Chain) float64 {
	if c.MaxAmount == nil {
		return math.Inf(1)
	}
	return *c.MaxAmount
}

// Batch is records of one type submitted together as one document (an
// order's receipt bills issued as the supplier's one invoice): the chain
// covering their combined amount routes each of them, so splitting the
// document never takes it under a chain's lower bound.
type Batch struct {
	RecordType string
	RecordIDs  []string
	// Amount is the records' combined amount, in the company's base currency.
	Amount float64
}

type batchKey struct{}

// WithBatch submits the records of batch together, in ctx.
func WithBatch(ctx context.Context, batch Batch) context.Context {
	return context.WithValue(ctx, batchKey{}, batch)
}

// BatchOf is the batch ctx submits a record of recordType in, and the
// record's 1-based position in it; ok is false for a record submitted alone.
func BatchOf(ctx context.Context, recordType, recordID string) (batch Batch, position int, ok bool) {
	batch, ok = ctx.Value(batchKey{}).(Batch)
	if !ok || batch.RecordType != recordType {
		return Batch{}, 0, false
	}
	i := slices.Index(batch.RecordIDs, recordID)
	if i < 0 {
		return Batch{}, 0, false
	}
	return batch, i + 1, true
}

// Normalize checks a chain document (a create payload, or a stored row with
// an update merged over it) and writes its canonical values back into doc:
// trimmed name, known record type, amounts, and stages in their stored shape.
// A stage's role must be a built-in approver role or one of roles, the
// company's custom roles (LoadRoles), based on one.
func Normalize(doc map[string]any, roles Roles) error {
	name := strings.TrimSpace(conv.AsString(doc["name"]))
	switch {
	case name == "":
		return apperr.Validation("name the approval chain")
	case utf8.RuneCountInString(name) > MaxNameRunes:
		return apperr.Validation(fmt.Sprintf("the chain name must be at most %d characters", MaxNameRunes))
	}
	doc["name"] = name
	recordType := strings.ToLower(strings.TrimSpace(conv.AsString(doc["record_type"])))
	if !slices.Contains(RecordTypes, recordType) {
		return apperr.Validation("choose what the chain approves: " + strings.Join(RecordTypes, " or "))
	}
	doc["record_type"] = recordType
	minAmount, err := normalizeAmount(doc, "min_amount", "the amount from")
	if err != nil {
		return err
	}
	maxAmount, err := normalizeAmount(doc, "max_amount", "the amount to")
	if err != nil {
		return err
	}
	if minAmount != nil && maxAmount != nil && *minAmount > *maxAmount {
		return apperr.Validation("the amount from must not be above the amount to")
	}
	if value, set := doc["is_active"]; !set || value == nil {
		doc["is_active"] = true
	} else {
		doc["is_active"] = conv.ToBool(value)
	}
	var stages []Stage
	if err := decodeJSON(doc["stages"], &stages); err != nil {
		return apperr.Validation("the stages of the chain could not be read")
	}
	if len(stages) == 0 {
		return apperr.Validation("add at least one stage")
	}
	if len(stages) > MaxStages {
		return apperr.Validation(fmt.Sprintf("a chain can have at most %d stages", MaxStages))
	}
	for i := range stages {
		if err := normalizeStage(&stages[i], i+1, roles); err != nil {
			return err
		}
	}
	encoded, err := json.Marshal(stages)
	if err != nil {
		return fmt.Errorf("encode approval chain stages: %w", err)
	}
	doc["stages"] = json.RawMessage(encoded)
	return nil
}

func normalizeAmount(doc map[string]any, key, label string) (*float64, error) {
	raw, set := doc[key]
	if text, isText := raw.(string); !set || raw == nil || (isText && strings.TrimSpace(text) == "") {
		doc[key] = nil
		return nil, nil
	}
	amount, ok := conv.AsFloat64(raw)
	if !ok {
		return nil, apperr.Validation(label + " must be a number")
	}
	if amount < 0 {
		return nil, apperr.Validation(label + " must not be negative")
	}
	doc[key] = amount
	return &amount, nil
}

func normalizeStage(stage *Stage, number int, roles Roles) error {
	label := fmt.Sprintf("stage %d", number)
	stage.Name = strings.TrimSpace(stage.Name)
	switch {
	case stage.Name == "":
		return apperr.Validation("name " + label)
	case utf8.RuneCountInString(stage.Name) > MaxStageNameRunes:
		return apperr.Validation(fmt.Sprintf("the name of %s must be at most %d characters", label, MaxStageNameRunes))
	}
	if err := normalizeApprover(&stage.Approver, "choose who approves "+label, roles); err != nil {
		return err
	}
	if stage.RequiredApprovals == 0 {
		stage.RequiredApprovals = 1
	}
	if stage.RequiredApprovals < 1 || stage.RequiredApprovals > MaxApprovals {
		return apperr.Validation(fmt.Sprintf("%s needs between 1 and %d approvals", label, MaxApprovals))
	}
	if stage.Approver.Type == ApproverUser && stage.RequiredApprovals != 1 {
		return apperr.Validation(label + " is decided by one person, so it needs one approval")
	}
	if stage.SLAHours < 0 || stage.SLAHours > MaxSLAHours {
		return apperr.Validation(fmt.Sprintf("the time limit of %s must be at most %d hours (leave it empty for no limit)", label, MaxSLAHours))
	}
	if stage.EscalateTo != nil {
		if stage.SLAHours == 0 {
			// Nothing is ever overdue without a time limit.
			stage.EscalateTo = nil
			return nil
		}
		if err := normalizeApprover(stage.EscalateTo, "choose who "+label+" escalates to", roles); err != nil {
			return err
		}
	}
	return nil
}

func normalizeApprover(approver *Approver, missing string, roles Roles) error {
	approver.Type = strings.ToLower(strings.TrimSpace(approver.Type))
	approver.Role = strings.TrimSpace(approver.Role)
	approver.UserID = strings.TrimSpace(approver.UserID)
	switch approver.Type {
	case ApproverRole:
		if approver.Role == "" {
			return apperr.Validation(missing)
		}
		resolved, err := ResolveApproverRole(approver.Role, roles)
		if err != nil {
			return err
		}
		*approver = resolved
	case ApproverUser:
		if approver.UserID == "" {
			return apperr.Validation(missing)
		}
		*approver = Approver{Type: ApproverUser, UserID: approver.UserID}
	default:
		return apperr.Validation(missing)
	}
	return nil
}

// decodeJSON reads a JSON column as the entity store returns it (decoded, raw
// or text) into target. An empty value leaves target as it is.
func decodeJSON(value any, target any) error {
	var encoded []byte
	switch v := value.(type) {
	case nil:
		return nil
	case json.RawMessage:
		encoded = v
	case []byte:
		encoded = v
	case string:
		encoded = []byte(v)
	default:
		var err error
		if encoded, err = json.Marshal(v); err != nil {
			return err
		}
	}
	if len(strings.TrimSpace(string(encoded))) == 0 || string(encoded) == "null" {
		return nil
	}
	return json.Unmarshal(encoded, target)
}
