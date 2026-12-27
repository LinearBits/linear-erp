package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	customersrepo "github.com/LinearBits/linear-erp/internal/modules/customers/repository"
	"github.com/LinearBits/linear-erp/internal/modules/customers/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/docnumber"
	"github.com/LinearBits/linear-erp/internal/platform/entityaccess"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/store"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func customersDomainOnly(err error) bool {
	return apperr.IsClientStatus(err)
}

// DefaultService is the production implementation of the customer [Service].
type DefaultService struct {
	*crud.BaseService[types.Customer]
	interactions *crud.BaseService[types.CustomerInteraction]
	segments     *crud.BaseService[types.CustomerSegment]
	enquiries    crud.Service
	campaigns    crud.Service
	groups       *crud.BaseService[customerGroup]
	transactions *crud.BaseService[types.CustomerTransaction]
	custRepo     customerStore
	txMgr        db.TxManager
	authz        plugincaps.AuthorizationPort
	financePost  plugincaps.FinancePostPort
	crud         plugincaps.CRUDPort
	records      *entityaccess.Service
	publish      eventPublisher
	registry     pluginkit.ServiceRegistry
}

// eventPublisher enqueues an event in the save's transaction.
type eventPublisher interface {
	PublishEventTx(ctx context.Context, eventType events.Type, tenantID, companyID, entityID string, payload map[string]any) error
}

// customerStore is the customers module's Postgres repository.
type customerStore interface {
	customersrepo.CustomerRepository
	// AdjustStoreCredit moves store_credit_balance by delta, never below zero.
	AdjustStoreCredit(ctx context.Context, tenantID, companyID, customerID string, delta float64) (before, after float64, err error)
	// AcquireCreditIdempotencyLock serializes store-credit moves of one
	// reference for the rest of the transaction.
	AcquireCreditIdempotencyLock(ctx context.Context, tenantID, companyID, refType, refID string) error
}

// NewService constructs a customer [DefaultService].
func NewService(deps pluginkit.ServiceDeps) Service {
	return newService(deps, customersrepo.NewRepository(deps.DB))
}

func newService(deps pluginkit.ServiceDeps, custRepo customerStore) *DefaultService {
	var svc *DefaultService
	consents, _ := custRepo.(consentStore)
	saved := func(ctx context.Context, id string, data map[string]any) error {
		if consents != nil {
			if err := recordSavedConsents(ctx, consents, id, data); err != nil {
				return err
			}
		}
		return svc.afterCreditTermsSaved(ctx, id, data)
	}
	cs := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:     "Customer",
		Module:         "customers",
		EventCreated:   events.CustomerCreated,
		EventUpdated:   events.CustomerUpdated,
		DefaultStatus:  "active",
		Validators:     crud.RequireFields("full_name"),
		SearchFields:   []string{"full_name", "email", "phone", "id"},
		EnableRevision: true,
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			stripCustomerLedgerFields(data)
			normalizePhoneField(data)
			// The profile, the barcode lookup and the welcome email show it.
			if db.TxFromContext(ctx) != nil || deps.DB != nil {
				if err := docnumber.AssignIfBlank(ctx, deps.DB, data, "customer_number", docnumber.CustomerSeries, docnumber.CustomerPrefix); err != nil {
					return err
				}
			}
			if err := normalizeCustomerStatus(data, false); err != nil {
				return err
			}
			if err := normalizeCustomerPaymentTerms(data); err != nil {
				return err
			}
			if err := svc.guardTaxExempt(ctx, "", data); err != nil {
				return err
			}
			return svc.guardCreditTerms(ctx, "", data)
		},
		AfterCreate: func(ctx context.Context, data map[string]any) error {
			return saved(ctx, conv.AsString(data["id"]), data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := svc.guardPageAddress(ctx, id, data); err != nil {
				return err
			}
			if err := svc.guardTaxExempt(ctx, id, data); err != nil {
				return err
			}
			return svc.guardCreditTerms(ctx, id, data)
		},
		AfterUpdate: saved,
		BeforeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := personaldata.RefuseErased(ctx, deps.CRUD, "Customer", id); err != nil {
				return err
			}
			if err := refuseJoined(ctx, deps.CRUD, id); err != nil {
				return err
			}
			stripCustomerLedgerFields(data)
			normalizePhoneField(data)
			if err := normalizeCustomerPaymentTerms(data); err != nil {
				return err
			}
			return normalizeCustomerStatus(data, true)
		},
		AfterLifecycle: func(ctx context.Context, id, action string, _ map[string]any) error {
			if action != crud.LifecycleArchive {
				if err := personaldata.RefuseErased(ctx, deps.CRUD, "Customer", id); err != nil {
					return err
				}
				if err := refuseJoined(ctx, deps.CRUD, id); err != nil {
					return err
				}
			}
			return svc.guardCustomerArchive(ctx, id, action)
		},
	}, deps)
	cs.CRUDService.WithAudit(deps.Audit)

	svc = &DefaultService{
		BaseService:  crud.NewBaseService[types.Customer](cs),
		interactions: newInteractionService(deps),
		segments:     newCustomerSegmentService(deps),
		enquiries:    newEnquiryService(deps),
		campaigns:    newCampaignService(deps),
		groups:       newCustomerGroupService(deps),
		transactions: newCustomerTransactionService(deps),
		custRepo:     custRepo,
		txMgr:        deps.TxMgr,
		authz:        pluginkit.AuthorizationFromRegistry(deps.Registry),
		financePost:  journalpost.DeferringPost(deps.Registry, deps.Outbox),
		crud:         deps.CRUD,
		records:      entityaccess.FromDeps(deps),
		publish:      cs,
		registry:     deps.Registry,
	}
	svc.registerCreditLimitApprovalOutcome()
	return svc
}

// customerLedgerFields move only through finance, store credit, and loyalty.
// A customer save cannot set them.
var customerLedgerFields = []string{
	"account_balance", "store_credit_balance",
	"loyalty_points", "total_points_earned", "total_points_redeemed",
	// Purchase figures belong to the sales history, not to a profile edit.
	"total_orders", "total_purchases", "average_order_value", "first_purchase_date", "last_purchase_date",
	personaldata.ErasedColumn, mergedColumn, "merged_at",
}

func stripCustomerLedgerFields(data map[string]any) {
	if data == nil {
		return
	}
	for _, field := range customerLedgerFields {
		delete(data, field)
	}
}

// normalizeCustomerStatus keeps a customer on active, inactive, vip, or blocked.
// A blank status on create becomes active. Archive uses the archived flag.
func normalizeCustomerStatus(data map[string]any, isUpdate bool) error {
	raw, ok := data["status"]
	if !ok || raw == nil || strings.TrimSpace(conv.AsString(raw)) == "" {
		if !isUpdate {
			data["status"] = "active"
		}
		return nil
	}
	status := strings.ToLower(strings.TrimSpace(conv.AsString(raw)))
	switch status {
	case "active", "inactive", "vip", "blocked":
		data["status"] = status
		return nil
	default:
		return apperr.Validation("status must be active, inactive, vip, or blocked")
	}
}

// --- Typed interface ---

func (s *DefaultService) ListCustomersTyped(
	ctx context.Context,
	req types.ListCustomersRequest,
) (*types.ListCustomersResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListCustomersTyped")
	defer span.End()
	req.Normalize()
	res := pagination.Resolve(req.Page, req.Size)

	var items []types.Customer
	var total int64

	if req.Search != "" {
		result, searchErr := s.custRepo.SearchCustomers(
			ctx,
			req.TenantID,
			req.CompanyID,
			req.Search,
			store.QueryOptions{
				Pagination: types.Pagination{Limit: res.Size, Offset: res.Offset},
			},
		)
		if searchErr != nil {
			return nil, logging.LogAndReturn(ctx, "customers.search_failed", searchErr)
		}
		items = result.Items
		total = result.Total
	} else {
		var err error
		// A list counts its rows only on request.
		items, total, err = s.ListTyped(ctx, map[string]any{"include_total": true}, res.Size, res.Offset)
		if err != nil {
			if customersDomainOnly(err) {
				return nil, err
			}
			return nil, logging.LogInfraErrorAndReturn(ctx, "customers.list_failed", "customers.service.ListCustomersTyped", "list", err)
		}
	}

	return &types.ListCustomersResponse{
		Success:   true,
		Customers: items,
		Total:     total,
	}, nil
}

func (s *DefaultService) GetCustomerTyped(ctx context.Context, req types.GetCustomerRequest) (*types.CustomerResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetCustomerTyped")
	defer span.End()
	cust, err := s.GetTyped(ctx, req.ID)
	if err != nil {
		if customersDomainOnly(err) {
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "customers.get_failed", "customers.service.GetCustomerTyped", "get", err)
	}

	return &types.CustomerResponse{
		Success:  true,
		Customer: &cust,
	}, nil
}

// GetCustomerVisible returns the customer with the fields the caller's role
// may not read left out, as the entity API does.
func (s *DefaultService) GetCustomerVisible(ctx context.Context, req types.GetCustomerRequest) (*types.VisibleCustomerResponse, error) {
	resp, err := s.GetCustomerTyped(ctx, req)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(resp.Customer)
	if err != nil {
		return nil, err
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	if s.authz == nil {
		return nil, apperr.Forbidden("authorization is not available")
	}
	return &types.VisibleCustomerResponse{Success: true, Customer: s.authz.StripReadRestrictedFields(ctx, "Customer", row)}, nil
}

// --- CRM Interaction Methods ---

// LogInteraction records a new CRM touchpoint for any entity.
func (s *DefaultService) LogInteraction(ctx context.Context, req types.LogInteractionRequest) (*types.InteractionResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.LogInteraction")
	defer span.End()
	if req.EntityType == "" || req.EntityID == "" {
		return nil, apperr.Validation("entity_type and entity_id are required")
	}
	if err := s.requireInteractionAccess(ctx, req.EntityType, req.EntityID, plugincaps.ActionEdit); err != nil {
		return nil, err
	}
	metadata := req.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}
	// The note is the signed-in user's: a client cannot attribute it to
	// someone else.
	performedBy := strings.TrimSpace(tenant.FromContext(ctx).UserID)
	if performedBy == "" {
		performedBy = strings.TrimSpace(req.PerformedBy)
	} else if name := s.userDisplayName(ctx, performedBy); name != "" {
		req.PerformedByName = name
	} else if performedBy != strings.TrimSpace(req.PerformedBy) {
		req.PerformedByName = ""
	}
	var followUpAt any
	if req.FollowUpAt != nil && strings.TrimSpace(*req.FollowUpAt) != "" {
		raw := strings.TrimSpace(*req.FollowUpAt)
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			if parsed, err = time.Parse(time.DateOnly, raw); err != nil {
				return nil, apperr.Validation("follow_up_at must be a date (YYYY-MM-DD) or a date and time")
			}
		}
		followUpAt = parsed
	}
	data := map[string]any{
		"entity_type":          req.EntityType,
		"entity_id":            req.EntityID,
		"channel":              req.Channel,
		"direction":            req.Direction,
		"subject":              req.Subject,
		"body":                 req.Body,
		"outcome":              req.Outcome,
		"follow_up_at":         followUpAt,
		"performed_by":         performedBy,
		"performed_by_name":    req.PerformedByName,
		"shared_with_customer": req.SharedWithCustomer,
		"metadata":             metadata,
	}

	result, err := s.interactions.Create(withInteractionDomainWrite(ctx), data)
	if err != nil {
		if customersDomainOnly(err) {
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "customers.log_interaction.create_failed", "customers.service.LogInteraction", "create", err)
	}

	i, err := conv.ToStructResult[types.CustomerInteraction](result)
	if err != nil {
		return nil, logging.LogAndReturn(ctx, "customers.log_interaction.mapper_failed", err)
	}
	return &types.InteractionResponse{Success: true, Interaction: &i}, nil
}

// ListInteractions returns a paginated list of interactions for an entity.
func (s *DefaultService) ListInteractions(
	ctx context.Context,
	req types.ListInteractionsRequest,
) (*types.ListInteractionsResponse, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListInteractions")
	defer span.End()
	if strings.TrimSpace(req.EntityType) == "" || strings.TrimSpace(req.EntityID) == "" {
		return nil, apperr.Validation("entity_type and entity_id are required")
	}
	if err := s.requireInteractionAccess(ctx, req.EntityType, req.EntityID, plugincaps.ActionView); err != nil {
		return nil, err
	}
	filters := map[string]any{
		"entity_type":   req.EntityType,
		"entity_id":     req.EntityID,
		"include_total": true,
	}
	res := pagination.ResolveWithMax(req.Page, req.Size, 200)
	items, total, err := s.interactions.ListTyped(ctx, filters, res.Size, res.Offset)
	if err != nil {
		if customersDomainOnly(err) {
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "customers.list_interactions_failed", "customers.service.ListInteractions", "list", err)
	}
	return &types.ListInteractionsResponse{
		Success:      true,
		Interactions: items,
		Total:        total,
	}, nil
}

func (s *DefaultService) Interactions() crud.Service {
	return s.interactions
}

func (s *DefaultService) Segments() crud.Service {
	return s.segments
}

func (s *DefaultService) Groups() crud.Service {
	return s.groups
}

func (s *DefaultService) Campaigns() crud.Service {
	return s.campaigns
}

func (s *DefaultService) Enquiries() crud.Service {
	return s.enquiries
}

func (s *DefaultService) Transactions() crud.Service {
	return s.transactions
}
