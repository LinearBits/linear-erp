package service

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func (s *service) BindDevice(
	ctx context.Context,
	tenantID, boundByUserID string,
	req types.BindDeviceRequest,
	clientIP string,
) (*types.BindDeviceResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.BindDevice")
	defer span.End()
	if !s.hasSessionBackend() {
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(req.RegisterID) == "" {
		return nil, apperr.BadRequest("tenant_id and register_id are required")
	}

	// ── Tenant security policy enforcement ────────────────────────────
	tsc, err := s.loadTenantSecurity(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// Pairing mode: reject direct admin bind when mode is code_only.
	if tsc.PairingMode == types.PairingModeCodeOnly {
		return nil, apperr.Forbidden("direct device binding is disabled — use a pairing code")
	}

	// Network restriction.
	if !tsc.IsIPAllowed(clientIP) {
		observability.RecordPOSSecurityDenial("ip")
		return nil, apperr.Forbidden("device binding not allowed from this network")
	}

	// Fingerprint requirement.
	if tsc.FingerprintRequired && (req.Fingerprint == nil || req.Fingerprint.IsEmpty()) {
		return nil, apperr.BadRequest("device fingerprint is required by tenant security policy")
	}
	// ──────────────────────────────────────────────────────────────────

	companyID, err := s.resolvePairingCompany(ctx, tenantID, req.CompanyID, req.RegisterID)
	if err != nil {
		return nil, err
	}
	scope := tenant.FromContext(ctx)
	scope.CompanyID = companyID
	ctx = tenant.WithScope(ctx, scope)

	deviceID := uuid.NewString()
	now := time.Now().UTC()
	rec := types.DeviceRecord{
		ID:         deviceID,
		TenantID:   tenantID,
		CompanyID:  companyID,
		RegisterID: req.RegisterID,
		SiteID:     req.SiteID,
		Label:      req.Label,
		Status:     "active",
		BoundBy:    boundByUserID,
		BoundAt:    now,
	}
	// Store device fingerprint hash when provided.
	if req.Fingerprint != nil {
		rec.FingerprintHash = req.Fingerprint.Hash()
	}
	effectiveTTL := tsc.EffectiveDeviceTTL(s.deviceTTL)
	token, err := s.issueDeviceToken(ctx, deviceID, tenantID, rec.CompanyID, effectiveTTL)
	if err != nil {
		return nil, logPOSSessionError(
			ctx, "pos_session.device.token_issue_failed", "bind_device", "issue_device_token", err,
			slog.String("device_id", deviceID),
		)
	}
	if err := s.saveNewDevice(ctx, rec, ""); err != nil {
		return nil, logPOSSessionError(
			ctx, "pos_session.device.save_failed", "bind_device", "save_device", err,
			slog.String("device_id", deviceID),
			slog.String("register_id", req.RegisterID),
		)
	}

	// Audit.
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:   tenantID,
		EventType:  repository.AuditEventBind,
		DeviceID:   deviceID,
		RegisterID: req.RegisterID,
		CompanyID:  companyID,
		Actor:      boundByUserID,
		ClientIP:   clientIP,
		Meta:       map[string]any{"label": req.Label, "has_fingerprint": rec.FingerprintHash != ""},
	})

	tenantSlug := deriveTenantSlug(s.store.LoadTenantHost(ctx, tenantID))
	return &types.BindDeviceResponse{
		DeviceID:    deviceID,
		DeviceToken: token,
		ExpiresAt:   now.Add(effectiveTTL).Unix(),
		TenantSlug:  tenantSlug,
	}, nil
}

// saveNewDevice stores a newly bound device and publishes its record event
// in one transaction. linkID names the pairing link it was claimed with.
func (s *service) saveNewDevice(ctx context.Context, rec types.DeviceRecord, linkID string) error {
	err := s.inTx(ctx, func(txCtx context.Context) error {
		if err := s.store.CreateDeviceWithLimit(txCtx, rec, maxDevicesPerRegister); err != nil {
			return err
		}
		return s.publishRecordEvent(txCtx, rec.TenantID, deviceCreatedEvent(deviceEventFields{
			id: rec.ID, companyID: rec.CompanyID, registerID: rec.RegisterID,
			label: rec.Label, boundBy: rec.BoundBy, linkID: linkID,
		}))
	})
	if errors.Is(err, repository.ErrDeviceLimitReached) {
		return apperr.Conflict("maximum number of active devices reached for this register — unbind an existing device first")
	}
	return err
}

func (s *service) UnbindDevice(ctx context.Context, tenantID, companyID, deviceID string) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.UnbindDevice")
	defer span.End()
	if !s.hasSessionBackend() {
		return apperr.ServiceUnavailable("POS session backend offline")
	}
	if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(deviceID) == "" {
		return apperr.BadRequest("tenant_id and device_id are required")
	}
	// companyID is the caller's company scope (empty for tenant-wide admins). The
	// repo enforces it so a company-scoped admin cannot unbind another company's
	// device.
	var deviceCompany string
	err := s.inTx(ctx, func(txCtx context.Context) error {
		var err error
		if deviceCompany, err = s.store.RevokeDeviceInDB(txCtx, tenantID, companyID, deviceID); err != nil {
			return err
		}
		return s.publishRecordEvent(txCtx, tenantID, recordEvent{
			eventType: events.EntityStatusChanged, entityType: recordPosDevice, id: deviceID, companyID: deviceCompany,
			change: events.RecordUpdated, oldStatus: "active", newStatus: "revoked",
		})
	})
	if err != nil {
		return logPOSSessionError(
			ctx, "pos_session.device.revoke_failed", "unbind_device", "revoke_device", err,
			slog.String("device_id", deviceID),
		)
	}
	if err := s.store.InvalidateRevokedDevice(ctx, tenantID, deviceID); err != nil {
		return logPOSSessionError(
			ctx, "pos_session.device.revoke_failed", "unbind_device", "invalidate_device", err,
			slog.String("device_id", deviceID),
		)
	}
	// The device's own company: pos_audit_log refuses a device row without one,
	// and a tenant-wide admin has none in scope.
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:  tenantID,
		CompanyID: deviceCompany,
		EventType: repository.AuditEventUnbind,
		DeviceID:  deviceID,
	})
	// Cashier session tokens carry no device epoch: the ones issued at this
	// till are revoked here, or they outlived the unbind. An unbind is
	// idempotent, so a failure here is returned for the caller to retry.
	if err := s.store.RevokeDeviceSessions(ctx, deviceID); err != nil {
		return logPOSSessionError(
			ctx, "pos_session.device.session_revoke_failed", "unbind_device", "revoke_cashier_sessions", err,
			slog.String("device_id", deviceID),
		)
	}
	return nil
}

// ListDevices returns every active device record for the tenant, optionally
// filtered to a single company. Devices are sorted by `BoundAt` descending so
// the most recently paired terminals appear first.
func (s *service) ListDevices(ctx context.Context, tenantID, companyID string) ([]types.DeviceListItem, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.ListDevices")
	defer span.End()
	if !s.hasSessionBackend() {
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}
	if strings.TrimSpace(tenantID) == "" {
		return nil, apperr.BadRequest("tenant scope required")
	}
	records, err := s.store.LoadDevicesByTenant(ctx, tenantID, strings.TrimSpace(companyID))
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device.list_failed", "list_devices", "load_devices", err)
	}
	items := make([]types.DeviceListItem, 0, len(records))
	for _, rec := range records {
		item := types.DeviceListItem{
			DeviceID:   rec.ID,
			TenantID:   rec.TenantID,
			CompanyID:  rec.CompanyID,
			RegisterID: rec.RegisterID,
			Label:      rec.Label,
			Status:     rec.Status,
			BoundBy:    rec.BoundBy,
		}
		if !rec.BoundAt.IsZero() {
			item.BoundAt = rec.BoundAt.UnixMilli()
		}
		if !rec.LastSeenAt.IsZero() {
			item.LastSeenAt = rec.LastSeenAt.UnixMilli()
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].BoundAt > items[j].BoundAt
	})
	if size, offset, ok := pagination.Requested(ctx); ok {
		return pagination.Slice(items, int(offset), int(size)), nil
	}
	return items, nil
}
