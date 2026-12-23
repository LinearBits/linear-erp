package app

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	"github.com/LinearBits/linear-erp/internal/platform/audit/breakglass"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func buildAuditWriters(
	entityRepo repository.EntityRepository,
	cfg platformcfg.Config,
) (pool *platformaudit.WorkerPool, writer *platformaudit.AsyncWriter, auditWriter platformaudit.Writer) {
	// NewWorkerPool falls back to its internal defaults when these are <= 0.
	pool = platformaudit.NewWorkerPool(entityRepo, cfg.AuditWorkers, cfg.AuditQueueSize)
	pool.Start()
	writer = platformaudit.NewWriter(entityRepo, pool)
	auditWriter = writer
	breakglass.SetRecorder(breakGlassAuditRecorder(auditWriter))
	return pool, writer, auditWriter
}

// breakGlassAuditRecorder writes every break-glass override to audit_logs,
// with its reason. An override outside any tenant (an unscoped cross-tenant
// read) is recorded in the platform's own tenant, where the platform console
// lists it.
func breakGlassAuditRecorder(w platformaudit.Writer) breakglass.Recorder {
	return func(ctx context.Context, event string, attrs []slog.Attr) {
		scope := tenant.FromContext(ctx)
		tenantID, companyID := strings.TrimSpace(scope.TenantID), strings.TrimSpace(scope.CompanyID)
		if tenantID == "" {
			tenantID, companyID = tenant.SystemTenantID, ""
		}
		meta := make(map[string]any, len(attrs)+1)
		for _, a := range attrs {
			meta[a.Key] = a.Value.Resolve().Any()
		}
		meta["reason"] = breakglass.Reason(ctx)
		entityID, _ := meta["entity"].(string)
		if id, ok := meta["approval_id"].(string); ok && id != "" {
			entityID = id
		}
		w.WriteEntry(ctx, platformaudit.Entry{
			EntityType:       "BreakGlass",
			EntityID:         entityID,
			Action:           "break_glass." + event,
			TenantID:         tenantID,
			CompanyID:        companyID,
			UserID:           strings.TrimSpace(scope.UserID),
			ImpersonatorID:   scope.ImpersonatorID,
			ImpersonatorRole: scope.ImpersonatorRole,
			RequestID:        logging.RequestIDFromContext(ctx),
			IPAddress:        platformaudit.IPFromContext(ctx),
			Metadata:         meta,
			Timestamp:        time.Now(),
		})
	}
}

func buildJWTManager(cfg platformcfg.Config, rdb *redis.Client) (*platformauth.JWTManager, error) {
	// Manager approval tokens are HMAC-signed with their own key derived from
	// APP_ENCRYPTION_KEY, so rotating the JWT keys does not void pending approvals.
	approvalKeys := secretbox.DeriveKeys(cfg.EncryptionKey, cfg.EncryptionKeysPrevious, "approval-token")
	previousKeys := make([]string, 0, len(cfg.EncryptionKeysPrevious))
	for _, key := range approvalKeys[1:] {
		previousKeys = append(previousKeys, hex.EncodeToString(key))
	}
	approval.SetSigningSecret(hex.EncodeToString(approvalKeys[0]), previousKeys...)
	if rdb != nil {
		approval.SetNonceStore(approval.NewRedisNonceStore(rdb))
	}
	expiry := time.Duration(cfg.JWTExpiryHours) * time.Hour
	var store platformauth.RevocationStore
	if rdb != nil {
		store = platformauth.NewCachedRevocationStore(platformauth.NewRedisRevocationStore(rdb))
	}

	priv := strings.TrimSpace(cfg.JWTPrivateKey)
	pub := strings.TrimSpace(cfg.JWTPublicKey)
	if priv != "" && pub != "" {
		kid := strings.TrimSpace(cfg.JWTKeyID)
		if kid == "" {
			kid = "current"
		}
		keys := []platformauth.RS256Key{{ID: kid, PrivatePEM: priv, PublicPEM: pub}}
		prevPriv := strings.TrimSpace(cfg.JWTPrivateKeyPrevious)
		prevPub := strings.TrimSpace(cfg.JWTPublicKeyPrevious)
		if prevPriv != "" && prevPub != "" {
			kidPrev := strings.TrimSpace(cfg.JWTKeyIDPrevious)
			if kidPrev == "" {
				kidPrev = "previous"
			}
			if kid == kidPrev {
				return nil, fmt.Errorf("JWT_KID and JWT_KID_PREVIOUS must differ when JWT_PRIVATE_KEY_PREVIOUS is set")
			}
			keys = append(keys, platformauth.RS256Key{ID: kidPrev, PrivatePEM: prevPriv, PublicPEM: prevPub})
		}
		return platformauth.NewJWTManagerRS256Ring(keys, 0, expiry, store)
	}

	if cfg.AppEnv.IsProductionLike() {
		return nil, fmt.Errorf("JWT_PRIVATE_KEY and JWT_PUBLIC_KEY are required in production or staging (RS256)")
	}

	prev := strings.TrimSpace(cfg.JWTSecretPrevious)
	if prev != "" {
		kid := strings.TrimSpace(cfg.JWTKeyID)
		if kid == "" {
			kid = "current"
		}
		kidPrev := strings.TrimSpace(cfg.JWTKeyIDPrevious)
		if kidPrev == "" {
			kidPrev = "previous"
		}
		if len(prev) < 32 {
			return nil, fmt.Errorf("JWT_SECRET_PREVIOUS must be at least 32 characters")
		}
		if kid == kidPrev {
			return nil, fmt.Errorf("JWT_KID and JWT_KID_PREVIOUS must differ when JWT_SECRET_PREVIOUS is set")
		}
		keys := []platformauth.HMACKey{
			{ID: kid, Secret: cfg.JWTSecret},
			{ID: kidPrev, Secret: prev},
		}
		return platformauth.NewJWTManagerHMACRing(keys, 0, expiry, store)
	}

	if strings.TrimSpace(cfg.JWTKeyID) != "" || strings.TrimSpace(cfg.JWTKeyIDPrevious) != "" {
		return nil, fmt.Errorf("JWT_KID fields require JWT_SECRET_PREVIOUS to be set")
	}

	if rdb != nil {
		return platformauth.NewJWTManagerWithRevocation(cfg.JWTSecret, expiry, store), nil
	}
	return platformauth.NewJWTManager(cfg.JWTSecret, expiry), nil
}
