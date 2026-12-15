package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var cashierSessionRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "register_id", Message: "register_id is required"},
}

// NormalizeCashierSessionCreate validates cashier session rows on create.
// openPosSession is the only caller that may insert one.
func NormalizeCashierSessionCreate(ctx context.Context, data map[string]any) error {
	if !sessionDomainWrite(ctx) {
		return cashierSessionWriteForbidden()
	}
	if data == nil {
		return apperr.Validation("cashier session data is required")
	}
	if err := entityplugin.RequireTrimmedStrings(data, cashierSessionRequiredStrings, false); err != nil {
		return err
	}
	status := strings.TrimSpace(strings.ToLower(conv.AsString(data["status"])))
	if status == "" {
		status = "open"
	}
	if status != "open" {
		return apperr.Validation("a cashier session can only be created open")
	}
	data["status"] = status
	return nil
}

// NormalizeCashierSessionUpdate validates partial cashier session updates.
// Close, force-close, and the session field update are the only callers.
func NormalizeCashierSessionUpdate(ctx context.Context, data map[string]any) error {
	if !sessionDomainWrite(ctx) {
		return cashierSessionWriteForbidden()
	}
	if data == nil {
		return apperr.Validation("cashier session data is required")
	}
	// Ignore empty register_id on patch payloads (close/heartbeat often omit it).
	if raw, ok := data["register_id"]; ok {
		registerID := strings.TrimSpace(conv.AsString(raw))
		if registerID == "" {
			delete(data, "register_id")
		} else {
			data["register_id"] = registerID
		}
	}
	if raw, ok := data["status"]; ok {
		status := strings.TrimSpace(strings.ToLower(conv.AsString(raw)))
		if status == "" {
			delete(data, "status")
		} else {
			data["status"] = status
		}
	}
	return nil
}

func rejectCashierSessionDelete(context.Context, string) error {
	return cashierSessionWriteForbidden()
}

func cashierSessionWriteForbidden() error {
	return apperr.Forbidden("a cashier session can only change through open, close, or session operations")
}
