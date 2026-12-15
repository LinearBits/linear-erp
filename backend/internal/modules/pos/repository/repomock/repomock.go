// Package repomock is the in-memory pos repository for tests, built on
// testutil.MockEntityRepository.
package repomock

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/testutil"

	postypes "github.com/LinearBits/linear-erp/internal/modules/pos/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/tender"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/store"
)

// New returns the mock repository backed by m.
func New(m *testutil.MockEntityRepository) *Repository {
	return &Repository{MockEntityRepository: m}
}

type Repository struct {
	*testutil.MockEntityRepository
}

func (r *Repository) IncrementSessionTotals(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	total float64,
	transactionDelta int,
	cashDelta, cardDelta, mobileDelta float64,
) error {
	sess, err := r.Sessions().GetByID(ctx, tenantID, companyID, sessionID)
	if err != nil {
		return err
	}
	if st := strings.ToLower(strings.TrimSpace(sess.Status)); st != "" && st != "open" {
		return apperr.Conflict("cashier session is not open").WithDetails(map[string]any{"reason": "session_not_open"})
	}
	sess.TotalSales += total
	sess.TotalTransactions += int32(transactionDelta)
	sess.TotalCash += cashDelta
	sess.TotalCard += cardDelta
	sess.TotalMobile += mobileDelta
	if err := r.Sessions().Update(ctx, sess); err != nil {
		return err
	}
	if cashDelta == 0 || sess.RegisterID == "" {
		return nil
	}
	reg, err := r.Registers().GetByID(ctx, tenantID, companyID, sess.RegisterID)
	if err != nil {
		return err
	}
	reg.CurrentBalance = addBalance(reg.CurrentBalance, cashDelta)
	return r.Registers().Update(ctx, reg)
}

func (r *Repository) IncrementSessionRefunds(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	amount float64,
) error {
	sess, err := r.Sessions().GetByID(ctx, tenantID, companyID, sessionID)
	if err != nil {
		return err
	}
	if st := strings.ToLower(strings.TrimSpace(sess.Status)); st != "" && st != "open" {
		return apperr.Conflict("cashier session is not open").WithDetails(map[string]any{"reason": "session_not_open"})
	}
	sess.TotalRefunds += amount
	return r.Sessions().Update(ctx, sess)
}

func (r *Repository) IncrementRegisterBalance(
	ctx context.Context,
	tenantID, companyID, registerID string,
	delta float64,
) error {
	reg, err := r.Registers().GetByID(ctx, tenantID, companyID, registerID)
	if err != nil {
		return err
	}
	reg.CurrentBalance = addBalance(reg.CurrentBalance, delta)
	return r.Registers().Update(ctx, reg)
}

func (r *Repository) SumSessionCashMovements(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (cashIn, cashOut float64, err error) {
	if sessionID == "" {
		return 0, 0, nil
	}
	in, out, err := r.SumSessionsCashMovements(ctx, tenantID, companyID, []string{sessionID})
	if err != nil {
		return 0, 0, err
	}
	return in[sessionID], out[sessionID], nil
}

func (r *Repository) SumSessionsCashMovements(
	ctx context.Context,
	tenantID, companyID string,
	sessionIDs []string,
) (cashIn, cashOut map[string]float64, err error) {
	cashIn = make(map[string]float64, len(sessionIDs))
	cashOut = make(map[string]float64, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		if sessionID == "" {
			continue
		}
		movements, _, err := r.MockEntityRepository.List(ctx, "CashMovement", map[string]any{
			"tenant_id":  tenantID,
			"company_id": companyID,
			"session_id": sessionID,
		}, 5000, 0)
		if err != nil {
			return nil, nil, err
		}
		for _, movement := range movements {
			if strings.EqualFold(conv.AsString(movement["reference_type"]), postypes.SessionVarianceReferenceType) {
				continue
			}
			signed := postypes.CashMovementSignedAmount(conv.AsString(movement["movement_type"]), conv.ToFloat64(movement["amount"]))
			if signed >= 0 {
				cashIn[sessionID] += signed
			} else {
				cashOut[sessionID] -= signed
			}
		}
	}
	return cashIn, cashOut, nil
}

func (r *Repository) LockSessionStatus(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (string, error) {
	sess, err := r.Sessions().GetByID(ctx, tenantID, companyID, sessionID)
	if err != nil {
		return "", err
	}
	return sess.Status, nil
}

// SumSessionCashSales mirrors the POS repository: cash payment rows of the
// session's completed, non-refund sales, recorded up to the close once the
// session is closed.
func (r *Repository) SumSessionCashSales(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (float64, error) {
	if sessionID == "" {
		return 0, nil
	}
	totals, err := r.SumSessionsCashSales(ctx, tenantID, companyID, []string{sessionID})
	if err != nil {
		return 0, err
	}
	return totals[sessionID], nil
}

func (r *Repository) SumSessionsCashSales(
	ctx context.Context,
	tenantID, companyID string,
	sessionIDs []string,
) (map[string]float64, error) {
	out := make(map[string]float64, len(sessionIDs))
	for _, sessionID := range sessionIDs {
		if sessionID == "" {
			continue
		}
		total, err := r.sumOneSessionCashSales(ctx, tenantID, companyID, sessionID)
		if err != nil {
			return nil, err
		}
		out[sessionID] = total
	}
	return out, nil
}

func (r *Repository) sumOneSessionCashSales(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (float64, error) {
	session, err := r.MockEntityRepository.Get(ctx, "CashierSession", sessionID)
	if err != nil {
		return 0, err
	}
	var cutoff time.Time
	if conv.AsString(session["status"]) != "open" {
		cutoff = conv.ToTime(session["closed_at"])
	}
	sales, _, err := r.MockEntityRepository.List(ctx, "Sale", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"session_id": sessionID,
	}, 5000, 0)
	if err != nil {
		return 0, err
	}
	var total float64
	for _, sale := range sales {
		status := strings.ToLower(strings.TrimSpace(fmt.Sprint(sale["status"])))
		if status == "cancelled" || status == "pending" || status == "voided" {
			continue
		}
		if conv.ToBool(sale["is_refund"]) || conv.ToFloat64(sale["total"]) < 0 {
			continue
		}
		if created := conv.ToTime(sale["created_at"]); !cutoff.IsZero() && created.After(cutoff) {
			continue
		}
		payments, _, err := r.MockEntityRepository.List(ctx, "Payment", map[string]any{
			"reference_type": "sale",
			"reference_id":   sale["id"],
		}, 5000, 0)
		if err != nil {
			return 0, err
		}
		for _, p := range payments {
			method := strings.ToLower(strings.TrimSpace(conv.AsString(p["payment_method"])))
			pStatus := strings.ToLower(conv.AsString(p["status"]))
			if (method != "cash" && method != "cash_payment") || conv.AsString(p["payment_type"]) == "void_reversal" ||
				strings.EqualFold(conv.AsString(p["direction"]), "outflow") ||
				pStatus == "failed" || pStatus == "cancelled" || pStatus == "pending" {
				continue
			}
			total += conv.ToFloat64(p["amount"])
		}
	}
	return total, nil
}

func (r *Repository) SumSessionTenders(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (map[string]float64, error) {
	out := map[string]float64{}
	sales, cutoff, err := r.sessionLedgerSales(ctx, tenantID, companyID, sessionID)
	if err != nil {
		return nil, err
	}
	_ = cutoff
	for _, sale := range sales {
		payments, _, err := r.MockEntityRepository.List(ctx, "Payment", map[string]any{
			"reference_type": "sale",
			"reference_id":   sale["id"],
		}, 5000, 0)
		if err != nil {
			return nil, err
		}
		for _, p := range payments {
			pStatus := strings.ToLower(conv.AsString(p["status"]))
			if conv.AsString(p["payment_type"]) == "void_reversal" ||
				strings.EqualFold(conv.AsString(p["direction"]), "outflow") ||
				pStatus == "failed" || pStatus == "cancelled" || pStatus == "pending" {
				continue
			}
			out[tender.Key(conv.AsString(p["payment_method"]))] += conv.ToFloat64(p["amount"])
		}
	}
	return out, nil
}

func (r *Repository) SumSessionSalesLedger(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) (total, tax float64, count int64, err error) {
	sales, _, err := r.sessionLedgerSales(ctx, tenantID, companyID, sessionID)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, sale := range sales {
		total += conv.ToFloat64(sale["total"])
		tax += conv.ToFloat64(sale["tax"])
		count++
	}
	return total, tax, count, nil
}

func (r *Repository) sessionLedgerSales(
	ctx context.Context,
	tenantID, companyID, sessionID string,
) ([]map[string]any, time.Time, error) {
	if sessionID == "" {
		return nil, time.Time{}, nil
	}
	session, err := r.MockEntityRepository.Get(ctx, "CashierSession", sessionID)
	if err != nil {
		return nil, time.Time{}, err
	}
	var cutoff time.Time
	if conv.AsString(session["status"]) != "open" {
		cutoff = conv.ToTime(session["closed_at"])
	}
	sales, _, err := r.MockEntityRepository.List(ctx, "Sale", map[string]any{
		"tenant_id":  tenantID,
		"company_id": companyID,
		"session_id": sessionID,
	}, 5000, 0)
	if err != nil {
		return nil, cutoff, err
	}
	out := make([]map[string]any, 0, len(sales))
	for _, sale := range sales {
		status := strings.ToLower(strings.TrimSpace(fmt.Sprint(sale["status"])))
		if status == "cancelled" || status == "pending" || status == "voided" {
			continue
		}
		if conv.ToBool(sale["is_refund"]) || conv.ToFloat64(sale["total"]) < 0 {
			continue
		}
		if created := conv.ToTime(sale["created_at"]); !cutoff.IsZero() && created.After(cutoff) {
			continue
		}
		out = append(out, sale)
	}
	return out, cutoff, nil
}

// TouchOpenSession mirrors the POS repository heartbeat: only an open session
// is touched; the current status is returned either way.
func (r *Repository) TouchOpenSession(ctx context.Context, _, _, sessionID string) (string, error) {
	row, err := r.MockEntityRepository.Get(ctx, "CashierSession", sessionID)
	if err != nil {
		return "", err
	}
	status := conv.AsString(row["status"])
	if status == "open" {
		if _, err := r.MockEntityRepository.Update(ctx, "CashierSession", sessionID, map[string]any{"last_heartbeat": time.Now().UTC()}); err != nil {
			return "", err
		}
	}
	return status, nil
}

// SubmitBlindCount mirrors the POS repository: the first count submitted for
// an open session is kept (raw_payload.blind_count) and returned.
func (r *Repository) SubmitBlindCount(ctx context.Context, _, _, sessionID string, counted float64) (float64, bool, error) {
	row, err := r.MockEntityRepository.Get(ctx, "CashierSession", sessionID)
	if err != nil {
		return 0, false, err
	}
	if conv.AsString(row["status"]) != "open" {
		return 0, false, nil
	}
	payload, _ := row["raw_payload"].(map[string]any)
	if kept, ok := payload["blind_count"]; ok {
		return conv.ToFloat64(kept), true, nil
	}
	next := map[string]any{}
	for k, v := range payload {
		next[k] = v
	}
	next["blind_count"] = counted
	if _, err := r.MockEntityRepository.Update(ctx, "CashierSession", sessionID, map[string]any{"raw_payload": next}); err != nil {
		return 0, false, err
	}
	return counted, true, nil
}

func (r *Repository) RecordPosProductClick(
	ctx context.Context,
	tenantID, companyID, userID, productID string,
) error {
	return nil
}

func (r *Repository) ListFrequentProducts(
	ctx context.Context,
	tenantID, companyID string,
	limit, offset int32,
) ([]map[string]any, int64, error) {
	return []map[string]any{}, 0, nil
}

func (r *Repository) AdjustSessionTotalsForVoid(
	ctx context.Context,
	tenantID, companyID, sessionID string,
	saleTotal float64,
	cashDelta float64,
	cardDelta float64,
	mobileDelta float64,
) error {
	sess, err := r.Sessions().GetByID(ctx, tenantID, companyID, sessionID)
	if err != nil {
		return err
	}
	if st := strings.ToLower(strings.TrimSpace(sess.Status)); st != "" && st != "open" {
		return apperr.Conflict("the sale belongs to a closed POS session and can no longer be voided; process a return instead").
			WithDetails(map[string]any{"reason": "session_closed"})
	}
	sess.TotalSales -= saleTotal
	sess.TotalTransactions--
	sess.TotalCash += cashDelta
	sess.TotalCard += cardDelta
	sess.TotalMobile += mobileDelta
	if err := r.Sessions().Update(ctx, sess); err != nil {
		return err
	}
	if cashDelta == 0 || sess.RegisterID == "" {
		return nil
	}
	reg, err := r.Registers().GetByID(ctx, tenantID, companyID, sess.RegisterID)
	if err != nil {
		return err
	}
	reg.CurrentBalance = addBalance(reg.CurrentBalance, cashDelta)
	return r.Registers().Update(ctx, reg)
}

func (r *Repository) Registers() store.Repository[postypes.Register] {
	return testutil.NewMockGenericRepository[postypes.Register](r.MockEntityRepository, "Register")
}

func (r *Repository) CashMovements() store.Repository[postypes.CashMovement] {
	return testutil.NewMockGenericRepository[postypes.CashMovement](r.MockEntityRepository, "CashMovement")
}

func (r *Repository) Sessions() store.Repository[postypes.CashierSession] {
	return testutil.NewMockGenericRepository[postypes.CashierSession](r.MockEntityRepository, "CashierSession")
}

var errNoRemoteApprovals = errors.New("mock POS repository: no remote approvals")

// CreateRemoteApproval is not kept by the mock.
func (r *Repository) CreateRemoteApproval(context.Context, string, string, postypes.RemoteApproval) error {
	return errNoRemoteApprovals
}

// LockRemoteApproval is not kept by the mock.
func (r *Repository) LockRemoteApproval(context.Context, string, string, string) (postypes.RemoteApproval, error) {
	return postypes.RemoteApproval{}, errNoRemoteApprovals
}

// UpdateRemoteApproval is not kept by the mock.
func (r *Repository) UpdateRemoteApproval(context.Context, string, string, postypes.RemoteApproval, map[string]any) error {
	return errNoRemoteApprovals
}

var _ postypes.POSRepository = (*Repository)(nil)

func addBalance(balance *float64, delta float64) *float64 {
	next := delta
	if balance != nil {
		next += *balance
	}
	return &next
}
