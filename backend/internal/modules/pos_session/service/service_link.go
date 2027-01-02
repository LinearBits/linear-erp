package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	linkTTL            = 5 * time.Minute
	postClaimRetention = 2 * time.Minute
	pairingTokenLen    = 32
	numericCodeLen     = 8
	// maxNumericCodeRetries bounds redraws of a numeric code another live
	// link holds (1 in 10^8 per draw).
	maxNumericCodeRetries = 5
	maxClaimAttempts      = 8

	maxGeneratePerHour = 10
	maxClaimPerMinute  = 20
	// maxGlobalClaimPerMinute bounds claim attempts across all IPs, checked
	// before a code is looked up: 8-digit codes live 5 minutes, so a
	// distributed attacker gets at most a few hundred guesses per code.
	maxGlobalClaimPerMinute = 120
)

func (s *service) GenerateDeviceLink(
	ctx context.Context,
	tenantID string,
	req types.DeviceLinkGenerateRequest,
) (*types.DeviceLinkGenerateResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.GenerateDeviceLink")
	defer span.End()
	if strings.TrimSpace(tenantID) == "" {
		return nil, apperr.BadRequest("tenant scope required")
	}
	if strings.TrimSpace(req.RegisterID) == "" {
		return nil, apperr.BadRequest("register_id is required")
	}
	switch req.Method {
	case "":
		return nil, apperr.BadRequest("method is required (qr, numeric, nfc)")
	case types.DeviceLinkMethodQR, types.DeviceLinkMethodNumeric, types.DeviceLinkMethodNFC:
	default:
		return nil, apperr.BadRequest(fmt.Sprintf("unsupported method: %s", req.Method))
	}

	// Enforce pairing mode: reject code generation when admin_only.
	tsc, err := s.loadTenantSecurity(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if tsc.PairingMode == types.PairingModeAdminOnly {
		return nil, apperr.Forbidden("pairing code generation is disabled — use admin login on the terminal")
	}

	companyID, err := s.resolvePairingCompany(ctx, tenantID, req.CompanyID, req.RegisterID)
	if err != nil {
		return nil, err
	}

	// Rate limit: max pairing codes per hour per tenant.
	if err := s.linkStore.CheckGenerateRateLimit(ctx, tenantID, maxGeneratePerHour); err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device_link.generate_rate_limit_failed", "generate_device_link", "check_generate_rate_limit", err)
	}

	pairingToken, err := randomHex(pairingTokenLen)
	if err != nil {
		_ = logPOSSessionError(ctx, "pos_session.device_link.token_generation_failed", "generate_device_link", "generate_pairing_token", err)
		return nil, fmt.Errorf("generate pairing token: %w", err)
	}
	linkID, err := randomHex(16)
	if err != nil {
		_ = logPOSSessionError(ctx, "pos_session.device_link.id_generation_failed", "generate_device_link", "generate_link_id", err)
		return nil, fmt.Errorf("generate link id: %w", err)
	}

	now := time.Now().UTC()
	link := &types.PendingLink{
		LinkID:       linkID,
		TenantID:     tenantID,
		RegisterID:   strings.TrimSpace(req.RegisterID),
		RegisterName: strings.TrimSpace(req.RegisterName),
		CompanyID:    companyID,
		Label:        strings.TrimSpace(req.Label),
		Method:       req.Method,
		PairingToken: pairingToken,
		ExpiresAt:    now.Add(linkTTL),
	}

	display := types.DeviceLinkDisplay{}
	switch req.Method {
	case types.DeviceLinkMethodQR:
		display.QrURL = fmt.Sprintf("/pos/pair?token=%s", pairingToken)
	case types.DeviceLinkMethodNumeric:
		code, err := generateNumericCode(numericCodeLen)
		if err != nil {
			_ = logPOSSessionError(ctx, "pos_session.device_link.numeric_code_generation_failed", "generate_device_link", "generate_numeric_code", err)
			return nil, fmt.Errorf("generate numeric code: %w", err)
		}
		link.NumericCode = code
		display.NumericCode = code
	case types.DeviceLinkMethodNFC:
		display.NfcPayload = "lb-pair:" + pairingToken
	default:
		return nil, apperr.BadRequest(fmt.Sprintf("unsupported method: %s", req.Method))
	}

	// Persist the ephemeral link first so a failing store never leaves an
	// orphan EntityCreated outbox event behind; roll back the stored link if
	// publishing the event fails.
	err = s.linkStore.Put(ctx, link, linkTTL)
	// A numeric code another live link holds is drawn again.
	for retry := 0; errors.Is(err, repository.ErrNumericCodeInUse) && retry < maxNumericCodeRetries; retry++ {
		code, genErr := generateNumericCode(numericCodeLen)
		if genErr != nil {
			err = genErr
			break
		}
		link.NumericCode = code
		display.NumericCode = code
		err = s.linkStore.Put(ctx, link, linkTTL)
	}
	if err != nil {
		_ = logPOSSessionError(
			ctx, "pos_session.device_link.store_failed", "generate_device_link", "store_pending_link", err,
			slog.String("link_id", linkID),
			slog.String("method", string(req.Method)),
		)
		return nil, fmt.Errorf("store pending link: %w", err)
	}
	if err := s.inTx(ctx, func(txCtx context.Context) error {
		return s.publishRecordEvent(txCtx, tenantID, recordEvent{
			eventType: events.EntityCreated, entityType: recordPosDeviceLink, id: linkID, companyID: companyID,
			change: events.RecordCreated, newStatus: "pending",
			payload: map[string]any{
				"register_id": link.RegisterID,
				"label":       link.Label,
				"method":      string(link.Method),
				"expires_at":  link.ExpiresAt,
			},
		})
	}); err != nil {
		_, _ = s.linkStore.RemoveLink(ctx, link)
		return nil, logPOSSessionError(ctx, "pos_session.device_link.publish_failed", "generate_device_link", "publish_record_event", err,
			slog.String("link_id", linkID))
	}

	// Audit.
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:   tenantID,
		EventType:  repository.AuditEventLinkGenerate,
		RegisterID: req.RegisterID,
		CompanyID:  companyID,
		Meta: map[string]any{
			"link_id": linkID,
			"method":  string(req.Method),
		},
	})

	return &types.DeviceLinkGenerateResponse{
		LinkID:           linkID,
		PairingToken:     pairingToken,
		Display:          display,
		ExpiresAt:        link.ExpiresAt.UnixMilli(),
		ExpiresInSeconds: int64(time.Until(link.ExpiresAt).Round(time.Second) / time.Second),
	}, nil
}

func (s *service) ClaimDeviceLink(
	ctx context.Context,
	req types.DeviceLinkClaimRequest,
	claimIP string,
) (*types.DeviceLinkClaimResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.ClaimDeviceLink")
	defer span.End()
	rawToken := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(req.PairingToken), "lb-pair:"))
	if rawToken == "" {
		return nil, apperr.BadRequest("pairing_token is required")
	}
	if !s.hasSessionBackend() {
		return nil, apperr.ServiceUnavailable("POS session backend offline")
	}

	// Rate limit: max claim attempts per minute per IP.
	if err := s.linkStore.CheckClaimRateLimit(ctx, claimIP, maxClaimPerMinute); err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device_link.claim_rate_limit_failed", "claim_device_link", "check_claim_rate_limit", err)
	}

	if err := s.linkStore.CheckGlobalClaimRateLimit(ctx, maxGlobalClaimPerMinute); err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device_link.global_claim_rate_limit_failed", "claim_device_link", "check_global_claim_rate_limit", err)
	}

	// Atomic claim via Lua script.
	link, err := s.linkStore.AtomicClaim(ctx, rawToken, maxClaimAttempts)
	if err != nil {
		return nil, logPOSSessionError(ctx, "pos_session.device_link.atomic_claim_failed", "claim_device_link", "atomic_claim", err)
	}

	// A public, unauthenticated pairing request carries no tenant scope: the
	// pairing code just consumed is the credential, and the link's tenant and
	// company scope every Postgres call from here on (pos_devices is FORCE ROW
	// LEVEL SECURITY).
	ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: link.TenantID, CompanyID: link.CompanyID})

	// Release an unsuccessful claim only if it is still the claim we consumed.
	restoreOnFailure := true
	defer func() {
		if !restoreOnFailure {
			return
		}
		restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if err := s.linkStore.RestoreClaim(restoreCtx, link); err != nil {
			_ = logPOSSessionError(
				restoreCtx, "pos_session.device_link.restore_claim_failed", "claim_device_link", "restore_claim", err,
				slog.String("link_id", link.LinkID),
			)
		}
	}()

	// Enforce tenant security policy (IP restrictions).
	tsc, err := s.loadTenantSecurity(ctx, link.TenantID)
	if err != nil {
		return nil, err
	}
	// A code generated before the tenant switched to admin-only pairing
	// must not pair a till after the switch.
	if tsc.PairingMode == types.PairingModeAdminOnly {
		observability.RecordPOSSecurityDenial("pairing_mode")
		return nil, apperr.Forbidden("pairing codes are disabled — use admin login on the terminal")
	}
	if !tsc.IsIPAllowed(claimIP) {
		observability.RecordPOSSecurityDenial("ip")
		return nil, apperr.Forbidden("device pairing not allowed from this network")
	}

	// Enforce fingerprint requirement (mirror BindDevice).
	if tsc.FingerprintRequired && (req.Fingerprint == nil || req.Fingerprint.IsEmpty()) {
		return nil, apperr.BadRequest("device fingerprint is required by tenant security policy")
	}

	deviceID := uuid.NewString()
	now := time.Now().UTC()
	rec := types.DeviceRecord{
		ID:         deviceID,
		TenantID:   link.TenantID,
		CompanyID:  link.CompanyID,
		RegisterID: link.RegisterID,
		Label:      link.Label,
		Status:     "active",
		BoundBy:    "device-link",
		BoundAt:    now,
	}
	if req.Fingerprint != nil {
		rec.FingerprintHash = req.Fingerprint.Hash()
	}
	effectiveTTL := tsc.EffectiveDeviceTTL(s.deviceTTL)
	token, err := s.issueDeviceToken(ctx, deviceID, link.TenantID, link.CompanyID, effectiveTTL)
	if err != nil {
		return nil, logPOSSessionError(
			ctx, "pos_session.device_link.token_issue_failed", "claim_device_link", "issue_device_token", err,
			slog.String("link_id", link.LinkID),
			slog.String("device_id", deviceID),
		)
	}
	if err := s.saveNewDevice(ctx, rec, link.LinkID); err != nil {
		return nil, logPOSSessionError(
			ctx, "pos_session.device_link.save_device_failed", "claim_device_link", "save_device", err,
			slog.String("link_id", link.LinkID),
			slog.String("device_id", deviceID),
			slog.String("register_id", link.RegisterID),
		)
	}
	restoreOnFailure = false

	// Update the link in Redis.
	link.ClaimedBy = deviceID
	link.ClaimedAt = now.Format(time.RFC3339)
	if err := s.linkStore.UpdateAfterClaim(ctx, link, postClaimRetention); err != nil {
		_ = logPOSSessionError(
			ctx, "pos_session.device_link.post_claim_update_failed", "claim_device_link", "update_after_claim", err,
			slog.String("link_id", link.LinkID),
			slog.String("device_id", deviceID),
		)
	}

	// Audit.
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:   link.TenantID,
		EventType:  repository.AuditEventLinkClaim,
		DeviceID:   deviceID,
		RegisterID: link.RegisterID,
		CompanyID:  link.CompanyID,
		Actor:      "device-link",
		ClientIP:   claimIP,
		Meta: map[string]any{
			"link_id": link.LinkID,
			"method":  string(link.Method),
		},
	})

	tenantSlug := deriveTenantSlug(s.store.LoadTenantHost(ctx, link.TenantID))
	return &types.DeviceLinkClaimResponse{
		DeviceID:     deviceID,
		DeviceToken:  token,
		RegisterID:   link.RegisterID,
		RegisterName: link.RegisterName,
		TenantID:     link.TenantID,
		TenantSlug:   tenantSlug,
		CompanyID:    link.CompanyID,
		Label:        link.Label,
		ExpiresAt:    now.Add(effectiveTTL).Unix(),
	}, nil
}

func (s *service) RevokeDeviceLink(ctx context.Context, tenantID string, req types.DeviceLinkRevokeRequest) error {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.RevokeDeviceLink")
	defer span.End()
	if strings.TrimSpace(tenantID) == "" {
		return apperr.BadRequest("tenant scope required")
	}
	if strings.TrimSpace(req.LinkID) == "" {
		return apperr.BadRequest("link_id is required")
	}
	link, err := s.linkStore.LookupByLinkID(ctx, req.LinkID)
	if err != nil {
		return logPOSSessionError(
			ctx, "pos_session.device_link.lookup_failed", "revoke_device_link", "lookup_link", err,
			slog.String("link_id_hash", logging.EventID(req.LinkID)),
		)
	}
	if !linkVisibleToCaller(ctx, link, tenantID) {
		return apperr.NotFoundMsg("device link not found")
	}
	// A used code paired a till: revoking it now would report "revoked"
	// while the till stays paired. The till is unpaired from the device list.
	if link.Claimed {
		return apperr.Conflict("pairing code was already used — unpair the terminal from the device list instead")
	}
	found, err := s.linkStore.RemoveUnclaimedByLinkID(ctx, tenantID, req.LinkID)
	if errors.Is(err, repository.ErrLinkAlreadyClaimed) {
		return apperr.Conflict("pairing code was already used — unpair the terminal from the device list instead")
	}
	if err != nil {
		return logPOSSessionError(
			ctx, "pos_session.device_link.remove_failed", "revoke_device_link", "remove_link", err,
			slog.String("link_id", link.LinkID),
		)
	}
	if !found {
		return apperr.NotFoundMsg("device link not found")
	}

	// Audit.
	s.store.EmitAuditEvent(ctx, repository.PosAuditEntry{
		TenantID:  tenantID,
		EventType: repository.AuditEventLinkRevoke,
		Meta:      map[string]any{"link_id": req.LinkID},
	})

	return nil
}

func (s *service) GetDeviceLinkStatus(ctx context.Context, tenantID, linkID string) (*types.DeviceLinkStatusResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.service.GetDeviceLinkStatus")
	defer span.End()
	if strings.TrimSpace(tenantID) == "" {
		return nil, apperr.BadRequest("tenant scope required")
	}
	if strings.TrimSpace(linkID) == "" {
		return nil, apperr.BadRequest("link_id is required")
	}

	link, err := s.linkStore.LookupByLinkID(ctx, linkID)
	if err != nil {
		return nil, logPOSSessionError(
			ctx, "pos_session.device_link.status_lookup_failed", "get_device_link_status", "lookup_link", err,
			slog.String("link_id_hash", logging.EventID(linkID)),
		)
	}
	if !linkVisibleToCaller(ctx, link, tenantID) {
		return &types.DeviceLinkStatusResponse{LinkID: linkID, Status: types.DeviceLinkStatusUnknown}, nil
	}

	resp := &types.DeviceLinkStatusResponse{
		LinkID:     link.LinkID,
		RegisterID: link.RegisterID,
		ExpiresAt:  link.ExpiresAt.UnixMilli(),
	}
	switch {
	case link.Claimed:
		resp.Status = types.DeviceLinkStatusClaimed
		resp.DeviceID = link.ClaimedBy
		if t, parseErr := time.Parse(time.RFC3339, link.ClaimedAt); parseErr == nil {
			resp.ClaimedAt = t.UnixMilli()
		}
	case time.Now().After(link.ExpiresAt):
		resp.Status = types.DeviceLinkStatusExpired
	default:
		resp.Status = types.DeviceLinkStatusPending
	}
	return resp, nil
}

// linkVisibleToCaller reports whether a pairing link belongs to the caller's
// tenant and, for a company-scoped caller, to the caller's company (the one
// GenerateDeviceLink pins such a caller's links to).
func linkVisibleToCaller(ctx context.Context, link *types.PendingLink, tenantID string) bool {
	if link == nil || link.TenantID != tenantID {
		return false
	}
	company := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	return company == "" || link.CompanyID == company
}
