// Package workflowsettings is the company's Workflow settings (Settings >
// Workflow): system_settings rows of the "workflow" category. Every key has a
// reader: the retention job (run history), the failed-run notifier, approval
// routing (default approvers) and the approval self-approval check. Validate
// refuses any other key and any value outside its options, and Load falls back
// to the default for a missing or unreadable value, so a saved setting never
// breaks a run or an approval.
package workflowsettings

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/LinearBits/linear-erp/internal/platform/logging"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Category is the system_settings category of these settings.
const Category = "workflow"

// Setting keys.
const (
	KeyRunHistoryRetentionDays = "run_history_retention_days"
	KeyFailedRunNotify         = "failed_run_notify"
	KeyDefaultApprovers        = "default_approvers"
	KeyAllowAdminSelfApproval  = "allow_admin_self_approval"
	KeyApprovalReminderHours   = "approval_reminder_hours"
	KeyApprovalExpiryDays      = "approval_expiry_days"
)

// ReminderHours are the reminder intervals a company may choose; 0 sends none.
var ReminderHours = []int{0, 4, 8, 24, 48, 72}

// ExpiryDays are the windows after which a pending request is rejected; 0
// never rejects one.
var ExpiryDays = []int{0, 3, 7, 14, 30, 60, 90}

// RetentionDays are the run-history windows a company may keep; 0 keeps
// every run.
var RetentionDays = []int{0, 30, 90, 180, 365}

// Who hears about a failed run.
const (
	NotifyOff      = "off"
	NotifyAdmins   = "admins"
	NotifyManagers = "managers"
)

// Who decides a record that no approval chain and no rule gives approvers.
const (
	// ApproversSupervisorThenAdmin: a supervisor (or anyone above), and the
	// company administrator. Payroll runs and expenses go to the administrator.
	ApproversSupervisorThenAdmin = "supervisor_then_admin"
	// ApproversAdminOnly: the company administrator.
	ApproversAdminOnly = "admin_only"
)

// Settings are a company's workflow settings.
type Settings struct {
	// RunHistoryRetentionDays: finished runs older than this are deleted; 0 keeps them.
	RunHistoryRetentionDays int
	// FailedRunNotify: NotifyOff, NotifyAdmins or NotifyManagers.
	FailedRunNotify string
	// DefaultApprovers: ApproversSupervisorThenAdmin or ApproversAdminOnly.
	DefaultApprovers string
	// AllowAdminSelfApproval: an administrator who asked may decide their own
	// request when nobody else can.
	AllowAdminSelfApproval bool
	// ApprovalReminderHours: approvers of a request still pending this many
	// hours after its stage started are reminded, and again every as many
	// hours; 0 sends no reminder.
	ApprovalReminderHours int
	// ApprovalExpiryDays: a request still pending this many days after it was
	// submitted is rejected; 0 never rejects one.
	ApprovalExpiryDays int
}

// Defaults are the settings of a company that never saved any; they are how
// the module behaved before the settings existed.
func Defaults() Settings {
	return Settings{
		RunHistoryRetentionDays: 0,
		FailedRunNotify:         NotifyOff,
		DefaultApprovers:        ApproversSupervisorThenAdmin,
		AllowAdminSelfApproval:  true,
	}
}

// Validate checks one setting's decoded value (DecodeValue). A key this
// package does not know is refused: a workflow setting nothing reads is a bug.
func Validate(key string, value any) error {
	switch key {
	case KeyRunHistoryRetentionDays:
		n, ok := intValue(value)
		if !ok || !slices.Contains(RetentionDays, n) {
			return apperr.Validation("keep run history for 30, 90, 180 or 365 days, or forever (0)")
		}
	case KeyFailedRunNotify:
		if s, _ := value.(string); s != NotifyOff && s != NotifyAdmins && s != NotifyManagers {
			return apperr.Validation("failed-run alerts go to nobody (off), admins or managers")
		}
	case KeyDefaultApprovers:
		if s, _ := value.(string); s != ApproversSupervisorThenAdmin && s != ApproversAdminOnly {
			return apperr.Validation("default approvers are supervisor_then_admin or admin_only")
		}
	case KeyAllowAdminSelfApproval:
		if _, ok := value.(bool); !ok {
			return apperr.Validation("admin self-approval is on or off")
		}
	case KeyApprovalReminderHours:
		n, ok := intValue(value)
		if !ok || !slices.Contains(ReminderHours, n) {
			return apperr.Validation("remind approvers every 4, 8, 24, 48 or 72 hours, or never (0)")
		}
	case KeyApprovalExpiryDays:
		n, ok := intValue(value)
		if !ok || !slices.Contains(ExpiryDays, n) {
			return apperr.Validation("reject waiting requests after 3, 7, 14, 30, 60 or 90 days, or never (0)")
		}
	default:
		return apperr.Validation(fmt.Sprintf("unknown workflow setting %q", key))
	}
	return nil
}

// ValidateRow validates a system_settings write: rows of other categories
// pass untouched.
func ValidateRow(category, key string, raw any) error {
	if strings.TrimSpace(category) != Category {
		return nil
	}
	return Validate(strings.TrimSpace(key), DecodeValue(raw))
}

// Lister reads system_settings rows (plugincaps.CRUDPort satisfies it).
type Lister interface {
	List(ctx context.Context, entity string, filters map[string]any, limit, offset int32) ([]map[string]any, int64, error)
}

// Load reads the company's settings. A missing company reads the defaults.
// Each value that is missing or fails Validate keeps its default.
func Load(ctx context.Context, crud Lister, companyID string) (Settings, error) {
	out := Defaults()
	companyID = strings.TrimSpace(companyID)
	if companyID == "" || crud == nil {
		return out, nil
	}
	filters := map[string]any{"category": Category, "company_id": companyID, "__skip_total": true}
	if tenantID := strings.TrimSpace(tenant.FromContext(ctx).TenantID); tenantID != "" {
		filters["tenant_id"] = tenantID
	}
	const pageSize int32 = 100
	for offset := int32(0); ; offset += pageSize {
		rows, _, err := crud.List(ctx, "SystemSetting", filters, pageSize, offset)
		if err != nil {
			return Defaults(), err
		}
		for _, row := range rows {
			if strings.TrimSpace(conv.AsString(row["company_id"])) != companyID {
				continue
			}
			out.Apply(strings.TrimSpace(conv.AsString(row["setting_key"])), DecodeValue(row["setting_value"]))
		}
		if len(rows) < int(pageSize) {
			return out, nil
		}
	}
}

// Apply sets key from a decoded value; an invalid value leaves the setting as it was.
func (s *Settings) Apply(key string, value any) {
	if Validate(key, value) != nil {
		return
	}
	switch key {
	case KeyRunHistoryRetentionDays:
		s.RunHistoryRetentionDays, _ = intValue(value)
	case KeyFailedRunNotify:
		s.FailedRunNotify = value.(string)
	case KeyDefaultApprovers:
		s.DefaultApprovers = value.(string)
	case KeyAllowAdminSelfApproval:
		s.AllowAdminSelfApproval = value.(bool)
	case KeyApprovalReminderHours:
		s.ApprovalReminderHours, _ = intValue(value)
	case KeyApprovalExpiryDays:
		s.ApprovalExpiryDays, _ = intValue(value)
	}
}

var (
	readerMu sync.RWMutex
	reader   Lister
)

// SetReader wires the settings store Current reads (at startup).
func SetReader(l Lister) {
	readerMu.Lock()
	reader = l
	readerMu.Unlock()
}

// Current is the settings of the company in ctx. Without a store, a company
// or a readable row it is Defaults(): approval routing never fails on a
// settings read.
func Current(ctx context.Context) Settings {
	readerMu.RLock()
	l := reader
	readerMu.RUnlock()
	if l == nil {
		return Defaults()
	}
	s, err := Load(ctx, l, tenant.FromContext(ctx).CompanyID)
	if err != nil {
		// Routing on the defaults is the fallback; the read failure is not silent.
		logging.LogInfraWarning(ctx, "workflow.settings.load_failed", "workflowsettings", "load", err)
		return Defaults()
	}
	return s
}

func intValue(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		if v != float64(int(v)) {
			return 0, false
		}
		return int(v), true
	case json.Number:
		n, err := strconv.Atoi(v.String())
		return n, err == nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	}
	return 0, false
}

// DecodeValue decodes a setting_value (jsonb, or the JSON text the settings
// page sends) to a Go value: "\"admins\"" and "admins" both read as admins,
// "90" as 90, "true" as true.
func DecodeValue(raw any) any {
	var text []byte
	switch v := raw.(type) {
	case nil:
		return nil
	case json.RawMessage:
		text = v
	case []byte:
		text = v
	case string:
		text = []byte(v)
	default:
		return raw
	}
	var decoded any
	if err := json.Unmarshal(text, &decoded); err != nil {
		return strings.TrimSpace(string(text))
	}
	if s, ok := decoded.(string); ok {
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			switch inner.(type) {
			case string, bool, float64:
				return inner
			}
		}
		return s
	}
	return decoded
}
