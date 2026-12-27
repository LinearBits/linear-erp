package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// A bill line that buys a fixed asset puts it on the register when the bill is
// issued, in use at what the ledger booked for it: a draft asset the line
// names, or a new one. The bill is the asset's acquisition, so its cost, the
// input tax and what is owed to the supplier are booked once.

// lockedAssets are the company's fixed assets matching filters, locked.
func (s *DefaultService) lockedAssets(ctx context.Context, resolved tenant.ResolvedScope, filters map[string]any) ([]map[string]any, error) {
	filters["tenant_id"], filters["company_id"], filters["__skip_total"] = resolved.TenantID, resolved.CompanyID, true
	rows, _, err := s.Repo().ListForUpdate(ctx, "FixedAsset", filters, 500, 0)
	if err != nil {
		return nil, fmt.Errorf("lock fixed assets: %w", err)
	}
	return rows, nil
}

// draftAsset is the draft fixed asset a bill line buys.
func (s *DefaultService) draftAsset(ctx context.Context, resolved tenant.ResolvedScope, id string, lock bool) (map[string]any, error) {
	var asset map[string]any
	if lock {
		rows, err := s.lockedAssets(ctx, resolved, map[string]any{"id": id})
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			asset = rows[0]
		}
	} else {
		var err error
		if asset, err = hookRow(s.Repo().Get(ctx, "FixedAsset", id)); err != nil {
			return nil, fmt.Errorf("load fixed asset: %w", err)
		}
	}
	if asset == nil || !rowInScope(asset, resolved.TenantID, resolved.CompanyID) || crud.ToBool(asset["archived"]) {
		return nil, apperr.NotFound("FixedAsset", id)
	}
	switch lowerStatus(asset["status"]) {
	case "", "draft", "pending":
		return asset, nil
	}
	return nil, apperr.Validation(fmt.Sprintf("fixed asset %s is already in use; choose a draft asset or a new one", crud.Stringify(asset["name"])))
}

// putBillAssetsInUse puts the fixed assets an issued bill buys on the
// register, in its posting transaction.
func (s *DefaultService) putBillAssetsInUse(ctx context.Context, resolved tenant.ResolvedScope, billID, billNumber, costCenterID string, bought time.Time, assets []codedAmount) error {
	for _, a := range assets {
		patch := map[string]any{
			"status": "active", "acquired_at": time.Now().UTC(), "purchase_date": bought,
			"purchase_cost": a.Amount, "current_value": a.Amount,
			"source_invoice_id": billID, "source_invoice_line": a.Asset.Index,
		}
		// The asset's depreciation goes to the cost center that bought it.
		if center := firstNonEmptyString(a.CostCenterID, costCenterID); center != "" {
			patch["cost_center_id"] = center
		}
		if a.Asset.AssetID != "" {
			draft, err := s.draftAsset(ctx, resolved, a.Asset.AssetID, true)
			if err != nil {
				return err
			}
			inUse, err := s.Repo().Update(ctx, "FixedAsset", a.Asset.AssetID, patch)
			if err != nil {
				return fmt.Errorf("put fixed asset in use: %w", err)
			}
			if err := crud.PublishStatusChange(ctx, "FixedAsset", a.Asset.AssetID, draft, inUse); err != nil {
				return err
			}
			continue
		}
		id, category := uuid.New().String(), firstNonEmptyString(a.Asset.AssetCategory, "equipment")
		method, months, err := s.assetTerms(ctx, resolved, category)
		if err != nil {
			return err
		}
		patch["id"] = id
		patch["tenant_id"], patch["company_id"] = resolved.TenantID, resolved.CompanyID
		patch["asset_code"] = fmt.Sprintf("%s-%d", billNumber, a.Asset.Index+1)
		patch["name"] = a.Asset.Name
		patch["category"], patch["depreciation_method"], patch["useful_life_months"] = category, method, months
		created, err := s.Repo().Create(ctx, "FixedAsset", patch)
		if err != nil {
			return fmt.Errorf("create fixed asset: %w", err)
		}
		if err := crud.PublishCreated(ctx, "FixedAsset", id, created); err != nil {
			return err
		}
	}
	return nil
}

// assetTerms are the depreciation method and life in months the company keeps
// for a type of asset: those of the asset category with that name or code
// ("Vehicles & Delivery Fleet" for vehicles, EQUIP for equipment), or five
// years straight line.
func (s *DefaultService) assetTerms(ctx context.Context, resolved tenant.ResolvedScope, assetType string) (string, int, error) {
	rows, _, err := s.Repo().List(ctx, "AssetCategory", map[string]any{
		"tenant_id": resolved.TenantID, "company_id": resolved.CompanyID, "status": "active", "__skip_total": true,
	}, 500, 0)
	if err != nil {
		return "", 0, fmt.Errorf("load asset categories: %w", err)
	}
	assetType = strings.ToLower(assetType)
	var terms map[string]any
	for _, row := range rows {
		if crud.ToBool(row["archived"]) {
			continue
		}
		name, code := strings.ToLower(conv.AsString(row["name"])), strings.ToLower(conv.AsString(row["category_code"]))
		if name == assetType || code == assetType {
			terms = row
			break
		}
		first, _, _ := strings.Cut(name, " ")
		if terms == nil && (first == assetType || len(code) > 2 && strings.HasPrefix(assetType, code)) {
			terms = row
		}
	}
	months, _ := conv.AsWholeInt64(terms["useful_life_months"])
	return cmp.Or(conv.AsString(terms["depreciation_method"]), "straight_line"), cmp.Or(max(int(months), 0), 60), nil
}

// untouchedAsset refuses to change what a bill booked for an asset that has
// since been depreciated or disposed of: those postings are based on its cost.
func untouchedAsset(asset map[string]any) error {
	name := crud.Stringify(asset["name"])
	if lowerStatus(asset["status"]) != "active" {
		return apperr.Validation(fmt.Sprintf("fixed asset %s was bought with this bill and has been disposed of, so the bill cannot be cancelled or credited", name))
	}
	if math.Abs(conv.ToFloat64(asset["purchase_cost"])-conv.ToFloat64(asset["current_value"])) > 0.00005 {
		return apperr.Validation(fmt.Sprintf("fixed asset %s was bought with this bill and has depreciation posted; dispose of the asset instead", name))
	}
	return nil
}

// withdrawBillAssets returns the fixed assets of a bill being cancelled to
// draft: the bill's reversal takes their cost off the books, and the bill that
// replaces it can buy the same asset.
func (s *DefaultService) withdrawBillAssets(ctx context.Context, resolved tenant.ResolvedScope, billID string) error {
	assets, err := s.lockedAssets(ctx, resolved, map[string]any{"source_invoice_id": billID})
	if err != nil {
		return err
	}
	for _, asset := range assets {
		if err := untouchedAsset(asset); err != nil {
			return err
		}
		id := crud.Stringify(asset["id"])
		withdrawn, err := s.Repo().Update(ctx, "FixedAsset", id, map[string]any{
			"status": "draft", "acquired_at": nil, "current_value": nil,
			"source_invoice_id": nil, "source_invoice_line": nil,
		})
		if err != nil {
			return fmt.Errorf("withdraw fixed asset of a cancelled bill: %w", err)
		}
		// The company's rules decided about cancelling the bill.
		if err := crud.PublishStatusChange(rulehooks.Settled(ctx), "FixedAsset", id, asset, withdrawn); err != nil {
			return err
		}
	}
	return nil
}
