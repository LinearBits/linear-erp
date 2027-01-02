package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/domain/events"
	"github.com/LinearBits/linear-erp/internal/modules/catalog/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

func catalogDomainOnly(err error) bool {
	return apperr.IsClientStatus(err)
}

// DefaultService is the production implementation of the catalog [Service].
type DefaultService struct {
	*crud.CompositeService
	deps             pluginkit.ServiceDeps
	products         *crud.BaseService[types.Product]
	variants         *crud.BaseService[types.ProductVariant]
	categories       *crud.BaseService[types.Category]
	brands           *crud.BaseService[brandRecord]
	units            *crud.BaseService[unitRecord]
	attributes       *crud.BaseService[attributeRecord]
	priceHistories   *crud.BaseService[priceHistory]
	repo             plugincaps.CRUDPort
	inventoryLookup  plugincaps.InventoryLookupPort
	openingStock     plugincaps.OpeningStockPort
	purchasingLookup plugincaps.PurchasingLookupPort
	salesLookup      plugincaps.SalesLookupPort
	authz            plugincaps.AuthorizationPort
	companyAccess    pluginkit.CompanyAccessChecker
	scanCodes        scanCodeLookup
	publish          eventPublisher
}

// eventPublisher enqueues a product's own events in the write's transaction.
type eventPublisher interface {
	PublishEventTx(ctx context.Context, eventType events.Type, tenantID, companyID, entityID string, payload map[string]any) error
}

// NewService constructs a catalog [DefaultService].
func NewService(deps pluginkit.ServiceDeps) Service {
	// The hooks below close over svc, which is assigned once constructed.
	var svc *DefaultService
	prodCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:   "Product",
		Module:       "catalog",
		EventCreated: events.ProductCreated,
		EventUpdated: events.ProductUpdated,
		Validators:   crud.RequireFields("name"),
		SearchFields: []string{"name", "sku", "barcode", "description", "model_number", "scale_number"},
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			applyProductTypeDefaults(data)
			if err := productOnCreate(ctx, data); err != nil {
				return err
			}
			if err := svc.defaultProductSKU(ctx, data); err != nil {
				return err
			}
			if err := svc.defaultProductBarcode(ctx, data); err != nil {
				return err
			}
			if err := svc.guardNegativeStock(ctx, data); err != nil {
				return err
			}
			if err := svc.requireUniqueSKU(ctx, "Product", "", data); err != nil {
				return err
			}
			if err := svc.rejectDuplicateFields(ctx, "Product", conv.AsString(data["id"]), data, productUniqueFields); err != nil {
				return err
			}
			return svc.requireUniqueBarcodes(ctx, "Product", conv.AsString(data["id"]), conv.AsString(data["company_id"]), data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			if err := svc.productOnUpdate(ctx, id, data); err != nil {
				return err
			}
			return svc.rejectDuplicateFields(ctx, "Product", id, data, productUniqueFields)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			if err := svc.refuseWhileStocked(ctx, "product_id", id, "product"); err != nil {
				return err
			}
			if err := svc.refuseWhileUsed(ctx, "product_id", id, "product"); err != nil {
				return err
			}
			if err := svc.refuseWhilePart(ctx, "component_product_id", id, "product"); err != nil {
				return err
			}
			return svc.deleteProductVariants(ctx, id)
		},
		AfterLifecycle: func(ctx context.Context, id, action string, row map[string]any) error {
			switch action {
			case crud.LifecycleArchive:
				if err := svc.refuseWhilePart(ctx, "component_product_id", id, "product"); err != nil {
					return err
				}
				return svc.refuseWhileStocked(ctx, "product_id", id, "product")
			case crud.LifecycleRestore:
				if err := svc.rejectDuplicateFields(ctx, "Product", id, row, productUniqueFields); err != nil {
					return err
				}
				if err := svc.requireUniqueSKU(ctx, "Product", id, row); err != nil {
					return err
				}
				return svc.requireUniqueBarcodes(ctx, "Product", id, conv.AsString(row["company_id"]), row)
			default:
				return nil
			}
		},
		EnableRevision: true,
		GetRevisionMetadata: func(data map[string]any) map[string]any {
			return map[string]any{
				"product_id": crud.Stringify(data["id"]),
			}
		},
	}, deps)

	variantCS := crud.NewCompositeServiceFromDeps(crud.EntityConfig{
		EntityName:   "ProductVariant",
		Module:       "catalog",
		Validators:   crud.RequireFields("product_id", "sku"),
		SearchFields: []string{"name", "sku", "barcode", "scale_number"},
		NormalizeCreate: func(ctx context.Context, data map[string]any) error {
			return svc.variantDefaultsFromProduct(ctx, data)
		},
		BeforeCreate: func(ctx context.Context, data map[string]any) error {
			if err := rejectVariantInventoryWrite(data); err != nil {
				return err
			}
			if err := rejectNegativePrices(data, variantPriceFields); err != nil {
				return err
			}
			if err := rejectInvalidTaxRate(data); err != nil {
				return err
			}
			if err := rejectNegativePrices(data, reorderFields); err != nil {
				return err
			}
			if err := guardPacks(data); err != nil {
				return err
			}
			if err := svc.guardVariantTracking(ctx, nil, data); err != nil {
				return err
			}
			defaultVariantActive(data)
			if err := svc.guardNegativeStock(ctx, data); err != nil {
				return err
			}
			if err := svc.refuseVariantOverProductStock(ctx, conv.AsString(data["product_id"])); err != nil {
				return err
			}
			if err := svc.requireUniqueSKU(ctx, "ProductVariant", "", data); err != nil {
				return err
			}
			return svc.requireUniqueBarcodes(ctx, "ProductVariant", conv.AsString(data["id"]), conv.AsString(data["company_id"]), data)
		},
		NormalizeUpdate: func(ctx context.Context, id string, data map[string]any) error {
			return svc.variantOnUpdate(ctx, id, data)
		},
		BeforeDelete: func(ctx context.Context, id string) error {
			if err := svc.refuseWhileStocked(ctx, "product_variant_id", id, "variant"); err != nil {
				return err
			}
			if err := svc.refuseWhilePart(ctx, "component_variant_id", id, "variant"); err != nil {
				return err
			}
			return svc.refuseWhileUsed(ctx, "product_variant_id", id, "variant")
		},
		AfterLifecycle: func(ctx context.Context, id, action string, _ map[string]any) error {
			if action != crud.LifecycleArchive {
				return nil
			}
			if err := svc.refuseWhilePart(ctx, "component_variant_id", id, "variant"); err != nil {
				return err
			}
			return svc.refuseWhileStocked(ctx, "product_variant_id", id, "variant")
		},
		EnableRevision: true,
		GetRevisionMetadata: func(data map[string]any) map[string]any {
			return map[string]any{
				"product_id": crud.Stringify(data["product_id"]),
			}
		},
	}, deps)

	categoryCfg := crud.EntityConfigFor("Category", "catalog")
	categoryCfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		return svc.normalizeCategoryCreate(ctx, data)
	}
	categoryCfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		return svc.normalizeCategoryUpdate(ctx, id, data)
	}
	categoryCfg.BeforeDelete = func(ctx context.Context, id string) error {
		return svc.refuseCategoryInUse(ctx, id)
	}
	brandCfg := crud.EntityConfigFor("Brand", "catalog")
	brandCfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizeBrandCreate(ctx, data); err != nil {
			return err
		}
		return svc.rejectDuplicateFields(ctx, "Brand", conv.AsString(data["id"]), data, brandUniqueFields)
	}
	brandCfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := normalizeBrandUpdate(ctx, id, data); err != nil {
			return err
		}
		return svc.rejectDuplicateFields(ctx, "Brand", id, data, brandUniqueFields)
	}
	brandCfg.AfterLifecycle = func(ctx context.Context, id, action string, row map[string]any) error {
		if action != crud.LifecycleRestore {
			return nil
		}
		return svc.rejectDuplicateFields(ctx, "Brand", id, row, brandUniqueFields)
	}
	unitCfg := crud.EntityConfigFor("UnitOfMeasure", "catalog")
	unitCfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		return svc.normalizeUnitCreate(ctx, data)
	}
	unitCfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		return svc.normalizeUnitUpdate(ctx, id, data)
	}
	unitCfg.AfterLifecycle = func(ctx context.Context, id, action string, row map[string]any) error {
		if action != crud.LifecycleRestore {
			return nil
		}
		return svc.rejectDuplicateFields(ctx, "UnitOfMeasure", id, row, unitUniqueFields)
	}
	attributeCfg := crud.EntityConfigFor("ProductAttribute", "catalog")
	attributeCfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizeAttributeCreate(ctx, data); err != nil {
			return err
		}
		return svc.rejectDuplicateFields(ctx, "ProductAttribute", conv.AsString(data["id"]), data, attributeUniqueFields)
	}
	attributeCfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := normalizeAttributeUpdate(ctx, id, data); err != nil {
			return err
		}
		if err := svc.refuseAttributeRenameInUse(ctx, id, data); err != nil {
			return err
		}
		return svc.rejectDuplicateFields(ctx, "ProductAttribute", id, data, attributeUniqueFields)
	}
	attributeCfg.BeforeDelete = func(ctx context.Context, id string) error {
		return svc.refuseAttributeInUse(ctx, id)
	}
	historyCfg := crud.EntityConfigFor("PriceHistory", "catalog")
	historyCfg.NoArchivable = true
	historyCfg.NoVoidable = true
	historyCfg.NormalizeCreate = rejectPriceHistoryCreate
	historyCfg.NormalizeUpdate = rejectPriceHistoryUpdate
	historyCfg.BeforeDelete = rejectPriceHistoryDelete

	svc = &DefaultService{
		CompositeService: prodCS,
		deps:             deps,
		products:         crud.NewBaseService[types.Product](prodCS),
		variants:         crud.NewBaseService[types.ProductVariant](variantCS),
		categories:       crud.NewBaseServiceFromDeps[types.Category](categoryCfg, deps),
		brands:           crud.NewBaseServiceFromDeps[brandRecord](brandCfg, deps),
		units:            crud.NewBaseServiceFromDeps[unitRecord](unitCfg, deps),
		attributes:       crud.NewBaseServiceFromDeps[attributeRecord](attributeCfg, deps),
		priceHistories:   crud.NewBaseServiceFromDeps[priceHistory](historyCfg, deps),
		repo:             deps.CRUD,
		inventoryLookup:  pluginkit.InventoryLookupFromRegistry(deps.Registry),
		openingStock:     pluginkit.OpeningStockFromRegistry(deps.Registry),
		purchasingLookup: pluginkit.PurchasingLookupFromRegistry(deps.Registry),
		salesLookup:      pluginkit.SalesLookupFromRegistry(deps.Registry),
		authz:            pluginkit.AuthorizationFromRegistry(deps.Registry),
		companyAccess:    deps.CompanyAccess,
		scanCodes:        postgresScanCodes{pool: deps.ReadPool},
		publish:          prodCS,
	}

	return svc
}

// --- Typed interface ---

func (s *DefaultService) ListProducts(
	ctx context.Context,
	filters types.ListProductsFilters,
) ([]types.Product, int64, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.ListProducts")
	defer span.End()
	queryFilters := pagination.IncludeTotal(map[string]any{})
	if categoryID := strings.TrimSpace(filters.CategoryID); categoryID != "" {
		queryFilters["category_id"] = categoryID
	}
	if filters.IsActive != nil {
		queryFilters["is_active"] = *filters.IsActive
	}

	res := pagination.Resolve(filters.Page, filters.Size)
	return s.products.ListTyped(ctx, queryFilters, res.Size, res.Offset)
}

func (s *DefaultService) GetProduct(ctx context.Context, id string) (*types.Product, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.DefaultService.GetProduct")
	defer span.End()
	res, err := s.products.GetTyped(ctx, id)
	if err != nil {
		if catalogDomainOnly(err) {
			return nil, err
		}
		return nil, logging.LogInfraErrorAndReturn(ctx, "catalog.get_product.failed", "catalog.service.GetProduct", "get", err)
	}
	return &res, nil
}

// requireCompanyAccess rejects moving catalog rows into a company the caller
// cannot act in (the X-Company-ID membership rule). The repository only checks
// that the company belongs to the tenant.
func (s *DefaultService) requireCompanyAccess(ctx context.Context, companyID string) error {
	scope := tenant.FromContext(ctx)
	companyID = strings.TrimSpace(companyID)
	if companyID == strings.TrimSpace(scope.CompanyID) || scope.IsPlatformSuperUser() {
		return nil
	}
	allowed, err := s.companyAccess.CheckUserCompanyAccess(ctx, scope.UserID, companyID, scope.TenantID)
	if err != nil {
		return apperr.Internal("check company access", err)
	}
	if !allowed {
		return tenant.CompanyAccessDeniedError()
	}
	return nil
}

func (s *DefaultService) Repo() plugincaps.CRUDPort {
	return s.repo
}

func (s *DefaultService) Variants() crud.Service {
	return s.variants
}

func (s *DefaultService) Categories() crud.Service {
	return s.categories
}

func (s *DefaultService) Brands() crud.Service {
	return s.brands
}

func (s *DefaultService) UnitOfMeasures() crud.Service {
	return s.units
}

func (s *DefaultService) ProductAttributes() crud.Service {
	return s.attributes
}

func (s *DefaultService) PriceHistories() crud.Service {
	return s.priceHistories
}
