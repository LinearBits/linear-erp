package service

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/repository"
	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformidentity "github.com/LinearBits/linear-erp/internal/platform/identity"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func deriveTenantSlug(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" {
		return ""
	}
	if idx := strings.Index(host, "://"); idx >= 0 {
		host = host[idx+3:]
	}
	if idx := strings.LastIndex(host, ":"); idx >= 0 && idx > strings.LastIndex(host, "]") {
		host = host[:idx]
	}
	parts := strings.Split(host, ".")
	if len(parts) < 2 {
		return ""
	}
	label := parts[0]
	if !slugPattern.MatchString(label) {
		return ""
	}
	return label
}

const maxDevicesPerRegister = 300

type service struct {
	deps               pluginkit.ServiceDeps
	store              *repository.Store
	linkStore          *repository.RedisLinkStore
	deviceTTL          time.Duration
	sessionTTL         time.Duration
	pinFingerprintKeys [][]byte
	// loadPin reads a cashier's PIN record as the till reads it
	// (Store.LoadPin).
	loadPin func(ctx context.Context, till *types.DeviceRecord, userID string) (*types.PinRecord, error)
}

func NewService(deps pluginkit.ServiceDeps) types.Service {
	deviceTTL := deps.Config.POSDeviceTTL
	sessionTTL := deps.Config.POSSessionTTL
	if sessionTTL <= 0 {
		sessionTTL = 30 * time.Minute
	}
	store := repository.NewStore(deps.Redis, deps.DB, deviceTTL)
	store.Staff = func(ctx context.Context) (plugincaps.HRTillStaffPort, bool, error) {
		return pluginkit.ResolveOptional(ctx, deps.Registry, pluginkit.HRTillStaffCapability)
	}
	var pinFPKeys [][]byte
	if len(deps.Config.EncryptionKey) >= secretbox.KeySize {
		pinFPKeys = secretbox.DeriveKeys(deps.Config.EncryptionKey, deps.Config.EncryptionKeysPrevious, platformidentity.PINFingerprintPurpose)
	}
	return &service{
		deps:  deps,
		store: store,
		loadPin: func(ctx context.Context, till *types.DeviceRecord, userID string) (*types.PinRecord, error) {
			warehouseID, _, err := store.LoadRegisterLocation(ctx, till.TenantID, till.CompanyID, till.RegisterID)
			if err != nil {
				return nil, err
			}
			return store.LoadPin(ctx, till.TenantID, till.CompanyID, userID, warehouseID)
		},
		linkStore:          repository.NewRedisLinkStoreWithDB(deps.Redis, deps.DB),
		deviceTTL:          deviceTTL,
		sessionTTL:         sessionTTL,
		pinFingerprintKeys: pinFPKeys,
	}
}

// hasSessionBackend reports whether POS sessions have a live backing store
// (Redis when configured, or Postgres fallback via pos_ephemeral_kv).
func (s *service) hasSessionBackend() bool {
	return s.deps.Redis != nil || s.deps.DB != nil
}

func (s *service) DeviceTTL() time.Duration {
	return s.deviceTTL
}

// resolvePairingCompany is the company a device bind or pairing-code generate
// may target: JWT company when the caller is company-scoped, otherwise the
// request body. The register must belong to that tenant and company.
func (s *service) resolvePairingCompany(ctx context.Context, tenantID, reqCompanyID, registerID string) (string, error) {
	companyID := strings.TrimSpace(tenant.FromContext(ctx).CompanyID)
	if companyID == "" {
		companyID = strings.TrimSpace(reqCompanyID)
	}
	if companyID == "" {
		return "", apperr.BadRequest("company_id is required")
	}
	if strings.TrimSpace(registerID) == "" {
		return "", apperr.BadRequest("register_id is required")
	}
	owned, err := s.store.LoadRegisterCompany(ctx, tenantID, companyID, registerID)
	if err != nil {
		return "", logPOSSessionError(ctx, "pos_session.device.register_lookup_failed", "resolve_pairing_company", "load_register", err,
			slog.String("register_id", registerID),
		)
	}
	if owned == "" {
		return "", apperr.NotFoundMsg("register not found")
	}
	return owned, nil
}

func logPOSSessionError(ctx context.Context, event, operation, step string, err error, attrs ...slog.Attr) error {
	level := slog.LevelError
	kind := logging.ErrorKindInfra
	if logging.IsContextCanceled(err) {
		level = slog.LevelInfo
		kind = logging.ErrorKindTransient
	} else {
		var appErr *apperr.AppError
		if errors.As(err, &appErr) && appErr.Code != apperr.CodeInternal {
			level = slog.LevelWarn
			kind = logging.ErrorKindDomain
		}
	}
	all := []slog.Attr{
		logging.ErrorAttr(err),
		slog.String(logging.FieldFailureLocation, "pos_session.service"),
		slog.String(logging.FieldFailureStep, step),
		slog.String(logging.FieldErrorKind, string(kind)),
		slog.String("module", "pos_session"),
		slog.String("operation", operation),
	}
	all = append(all, attrs...)
	logging.InfraEvent(ctx, level, event, all...)
	return err
}
