package service

import (
	"context"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/repository"
	"github.com/LinearBits/linear-erp/internal/modules/webhooks/types"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// safeWebhookURL returns only the host+path of the webhook URL for logging.
func safeWebhookURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "[invalid-url]"
	}
	return u.Scheme + "://" + u.Host + u.Path
}

const (
	webhookEntity      = "Webhook"
	webhookLogEntity   = "WebhookLog"
	webhookQueueEntity = "WebhookDeliveryQueue"
	maxRetries         = 4
	deliveryTimeout    = 10 * time.Second
)

// maxResponseDrainBytes bounds how much of a receiver's response body is read
// so a hostile endpoint cannot stream data and hold a worker slot.
const maxResponseDrainBytes = 64 << 10

var retryDelays = [maxRetries]time.Duration{
	1 * time.Second,
	5 * time.Second,
	30 * time.Second,
	5 * time.Minute,
}

// clampRetryBudget maps a per-subscription max_retries onto [1, maxRetries];
// zero/unset means the global default.
func clampRetryBudget(n int) int {
	if n <= 0 || n > maxRetries {
		return maxRetries
	}
	return n
}

// retryDelay returns the backoff before retry number attempt+1, clamped to the
// last configured delay.
func retryDelay(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	if attempt >= len(retryDelays) {
		attempt = len(retryDelays) - 1
	}
	return retryDelays[attempt]
}

// DefaultWebhookService is the production implementation of [types.WebhookService].
type DefaultWebhookService struct {
	*crud.CompositeService
	crudPort       plugincaps.CRUDPort
	eventBus       *events.Bus
	client         *http.Client
	workerStop     chan struct{}
	workerStopOnce sync.Once
	// claimMu makes this process's delivery workers claim one at a time.
	claimMu sync.Mutex
	// workers overrides deliveryWorkers (tests).
	workers       int
	crypto        *secretCrypto
	breakers      *breakerRegistry
	repo          deliveryStore
	pluginEnabled func(ctx context.Context, tenantID, pluginID string) (bool, error)
	logs          *crud.CompositeService
	queue         *crud.CompositeService
	// testSends limits test sends per webhook; nil means no limit (tests).
	testSends resilience.RateLimiter
	// deadLetterInFlight prevents concurrent retries of the same dead-letter
	// log entry in-process (cross-replica claiming requires a schema column).
	deadLetterInFlight sync.Map
}

func NewService(deps pluginkit.ServiceDeps) types.WebhookService {
	svc := &DefaultWebhookService{
		crudPort:      deps.CRUD,
		eventBus:      deps.EventBus,
		client:        SafeHTTPClient(deliveryTimeout),
		workerStop:    make(chan struct{}),
		crypto:        newSecretCrypto(deps.Config.EncryptionKey, deps.Config.EncryptionKeysPrevious...),
		breakers:      newBreakerRegistry(),
		repo:          repository.New(deps.DB),
		pluginEnabled: deps.PluginEnabled,
		logs:          newDeliveryRecordService("WebhookLog", "a delivery log is written by webhook delivery", deps),
		queue:         newDeliveryRecordService("WebhookDeliveryQueue", "a delivery is queued by webhook delivery", deps),
		testSends:     resilience.NewRateLimiter(deps.Redis),
	}
	cfg := crud.RevisionedEntityConfigFor(webhookEntity, "webhooks")
	cfg.DefaultStatus = "active"
	cfg.SoftDeleteField = "deleted_at"
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.BeforeCreate = func(ctx context.Context, data map[string]any) error {
		if err := requireWebhookDomainWrite(ctx); err != nil {
			return err
		}
		return svc.prepareWebhookWrite(ctx, data, true)
	}
	// The patch alone is checked: a hook on the stored row merged with the
	// patch would re-resolve the stored URL on every save, so a webhook whose
	// host no longer resolves could not even be disabled.
	cfg.NormalizeUpdate = func(ctx context.Context, _ string, data map[string]any) error {
		if err := requireWebhookDomainWrite(ctx); err != nil {
			return err
		}
		return svc.prepareWebhookWrite(ctx, data, false)
	}
	cfg.BeforeDelete = func(ctx context.Context, _ string) error {
		return requireWebhookDomainWrite(ctx)
	}
	svc.CompositeService = crud.NewCompositeServiceFromDeps(cfg, deps)
	return svc
}

func (s *DefaultWebhookService) Logs() crud.Service { return s.logs }

func (s *DefaultWebhookService) DeliveryQueue() crud.Service { return s.queue }

// ensureSystemScope gives a background flow without an authenticated request
// the platform role, so its queue SQL passes row-level security across
// tenants. An entity write still needs a tenant in scope: processDelivery
// runs each delivery inside its own.
func ensureSystemScope(ctx context.Context) context.Context {
	scope := tenant.FromContext(ctx)
	if scope.Role == "" {
		scope.Role = "platform_admin"
	}
	return tenant.WithScope(ctx, scope)
}
