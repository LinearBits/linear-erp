package entityplugin

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// NormalizeStatusFromSpec wraps validate.NormalizeStatusWithMessage using Spec metadata.
// No-op when AllowedStatuses is empty so hand-coded validators can stay selective.
func NormalizeStatusFromSpec(e EntitySpec, data map[string]any, isUpdate bool) error {
	if len(e.AllowedStatuses) == 0 {
		return nil
	}
	defaultStatus := e.DefaultStatus
	if isUpdate {
		defaultStatus = ""
	}
	msg := "invalid status"
	if e.Name != "" {
		msg = "invalid " + strings.ToLower(e.Name) + " status"
	}
	return validate.NormalizeStatusWithMessage(data, e.AllowedStatuses, defaultStatus, isUpdate, msg)
}

// RequireFieldsFromSpec enforces RequiredFields from Spec.
// On create every listed field must be non-empty; on update only fields present in data are checked.
func RequireFieldsFromSpec(e EntitySpec, data map[string]any, isUpdate bool) error {
	if data == nil || len(e.RequiredFields) == 0 {
		return nil
	}
	for _, field := range e.RequiredFields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		if isUpdate {
			if _, ok := data[field]; !ok {
				continue
			}
		}
		val := strings.TrimSpace(conv.AsString(data[field]))
		if val == "" {
			return apperr.Validation(field + " is required")
		}
		data[field] = val
	}
	return nil
}
