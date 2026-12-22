package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// When a payroll run is paid (or part of it is), every paid employee with a login is told their
// payslip is ready: in the app, and by email (payslip notifications email by
// default, see emailByDefault). The payslip itself is read and printed from
// the employee's own HR page (HR → Me), so no salary figure leaves the app by
// email.

const (
	payslipNotificationType = "payslip"
	myPayslipsURL           = "/hr/me"
)

// RegisterPayslipNotifications subscribes the payslip-ready notifications.
func RegisterPayslipNotifications(bus *events.Bus, deps pluginkit.ServiceDeps) {
	if bus == nil || deps.DB == nil {
		return
	}
	n := payslipNotifier{deps: deps, notes: newNotificationService(deps)}
	bus.Subscribe(events.PayrollRunPaid, "system.notify_payslips", n.onRunPaid)
	bus.Subscribe(events.EntityStatusChanged, "system.notify_payslips_part", n.onStatusChanged)
}

type payslipNotifier struct {
	deps  pluginkit.ServiceDeps
	notes *crud.CompositeService
}

// onStatusChanged tells the employees a run paid in parts has paid so far.
func (n payslipNotifier) onStatusChanged(ctx context.Context, e events.Event) error {
	if e.Payload["entity_type"] != "PayrollRun" || e.Payload["status"] != "partially_paid" {
		return nil
	}
	return n.onRunPaid(ctx, e)
}

func (n payslipNotifier) onRunPaid(ctx context.Context, e events.Event) error {
	if e.TenantID == "" || e.CompanyID == "" || e.EntityID == "" {
		return nil
	}
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: e.TenantID, CompanyID: e.CompanyID})
	// Payroll says who the run paid (payroll.payslips); a run is only paid
	// where payroll runs, so an unavailable payroll has nobody to tell.
	payroll, ok, err := pluginkit.ResolveOptional(ctx, n.deps.Registry, pluginkit.PayrollPayslipsCapability)
	if err != nil {
		return fmt.Errorf("list payslips of run %s: %w", e.EntityID, err)
	}
	if !ok {
		return nil
	}
	slips, err := payroll.PayslipRecipients(ctx, e.CompanyID, e.EntityID)
	if err != nil {
		return fmt.Errorf("list payslips of run %s: %w", e.EntityID, err)
	}
	if len(slips) == 0 {
		return nil
	}
	notified, err := n.existingPayslipNotifications(ctx, e.TenantID, e.CompanyID, slips)
	if err != nil {
		return err
	}
	for _, s := range slips {
		if notified[payslipNotifKey(s.UserID, s.PayslipID)] {
			continue
		}
		if _, err := n.notes.Create(ctx, map[string]any{
			"auth_user_id": s.UserID,
			"type":         payslipNotificationType,
			"priority":     "normal",
			"title":        "Your payslip is ready",
			"message":      "Payslip for " + payslipPeriod(s.PeriodStart, s.PeriodEnd) + ". Open HR → Me to view or print it.",
			"entity_type":  "payslip",
			"entity_id":    s.PayslipID,
			"action_url":   myPayslipsURL,
			"metadata":     map[string]any{"payroll_run_id": e.EntityID},
		}); err != nil {
			return fmt.Errorf("notify %s of payslip %s: %w", s.UserID, s.PayslipID, err)
		}
	}
	return nil
}

func payslipNotifKey(userID, payslipID string) string {
	return userID + "\x00" + payslipID
}

// existingPayslipNotifications batch-checks which (auth_user_id, entity_id)
// payslip notifications already exist in this tenant+company using one query
// backed by idx_notifications_scope_user_type_entity.
func (n payslipNotifier) existingPayslipNotifications(
	ctx context.Context,
	tenantID, companyID string,
	slips []plugincaps.PayslipRecipient,
) (map[string]bool, error) {
	notified := make(map[string]bool)
	userSet := make(map[string]struct{}, len(slips))
	slipSet := make(map[string]struct{}, len(slips))
	userIDs := make([]string, 0, len(slips))
	slipIDs := make([]string, 0, len(slips))
	for _, s := range slips {
		if s.UserID != "" {
			if _, seen := userSet[s.UserID]; !seen {
				userSet[s.UserID] = struct{}{}
				userIDs = append(userIDs, s.UserID)
			}
		}
		if s.PayslipID != "" {
			if _, seen := slipSet[s.PayslipID]; !seen {
				slipSet[s.PayslipID] = struct{}{}
				slipIDs = append(slipIDs, s.PayslipID)
			}
		}
	}
	if len(userIDs) == 0 || len(slipIDs) == 0 {
		return notified, nil
	}
	rows, err := n.deps.DB.Query(ctx, `
		SELECT auth_user_id, entity_id
		  FROM notifications
		 WHERE tenant_id = $1::uuid
		   AND company_id = $2
		   AND deleted_at IS NULL
		   AND auth_user_id = ANY($3::text[])
		   AND type = $4
		   AND entity_id = ANY($5::text[])`,
		tenantID, companyID, userIDs, payslipNotificationType, slipIDs)
	if err != nil {
		return nil, fmt.Errorf("check payslip notifications: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var uid, pid string
		if scanErr := rows.Scan(&uid, &pid); scanErr != nil {
			return nil, fmt.Errorf("scan payslip notification: %w", scanErr)
		}
		notified[payslipNotifKey(uid, pid)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payslip notifications: %w", err)
	}
	return notified, nil
}

// payslipPeriod names a pay period: "October 2026" for a calendar month,
// otherwise "1 Oct – 15 Oct 2026".
func payslipPeriod(start, end time.Time) string {
	if start.Day() == 1 && end.Month() == start.Month() && end.Year() == start.Year() && end.AddDate(0, 0, 1).Day() == 1 {
		return start.Format("January 2006")
	}
	return strings.TrimSpace(start.Format("2 Jan") + " – " + end.Format("2 Jan 2006"))
}
