package service

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/finance/types" //nolint:depguard
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	paymentKeyField     = "idempotency_key"
	paymentKeyMaxLength = 200
	paymentsPrimaryKey  = "payments_pkey"
	uniqueViolation     = "23505"
)

// keyedPayments records a payment that carries an idempotency_key once per
// company and key, however long ago the first attempt was. The key becomes the
// payment's id, so the primary key refuses a second row and the journal, which
// is posted once per payment, follows it.
type keyedPayments struct {
	*crud.BaseService[types.Payment]
}

func (p keyedPayments) Create(ctx context.Context, input map[string]any) (map[string]any, error) {
	key := strings.TrimSpace(crud.Stringify(input[paymentKeyField]))
	if _, sent := input[paymentKeyField]; !sent {
		return p.BaseService.Create(ctx, input)
	}
	data := maps.Clone(input)
	delete(data, paymentKeyField)
	if key == "" {
		return p.BaseService.Create(ctx, data)
	}
	if len(key) > paymentKeyMaxLength {
		return nil, apperr.Validation(fmt.Sprintf("idempotency_key is at most %d characters", paymentKeyMaxLength))
	}
	if strings.TrimSpace(crud.Stringify(data["id"])) != "" {
		return nil, apperr.Validation("send id or idempotency_key, not both")
	}
	scope, err := tenant.ResolveScope(ctx, crud.Stringify(data["tenant_id"]), crud.Stringify(data["company_id"]))
	if err != nil {
		return nil, err
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(scope.TenantID+"|"+scope.CompanyID+"|payment|"+key)).String()
	if first, err := p.recorded(ctx, id, data); err != nil || first != nil {
		return first, err
	}
	data["id"] = id
	created, createErr := p.BaseService.Create(ctx, data)
	if createErr == nil {
		return created, nil
	}
	// Another request with the key may have committed meanwhile. A failed
	// statement ends the caller's transaction, so its owner reads the winner on
	// the next attempt.
	if db.TxFromContext(ctx) != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](createErr); ok && pgErr.Code == uniqueViolation && pgErr.ConstraintName == paymentsPrimaryKey {
			return nil, fmt.Errorf("%w: payment %s: %w", db.ErrStaleSnapshot, id, createErr)
		}
		return nil, createErr
	}
	if first, err := p.recorded(ctx, id, data); err != nil || first != nil {
		return first, err
	}
	return nil, createErr
}

// BatchCreate has no per-row replay, so it refuses a key instead of ignoring it.
func (p keyedPayments) BatchCreate(ctx context.Context, items []map[string]any) ([]map[string]any, error) {
	for _, item := range items {
		if _, sent := item[paymentKeyField]; sent {
			return nil, apperr.Validation("idempotency_key is for payments recorded one at a time")
		}
	}
	return p.BaseService.BatchCreate(ctx, items)
}

// recorded returns the payment already stored under id, or nil when there is
// none, and refuses a request that asks for a different payment.
func (p keyedPayments) recorded(ctx context.Context, id string, data map[string]any) (map[string]any, error) {
	stored, err := p.Repo().Get(ctx, "Payment", id)
	if apperr.IsNotFound(err) || (err == nil && stored == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load payment: %w", err)
	}
	same := samePaymentRequest(stored, data)
	if same {
		if same, err = namesAccount(ctx, p.Repo(), crud.Stringify(data["payment_account_id"]), crud.Stringify(stored["payment_account_id"])); err != nil {
			return nil, err
		}
	}
	if !same {
		return nil, apperr.Conflict("idempotency_key already belongs to a different payment")
	}
	return stored, nil
}

// samePaymentRequest compares what the caller sent. Status is left out: an
// approval or a void moves it after the payment was recorded.
func samePaymentRequest(stored, sent map[string]any) bool {
	for _, field := range []string{
		"payment_type", "payment_method", "reference_type", "reference_id",
		"customer_id", "supplier_id", "currency", "bank_account", "withholding_type_id",
	} {
		want := strings.TrimSpace(crud.Stringify(sent[field]))
		if want != "" && !strings.EqualFold(want, strings.TrimSpace(crud.Stringify(stored[field]))) {
			return false
		}
	}
	if conv.ToFloat64(sent["amount"]) != conv.ToFloat64(stored["amount"]) {
		return false
	}
	if want, ok := conv.AsFloat64(sent["withholding_amount"]); ok && want != conv.ToFloat64(stored["withholding_amount"]) {
		return false
	}
	if !dateValueProvided(sent["paid_at"]) {
		return true
	}
	paidAt := parseJournalDate(sent["paid_at"])
	switch sent["paid_at"].(type) {
	case time.Time, *time.Time:
		paidAt = paidAt.Truncate(time.Microsecond)
	default:
		// PostgreSQL parses the fraction as seconds before rounding to the nearest even microsecond.
		fraction := float64(paidAt.Nanosecond()) / float64(time.Second)
		micros := math.RoundToEven(fraction * 1e6)
		paidAt = paidAt.Truncate(time.Second).Add(time.Duration(micros) * time.Microsecond)
	}
	return paidAt.Equal(parseJournalDate(stored["paid_at"]))
}
