package service

import (
	"context"
	"strings"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/entityplugin"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// NewPackageService constructs the validated CRUD service for Package.
func NewPackageService(deps pluginkit.ServiceDeps) *crud.CompositeService {
	cfg := crud.EntityConfigFor("Package", "catalog")
	var svc *crud.CompositeService
	cfg.NormalizeCreate = func(ctx context.Context, data map[string]any) error {
		if err := normalizePackage(data, true); err != nil {
			return err
		}
		return rejectDuplicatePackageName(ctx, svc, "", data)
	}
	cfg.NormalizeUpdate = func(ctx context.Context, id string, data map[string]any) error {
		if err := normalizePackage(data, false); err != nil {
			return err
		}
		return rejectDuplicatePackageName(ctx, svc, id, data)
	}
	cfg.AfterLifecycle = func(ctx context.Context, id, action string, row map[string]any) error {
		if action != crud.LifecycleRestore {
			return nil
		}
		return rejectDuplicatePackageName(ctx, svc, id, row)
	}
	svc = crud.NewCompositeServiceFromDeps(cfg, deps)
	return svc
}

// rejectDuplicatePackageName refuses a name another live package of the
// company already uses (trimmed, case-insensitive), as brands and units do:
// the package picker lists packages by name, so two alike cannot be told apart.
func rejectDuplicatePackageName(ctx context.Context, svc *crud.CompositeService, id string, data map[string]any) error {
	name := strings.TrimSpace(conv.AsString(data["name"]))
	if svc == nil || name == "" {
		return nil
	}
	filters := map[string]any{"name": map[string]any{"$ieq": name}}
	companyID := strings.TrimSpace(conv.AsString(data["company_id"]))
	if companyID == "" {
		companyID = tenant.FromContext(ctx).CompanyID
	}
	if companyID != "" {
		filters["company_id"] = companyID
	}
	rows, err := svc.Repo().ListData(ctx, "Package", filters, 50, 0)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if id != "" && conv.AsString(row["id"]) == id {
			continue
		}
		if row["archived"] == true {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(conv.AsString(row["name"])), name) {
			return apperr.Conflict("a package with this name already exists").WithDetails(map[string]any{"field": "name"})
		}
	}
	return nil
}

func normalizePackage(data map[string]any, create bool) error {
	// packages has a status column that is always empty. A client that sends
	// the stored record back includes it: an empty one is dropped.
	if !entityplugin.IsBlank(data["status"]) {
		return apperr.Validation("a package is active through is_active and does not store status")
	}
	delete(data, "status")
	if err := normalizePackageName(data, create); err != nil {
		return err
	}
	if err := normalizePackageUnits(data, create); err != nil {
		return err
	}
	return normalizePackageActive(data, create)
}

func normalizePackageName(data map[string]any, create bool) error {
	raw, ok := data["name"]
	if !ok {
		if create {
			return apperr.Validation("a package needs a name")
		}
		return nil
	}
	name := strings.TrimSpace(conv.AsString(raw))
	if name == "" {
		return apperr.Validation("a package needs a name")
	}
	data["name"] = name
	return nil
}

func normalizePackageUnits(data map[string]any, create bool) error {
	raw, ok := data["units_per_package"]
	if !ok {
		if create {
			return apperr.Validation("a package needs a whole number of units")
		}
		return nil
	}
	units, ok := conv.AsWholeInt(raw)
	if !ok || units <= 0 {
		return apperr.Validation("a package needs a whole number of units greater than zero")
	}
	data["units_per_package"] = units
	return nil
}

func normalizePackageActive(data map[string]any, create bool) error {
	raw, ok := data["is_active"]
	if !ok {
		if create {
			data["is_active"] = true
		}
		return nil
	}
	active, ok := raw.(bool)
	if !ok {
		return apperr.Validation("is_active must be true or false")
	}
	data["is_active"] = active
	return nil
}
