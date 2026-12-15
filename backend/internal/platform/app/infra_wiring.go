package app

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"

	"github.com/LinearBits/linear-erp/internal/platform/approval"
	platformaudit "github.com/LinearBits/linear-erp/internal/platform/audit"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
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
	return pool, writer, auditWriter
}

func buildJWTManager(cfg platformcfg.Config, rdb *redis.Client) (*platformauth.JWTManager, error) {
	// Manager approval tokens are HMAC-signed with their own key derived from
	// APP_ENCRYPTION_KEY, so rotating the JWT keys does not void pending approvals.
	approval.SetSigningSecret(hex.EncodeToString(secretbox.DeriveKey(cfg.EncryptionKey, "approval-token")))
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
