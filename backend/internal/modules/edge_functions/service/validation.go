package service

import (
	"context"
	"strconv"
	"strings"

	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

var serverlessFunctionRequiredStrings = []entityplugin.TrimmedStringRule{
	{Field: "name", Message: "name is required"},
	{Field: "script_body", Message: "script_body is required"},
}

// NormalizeServerlessFunctionCreate validates and normalizes fields for ServerlessFunction entities.
func NormalizeServerlessFunctionCreate(ctx context.Context, data map[string]any) error {
	delete(data, "company_id")
	delete(data, "content_hash")
	if err := entityplugin.RequireTrimmedStrings(data, serverlessFunctionRequiredStrings, false); err != nil {
		return err
	}
	if script, ok := data["script_body"].(string); ok {
		data["content_hash"] = scriptHash(script)
	}

	wantsActive := false
	if val, ok := data["active"]; ok && val != nil {
		parsed, okBool := asBool(val)
		if !okBool {
			return apperr.Validation("active must be a boolean")
		}
		wantsActive = parsed
	}
	// A new script is unreviewed: it is created unpublished and goes live only
	// through a publish (see publishGate), unless an approver creates it active.
	data["active"] = wantsActive && callerCanPublish(ctx)

	return nil
}

// NormalizeServerlessFunctionUpdate validates sparse ServerlessFunction updates.
func NormalizeServerlessFunctionUpdate(_ context.Context, data map[string]any) error {
	delete(data, "company_id")
	delete(data, "content_hash")
	if err := entityplugin.RequireTrimmedStrings(data, serverlessFunctionRequiredStrings, true); err != nil {
		return err
	}
	if script, ok := data["script_body"].(string); ok {
		data["content_hash"] = scriptHash(script)
	}
	if val, ok := data["active"]; ok && val != nil {
		activeBool, okBool := asBool(val)
		if !okBool {
			return apperr.Validation("active must be a boolean")
		}
		data["active"] = activeBool
	}
	return nil
}

func asBool(v any) (bool, bool) {
	if v == nil {
		return false, false
	}
	switch val := v.(type) {
	case bool:
		return val, true
	case string:
		b, err := strconv.ParseBool(strings.TrimSpace(val))
		if err == nil {
			return b, true
		}
	}
	return false, false
}
