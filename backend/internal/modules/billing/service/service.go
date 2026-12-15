package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go.opentelemetry.io/otel/codes"

	"github.com/LinearBits/linear-erp/internal/modules/billing/types"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Service owns billing: the plan catalog, checkout and portal sessions,
// tenant billing reads, and Stripe webhook processing.
type Service interface {
	// ProcessWebhook ingests a verified Stripe webhook body. On a non-nil
	// error, retry reports whether the caller should answer 5xx so Stripe
	// redelivers.
	ProcessWebhook(ctx context.Context, body []byte) (retry bool, err error)

	GetCustomer(ctx context.Context, tenantID string) (*types.StripeCustomer, error)
	GetActiveSubscription(ctx context.Context, tenantID string) (*types.StripeSubscription, error)
	ListInvoices(ctx context.Context, tenantID string, limit, offset int) ([]types.StripeInvoice, error)
	CountInvoices(ctx context.Context, tenantID string) (int, error)
	ListPaymentMethods(ctx context.Context, tenantID string) ([]types.StripePaymentMethod, error)

	// ListPlans returns the plans a tenant can buy.
	ListPlans(ctx context.Context) ([]types.Plan, error)
	// StartCheckout opens a Stripe Checkout session for a plan and returns its URL.
	StartCheckout(ctx context.Context, tenantID string, req types.CheckoutRequest) (string, error)
	// OpenPortal opens the Stripe customer portal and returns its URL.
	OpenPortal(ctx context.Context, tenantID, returnURL string) (string, error)

	// ListAllPlans, CreatePlan and SavePlan manage the catalog (platform
	// operators). CreatePlan refuses a code that is already taken; SavePlan
	// replaces the plan with that code.
	ListAllPlans(ctx context.Context) ([]types.Plan, error)
	CreatePlan(ctx context.Context, p types.Plan) (*types.Plan, error)
	SavePlan(ctx context.Context, p types.Plan) (*types.Plan, error)
}

// DefaultService is the default Service implementation.
type DefaultService struct {
	repo   types.Repository
	stripe *StripeClient
}

// NewService creates a billing service. stripe is nil when Stripe is not
// configured; checkout and the portal then answer 503.
func NewService(repo types.Repository, stripe *StripeClient) *DefaultService {
	return &DefaultService{repo: repo, stripe: stripe}
}

// ProcessWebhook parses the webhook envelope, enforces idempotency, records the
// event for audit, dispatches it to the appropriate processor, and marks it
// processed only after successful handling.
//
// The boolean return reports whether the failure is retryable: when true the
// handler should respond with a 5xx so Stripe replays the event later; when
// false the event was either malformed or already processed and the handler
// should respond 200 to acknowledge receipt.
func (s *DefaultService) ProcessWebhook(ctx context.Context, body []byte) (retry bool, err error) {
	ctx, span := observability.StartSpan(ctx, "billing.ProcessWebhook")
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
	var evt stripeEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "billing.webhook.parse_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("failure_step", "json_unmarshal"),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		// Malformed payload: ack so Stripe stops retrying a body we can never parse.
		return false, nil
	}

	if evt.ID == "" || evt.Type == "" {
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.missing_id_or_type",
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "validate_payload_identity"),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return false, nil
	}

	tenantID, err := s.resolveWebhookTenant(ctx, evt)
	if errors.Is(err, errWebhookTenantMismatch) {
		// Never apply an event to a tenant other than the one that owns the
		// Stripe customer; acknowledge it so Stripe stops redelivering.
		logging.InfraEvent(ctx, slog.LevelError, "billing.webhook.tenant_mismatch",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("event_id", evt.ID),
			slog.String("event_type", evt.Type),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return false, nil
	}
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "billing.webhook.tenant_lookup_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("failure_step", "resolve_tenant"),
			slog.String("event_id", evt.ID),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return true, err
	}
	if tenantID == "" && stripeEventRequiresTenant(evt.Type) {
		err := fmt.Errorf("stripe webhook %s missing tenant_id", evt.Type)
		// A fresh event may race the customer row that maps it to a tenant, so
		// let Stripe replay it for a while; after that, acknowledge it so an
		// unmappable event cannot keep failing until Stripe disables the endpoint.
		retry := !stripeEventOlderThan(evt, unmappedEventRetryWindow, time.Now())
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.missing_tenant_id",
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "extract_tenant_id"),
			slog.String("event_id", evt.ID),
			slog.String("event_type", evt.Type),
			slog.Bool("will_retry", retry),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		if !retry {
			return false, nil
		}
		return true, err
	}

	// The webhook is a PublicRoute with no tenant in the URL, so the request ctx
	// carries no RLS scope. Every stripe_* table has FORCE ROW LEVEL SECURITY, so
	// unscoped INSERT/UPDATE writes (starting with ClaimWebhookEvent below) are
	// rejected. Scope the ctx once here: to the resolved tenant when known (covers
	// the tenant_id-bearing bookkeeping rows and all upsert handlers), else bypass
	// RLS for the tenant-agnostic billing.stripe_webhook_events bookkeeping write.
	if tenantID != "" {
		ctx = tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID})
	} else {
		ctx = tenant.BypassContext(ctx)
	}

	// Atomically claim the event row before side effects so concurrent deliveries
	// cannot double-process the same stripe_event_id.
	webhookEvt := &types.StripeWebhookEvent{
		StripeEventID: evt.ID,
		EventType:     evt.Type,
		APIVersion:    evt.APIVersion,
		TenantID:      tenantID,
		Payload:       body,
	}
	claimed, alreadyProcessed, err := s.repo.ClaimWebhookEvent(ctx, webhookEvt)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "billing.webhook.claim_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("failure_step", "claim_webhook_event"),
			slog.String("event_id", evt.ID),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return true, err
	}
	if alreadyProcessed {
		logging.InfraEvent(ctx, slog.LevelInfo, "billing.webhook.concurrent_claimed_already_processed",
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindDomain)),
			slog.String("failure_step", "dedupe_check"),
			slog.String("event_id", evt.ID),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return false, nil
	}
	if !claimed {
		logging.InfraEvent(ctx, slog.LevelInfo, "billing.webhook.concurrent_claim",
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindClient)),
			slog.String("failure_step", "claim_webhook_event"),
			slog.String("event_id", evt.ID),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return true, fmt.Errorf("webhook event %s already claimed for processing", evt.ID)
	}

	// Process the event based on type.
	if pErr := s.processWebhookEvent(ctx, evt, tenantID); pErr != nil {
		logging.InfraEvent(ctx, slog.LevelError, "billing.webhook.process_failed",
			logging.ErrorAttr(pErr),
			slog.String(logging.FieldFailureLocation, "billing.service.processWebhookEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("failure_step", "process_webhook_event"),
			slog.String("event_id", evt.ID),
			slog.String("event_type", evt.Type),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		logging.InfraEvent(ctx, slog.LevelWarn, "billing.webhook.process_failed_will_retry",
			slog.String(logging.FieldFailureLocation, "billing.service.processWebhookEvent"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("failure_step", "retry_decision"),
			slog.String("event_id", evt.ID),
			slog.String("event_type", evt.Type),
			slog.String("error", pErr.Error()),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return true, pErr
	}

	// Mark as processed only after successful handling so Stripe retries can replay failures.
	if err := s.repo.MarkWebhookProcessed(ctx, evt.ID); err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "billing.webhook.mark_processed_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "billing.service.ProcessWebhook"),
			slog.String(logging.FieldErrorKind, string(logging.ErrorKindInfra)),
			slog.String("failure_step", "mark_processed"),
			slog.String("event_id", evt.ID),
			slog.String("module", "billing"),
			slog.String("operation", "process_webhook"),
		)
		return true, err
	}

	return false, nil
}

// unmappedEventRetryWindow is how long an event whose tenant cannot be resolved
// is retried before it is acknowledged and dropped.
const unmappedEventRetryWindow = time.Hour

func stripeEventOlderThan(evt stripeEvent, window time.Duration, now time.Time) bool {
	if evt.Created <= 0 {
		return false
	}
	return now.Sub(time.Unix(evt.Created, 0)) > window
}

// resolveWebhookTenant maps a webhook to its tenant: object metadata first
// (including the subscription metadata Stripe copies onto invoices), then the
// stripe_customers row for the object's customer. Stripe does not copy
// customer/subscription metadata onto invoices or payment methods.
//
// When the customer is already mapped, that mapping is authoritative: metadata
// naming a different tenant (a dashboard edit, a reused customer) yields
// errWebhookTenantMismatch instead of writing into the other tenant.
func (s *DefaultService) resolveWebhookTenant(ctx context.Context, evt stripeEvent) (string, error) {
	metaTenant := strings.TrimSpace(extractTenantID(evt.Data.Object))
	if !stripeEventRequiresTenant(evt.Type) {
		return metaTenant, nil
	}
	var mapped string
	if customerID := strings.TrimSpace(eventCustomerID(evt)); customerID != "" {
		lookupCtx := tenant.BypassContext(ctx)
		id, err := s.repo.TenantIDForStripeCustomer(lookupCtx, customerID)
		if err != nil {
			return "", err
		}
		mapped = strings.TrimSpace(id)
	}
	switch {
	case mapped == "":
		return metaTenant, nil
	case metaTenant != "" && !strings.EqualFold(metaTenant, mapped):
		return "", fmt.Errorf("%w: metadata tenant %s, customer tenant %s", errWebhookTenantMismatch, metaTenant, mapped)
	default:
		return mapped, nil
	}
}

var errWebhookTenantMismatch = errors.New("stripe webhook metadata tenant does not match the customer's tenant")
