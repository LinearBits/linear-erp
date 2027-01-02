package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/validate"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/observability"
	"github.com/LinearBits/linear-erp/internal/platform/pagination"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// AcquireAssetRequest capitalises a draft fixed asset (acquireAsset).
type AcquireAssetRequest struct {
	ID string `json:"id"`
	// PaymentMethod is "bank" (paid now), the default. An asset bought on credit
	// is bought by its supplier's bill, which books what is owed to whom.
	PaymentMethod string `json:"payment_method,omitempty"`
}

// DisposeAssetRequest takes an active fixed asset off the books (disposeAsset).
type DisposeAssetRequest struct {
	ID string `json:"id"`
	// Proceeds is the cash received for the asset, into the bank (0 when
	// scrapped).
	Proceeds float64 `json:"proceeds"`
	Reason   string  `json:"reason,omitempty"`
	// DisposalDate (YYYY-MM-DD) dates the disposal; blank is today.
	DisposalDate string `json:"disposal_date,omitempty"`
}

// lockAsset locks the fixed asset row for the rest of the transaction.
func (s *Service) lockAsset(txCtx context.Context, scope tenant.ResolvedScope, id string) (map[string]any, error) {
	rows, _, err := s.crud.ListForUpdate(txCtx, "FixedAsset", map[string]any{
		"id": id, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		return nil, fmt.Errorf("lock fixed asset: %w", err)
	}
	if len(rows) == 0 {
		return nil, apperr.NotFound("FixedAsset", id)
	}
	return rows[0], nil
}

func (s *Service) begin(ctx context.Context, id string) (context.Context, tenant.ResolvedScope, error) {
	if strings.TrimSpace(id) == "" {
		return ctx, tenant.ResolvedScope{}, apperr.Validation("fixed asset id is required")
	}
	resolved, err := tenant.ResolveScope(ctx, "", "")
	return ctx, resolved, err
}

func (s *Service) post(txCtx context.Context, req plugincaps.JournalEntryRequest) (string, error) {
	res, err := s.finance.PostJournalEntry(txCtx, req)
	if err != nil {
		return "", err
	}
	if !res.Posted {
		return "", apperr.Validation("the asset journal was not posted: " + strings.Join(res.ValidationErrors, "; "))
	}
	return res.EntryID, nil
}

// AcquireAsset capitalises a draft (or pending) fixed asset at its purchase
// cost, in one transaction with the asset row locked: Dr fixed assets / Cr
// bank, dated the purchase date; the asset becomes active with a book value
// equal to its cost.
func (s *Service) AcquireAsset(ctx context.Context, req AcquireAssetRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.AcquireAsset")
	defer span.End()
	ctx, resolved, err := s.begin(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	switch strings.ToLower(strings.TrimSpace(req.PaymentMethod)) {
	case "", "bank":
	case "credit":
		return nil, apperr.Validation("a fixed asset bought on credit is entered as its supplier's bill: book the bill line to this asset, and the bill puts it in use and owes the supplier")
	default:
		return nil, apperr.Validation(`payment_method must be "bank"`)
	}
	var out map[string]any
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		asset, err := s.lockAsset(txCtx, resolved, req.ID)
		if err != nil {
			return err
		}
		switch strings.ToLower(conv.AsString(asset["status"])) {
		case "draft", "pending":
		case "active":
			out = asset
			return nil
		default:
			return apperr.Validation("a fixed asset can only be acquired from draft or pending")
		}
		decimals, err := s.ledgerDecimals(txCtx, resolved.CompanyID)
		if err != nil {
			return err
		}
		cost := money.Round(conv.ToFloat64(asset["purchase_cost"]), decimals)
		if !(cost > 0) {
			return apperr.Validation("the fixed asset needs a purchase cost before it is acquired")
		}
		date := s.companyToday(txCtx, resolved.CompanyID)
		if d, err := conv.ParseDate(conv.AsString(asset["purchase_date"])); err == nil && !d.IsZero() {
			date = d
		}
		name := conv.AsString(asset["name"])
		journalID, err := s.post(txCtx, plugincaps.JournalEntryRequest{
			CompanyID:       resolved.CompanyID,
			Date:            date,
			Description:     "Acquisition of fixed asset " + name,
			DedupeKey:       "fixed-asset-acquire:" + req.ID,
			ReferenceType:   "fixed_asset",
			ReferenceID:     req.ID,
			ReferenceNumber: conv.AsString(asset["asset_code"]),
			JournalType:     "fixed_asset",
			CostSource:      plugincaps.CostSource{CostCenterID: conv.AsString(asset["cost_center_id"])},
			Lines: []plugincaps.JournalLine{
				{AccountID: "fixed_asset", Debit: cost, Description: "Fixed asset " + name},
				{AccountID: "bank", Credit: cost, Description: "Paid for fixed asset " + name},
			},
		})
		if err != nil {
			return err
		}
		out, err = s.crud.Update(txCtx, "FixedAsset", req.ID, map[string]any{
			"status": "active", "acquired_at": time.Now().UTC(), "current_value": cost,
		})
		if err != nil {
			return fmt.Errorf("activate fixed asset: %w", err)
		}
		if err := crud.PublishStatusChange(txCtx, "FixedAsset", req.ID, asset, out); err != nil {
			return err
		}
		out["journal_id"] = journalID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// DisposeAsset takes an active fixed asset off the books in one transaction
// with the row locked. Its depreciation schedule is first brought up to the
// disposal date (the months still due, then the disposal month pro rata) and
// closed. Then its cost leaves fixed assets, the depreciation posted for it
// leaves accumulated depreciation, proceeds go to the bank, and the
// difference between proceeds and book value (cost less depreciation) is a
// gain or loss on disposal. The asset becomes disposed with no book value.
func (s *Service) DisposeAsset(ctx context.Context, req DisposeAssetRequest) (map[string]any, error) {
	ctx, span := observability.StartServiceSpan(ctx, "service.Service.DisposeAsset")
	defer span.End()
	ctx, resolved, err := s.begin(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	if req.Proceeds < 0 || math.IsNaN(req.Proceeds) || math.IsInf(req.Proceeds, 0) {
		return nil, apperr.Validation("proceeds cannot be negative")
	}
	decimals, err := s.ledgerDecimals(ctx, resolved.CompanyID)
	if err != nil {
		return nil, err
	}
	proceeds := money.Round(req.Proceeds, decimals)
	if !validate.NumericFitsScale(proceeds, 10, 4) {
		return nil, apperr.Validation("proceeds exceed the supported range or precision")
	}
	today := s.companyToday(ctx, resolved.CompanyID)
	date := today
	if raw := strings.TrimSpace(req.DisposalDate); raw != "" {
		d, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, apperr.Validation("disposal_date must be a YYYY-MM-DD date")
		}
		if d.After(today) {
			return nil, apperr.Validation("disposal_date cannot be in the future")
		}
		date = d
	}
	var out map[string]any
	err = s.txMgr.WithTx(ctx, func(txCtx context.Context, _ db.Tx) error {
		asset, err := s.lockAsset(txCtx, resolved, req.ID)
		if err != nil {
			return err
		}
		switch strings.ToLower(conv.AsString(asset["status"])) {
		case "active":
		case "disposed":
			out = asset
			return nil
		default:
			return apperr.Validation("only active fixed assets can be disposed")
		}
		if d, err := conv.ParseDate(conv.AsString(asset["purchase_date"])); err == nil && date.Before(d.UTC().Truncate(24*time.Hour)) {
			return apperr.Validation("the disposal date is before the asset was purchased")
		}
		// Months depreciated after the disposal would stay on the books as
		// expense of an asset no longer held, and shrink the loss by as much.
		last, err := s.lastDepreciatedPeriod(txCtx, resolved, req.ID)
		if err != nil {
			return err
		}
		if last > date.Format("2006-01") {
			return apperr.Validation("depreciation is already posted through " + last + ": the disposal date cannot be in an earlier month")
		}
		if err := s.depreciateForDisposal(txCtx, resolved, asset, date, decimals); err != nil {
			return err
		}
		cost := money.Round(conv.ToFloat64(asset["purchase_cost"]), decimals)
		accumulated, err := s.postedDepreciation(txCtx, resolved, req.ID, decimals)
		if err != nil {
			return err
		}
		name := conv.AsString(asset["name"])
		lines, gain := disposalLines(name, cost, accumulated, proceeds, decimals)
		journalID, err := s.post(txCtx, plugincaps.JournalEntryRequest{
			CompanyID:       resolved.CompanyID,
			Date:            date,
			Description:     "Disposal of fixed asset " + name,
			DedupeKey:       "fixed-asset-dispose:" + req.ID,
			ReferenceType:   "fixed_asset",
			ReferenceID:     req.ID,
			ReferenceNumber: conv.AsString(asset["asset_code"]),
			JournalType:     "fixed_asset",
			CostSource:      plugincaps.CostSource{CostCenterID: conv.AsString(asset["cost_center_id"])},
			Lines:           lines,
		})
		if err != nil {
			return err
		}
		patch := map[string]any{
			"status": "disposed", "disposed_at": date, "current_value": 0, "disposal_proceeds": proceeds,
		}
		if reason := strings.TrimSpace(req.Reason); reason != "" {
			patch["dispose_reason"] = reason
		}
		out, err = s.crud.Update(txCtx, "FixedAsset", req.ID, patch)
		if err != nil {
			return fmt.Errorf("dispose fixed asset: %w", err)
		}
		if err := crud.PublishStatusChange(txCtx, "FixedAsset", req.ID, asset, out); err != nil {
			return err
		}
		out["journal_id"] = journalID
		out["gain_loss"] = gain
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// disposalLines is the disposal journal: Dr accumulated depreciation, Dr bank
// (proceeds), Cr fixed assets (cost), and the gain (Cr) or loss (Dr) on
// disposal. gain is proceeds less book value.
func disposalLines(name string, cost, accumulated, proceeds float64, decimals int) ([]plugincaps.JournalLine, float64) {
	gain := money.Round(proceeds-(cost-accumulated), decimals)
	var lines []plugincaps.JournalLine
	if accumulated > 0 {
		lines = append(lines, plugincaps.JournalLine{AccountID: "accumulated_depreciation", Debit: accumulated, Description: "Depreciation of disposed asset " + name})
	}
	if proceeds > 0 {
		lines = append(lines, plugincaps.JournalLine{AccountID: "bank", Debit: proceeds, Description: "Proceeds from disposal of " + name})
	}
	if cost > 0 {
		lines = append(lines, plugincaps.JournalLine{AccountID: "fixed_asset", Credit: cost, Description: "Disposed fixed asset " + name})
	}
	switch {
	case gain > 0:
		lines = append(lines, plugincaps.JournalLine{AccountID: "asset_disposal_gain_loss", Credit: gain, Description: "Gain on disposal of " + name})
	case gain < 0:
		lines = append(lines, plugincaps.JournalLine{AccountID: "asset_disposal_gain_loss", Debit: -gain, Description: "Loss on disposal of " + name})
	}
	return lines, gain
}

// postedDepreciation sums the depreciation posted for the asset.
func (s *Service) postedDepreciation(txCtx context.Context, scope tenant.ResolvedScope, assetID string, decimals int) (float64, error) {
	entries, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.crud.List(txCtx, "DepreciationEntry", map[string]any{
			"asset_id": assetID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, limit, offset)
		return page, listErr
	})
	if err != nil {
		return 0, fmt.Errorf("list depreciation entries: %w", err)
	}
	var total float64
	for _, e := range entries {
		amount, err := postedDepreciationAmount(e)
		if err != nil {
			return 0, err
		}
		total += amount
	}
	return money.Round(total, decimals), nil
}

// lastDepreciatedPeriod is the latest month ("YYYY-MM") with depreciation
// posted for the asset, "" when none is.
func (s *Service) lastDepreciatedPeriod(txCtx context.Context, scope tenant.ResolvedScope, assetID string) (string, error) {
	entries, err := pagination.ScanCapped(0, func(limit, offset int32) ([]map[string]any, error) {
		page, _, listErr := s.crud.List(txCtx, "DepreciationEntry", map[string]any{
			"asset_id": assetID, "tenant_id": scope.TenantID, "company_id": scope.CompanyID, "__skip_total": true,
		}, limit, offset)
		return page, listErr
	})
	if err != nil {
		return "", fmt.Errorf("list depreciation entries: %w", err)
	}
	var last string
	for _, e := range entries {
		if !strings.EqualFold(conv.AsString(e["status"]), "posted") {
			continue
		}
		period := conv.AsString(e["period_label"])
		if period == "" {
			if day := conv.AsString(e["entry_date"]); len(day) >= 7 {
				period = day[:7]
			}
		}
		if period > last {
			last = period
		}
	}
	return last, nil
}
