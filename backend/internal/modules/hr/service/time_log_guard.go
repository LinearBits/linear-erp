package service

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// normalizeTimeLog keeps a time log on the task and the hours the tracker
// records. Minutes would be a second quantity. There is no payroll status.
// An edit sends the whole stored record back, with its empty minutes and its
// is_system flag: neither is written.
func normalizeTimeLog(data map[string]any, create bool) error {
	if data == nil {
		return nil
	}
	if _, ok := data["status"]; ok {
		return apperr.Validation("a time log has no payroll status")
	}
	if !entityplugin.IsBlank(data["minutes"]) {
		return apperr.Validation("a time log records hours, not minutes")
	}
	delete(data, "minutes")
	if _, ok := data["is_system"]; ok {
		if create {
			return apperr.Validation("a time log save cannot set is_system")
		}
		delete(data, "is_system")
	}
	if create || hasKey(data, "task_id") {
		if strings.TrimSpace(conv.AsString(data["task_id"])) == "" {
			return apperr.Validation("a time log needs a task")
		}
	}
	if create || hasKey(data, "hours") {
		hours, ok := conv.AsFloat64(data["hours"])
		if !ok || hours <= 0 || hours > 999999.99 {
			return apperr.Validation("hours must be greater than 0")
		}
		data["hours"] = hours
	}
	return nil
}

func hasKey(data map[string]any, key string) bool {
	_, ok := data[key]
	return ok
}
