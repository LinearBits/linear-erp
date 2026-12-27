package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// returnCashier is the employee (id and name) a return is recorded under: the caller's own
// employee record when it is one of this company's (returns.cashier_id
// references employees, so a user id cannot stand in; a till's PIN token and
// an ERP sign-in carry it as the employee_id claim), else the cashier of the
// register session paying the refund, for a back-office user with no employee
// record. Neither leaves it empty; created_by still names who processed it.
func returnCashier(ctx context.Context, repo plugincaps.CRUDPort, companyID, sessionID string) (id, name string) {
	if employeeID := strings.TrimSpace(tenant.FromContext(ctx).EmployeeID); employeeID != "" {
		employee, err := repo.Get(ctx, "Employee", employeeID)
		if err != nil {
			if !apperr.IsNotFound(err) {
				logging.InfraEvent(ctx, slog.LevelWarn, "sales.return.cashier_employee_lookup_failed",
					logging.ErrorAttr(err), slog.String("employee_id", employeeID))
			}
		} else if employee != nil && crud.Stringify(employee["company_id"]) == companyID {
			return employeeID, plugincaps.EmployeeDisplayName(employee)
		}
	}
	if sessionID = strings.TrimSpace(sessionID); sessionID == "" {
		return "", ""
	}
	session, err := repo.Get(ctx, "CashierSession", sessionID)
	if err != nil {
		if !apperr.IsNotFound(err) {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.return.cashier_session_lookup_failed",
				logging.ErrorAttr(err), slog.String("session_id", sessionID))
		}
		return "", ""
	}
	if session == nil || crud.Stringify(session["company_id"]) != companyID {
		return "", ""
	}
	return strings.TrimSpace(crud.Stringify(session["cashier_id"])), strings.TrimSpace(crud.Stringify(session["cashier_name"]))
}

func processReturnValidationItems(items []ProcessReturnItem) []plugincaps.ReturnItemItem {
	out := make([]plugincaps.ReturnItemItem, 0, len(items))
	for _, it := range items {
		out = append(out, plugincaps.ReturnItemItem{
			ProductID:     strings.TrimSpace(it.ProductID),
			VariantID:     it.variant(),
			Quantity:      it.quantity(),
			SaleLineIndex: it.SaleLineIndex,
		})
	}
	return out
}

func (s *DefaultService) allocateReturnNumber(ctx context.Context, tenantID, companyID string) (string, error) {
	n, err := nextDocumentNumber(ctx, s.deps.DB, tenantID, companyID, returnNumberSeries)
	if err != nil {
		return "", logging.LogInfraErrorAndReturn(ctx, "sales.return_number.allocate_failed", "sales.service", "allocate_return_number", err)
	}
	return fmt.Sprintf("RET-%06d", n), nil
}

// replayProcessedReturn returns the committed result of an idempotency key,
// or nil when the key is new. A key already used for another sale's return
// is refused rather than answered with that return.
func (s *DefaultService) replayProcessedReturn(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID, key, saleID, requestHash string) (*ProcessReturnResponse, error) {
	rec, err := s.findIdempotencyRecord(ctx, tenantID, companyID, key)
	if err != nil || rec == nil {
		return nil, err
	}
	if prior := crud.Stringify(rec["sale_id"]); prior != "" && prior != saleID {
		return nil, apperr.Conflict("this idempotency_key was already used for a return of another sale")
	}
	payload := asObject(rec["response_payload"])
	// Records created before request hashes were stored retain their original replay behavior.
	if prior := crud.Stringify(payload["request_hash"]); prior != "" && prior != requestHash {
		return nil, apperr.Conflict("this idempotency_key was already used for a return with different details")
	}
	returnID := crud.Stringify(payload["return_id"])
	if returnID == "" {
		return nil, apperr.Conflict("this return request was already processed")
	}
	rows, _, err := repo.List(ctx, "Return", map[string]any{"id": returnID, "tenant_id": tenantID, "company_id": companyID, "__full_row": true}, 1, 0)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("Return", returnID)
	}
	ret := rows[0]
	storedAmount := func(value any, field string) (float64, error) {
		amount, ok := conv.AsFloat64(value)
		if !ok {
			return 0, fmt.Errorf("stored return %s has invalid %s", returnID, field)
		}
		return amount, nil
	}
	netRefund, err := storedAmount(ret["total"], "total")
	if err != nil {
		return nil, err
	}
	taxRefund, err := storedAmount(ret["tax"], "tax")
	if err != nil {
		return nil, err
	}
	restockingFee, err := storedAmount(ret["restocking_fee"], "restocking fee")
	if err != nil {
		return nil, err
	}
	out := &ProcessReturnResponse{
		Success:              true,
		Idempotent:           true,
		ReturnID:             returnID,
		ReturnNumber:         crud.Stringify(ret["return_number"]),
		Return:               ret,
		NetRefund:            netRefund,
		TaxRefund:            taxRefund,
		RestockingFee:        restockingFee,
		RestockingFeePercent: conv.ToFloat64(payload["restocking_fee_percent"]),
		JournalStatus:        crud.Stringify(payload["journal_status"]),
	}
	refundItems := conv.ExtractItems(payload["refunds"])
	if payload["refunds"] != nil && refundItems == nil {
		encoded, err := json.Marshal(payload["refunds"])
		if err != nil {
			return nil, fmt.Errorf("stored return %s has invalid refunds: %w", returnID, err)
		}
		if err := json.Unmarshal(encoded, &refundItems); err != nil {
			return nil, fmt.Errorf("stored return %s has invalid refunds: %w", returnID, err)
		}
	}
	for _, raw := range refundItems {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("stored return %s has invalid refund item", returnID)
		}
		amount, err := storedAmount(m["amount"], "refund amount")
		if err != nil {
			return nil, err
		}
		out.Refunds = append(out.Refunds, ProcessReturnRefund{
			Method:       crud.Stringify(m["method"]),
			Amount:       amount,
			Status:       crud.Stringify(m["status"]),
			PaymentID:    crud.Stringify(m["payment_id"]),
			RefundStatus: crud.Stringify(m["refund_status"]),
		})
	}
	return out, nil
}

// returnCompletedEvent tells of the completed return by its row: loyalty,
// commissions and memberships take back what the sale gave (return_id, sale_id,
// total), and it is the change of the record the company's rules judge.
func returnCompletedEvent(ctx context.Context, row map[string]any) events.Event {
	scope := tenant.FromContext(ctx)
	id := crud.Stringify(row["id"])
	payload := maps.Clone(row)
	delete(payload, "raw_payload")
	payload["entity_type"], payload["return_id"] = "Return", id
	event := events.Event{
		Type:             events.ReturnCompleted,
		TenantID:         crud.Stringify(row["tenant_id"]),
		CompanyID:        crud.Stringify(row["company_id"]),
		ActorID:          scope.UserID,
		ImpersonatorID:   scope.ImpersonatorID,
		ImpersonatorRole: scope.ImpersonatorRole,
		EntityID:         id,
		Payload:          events.MarkRecordChange(payload, events.RecordCreated, "", crud.Stringify(row["status"])),
		DedupKey:         id + "." + string(events.ReturnCompleted),
	}
	event.NormalizeEnvelope()
	return event
}

func nilIfEmpty(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
