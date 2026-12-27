package service

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/rulehooks"
)

const (
	// giftCardSaleProductID is the product_id the POS sends for an open-value
	// gift card line (it is not a catalog product).
	giftCardSaleProductID = "gift_card"
	// systemGiftCardSKU identifies the company's system "Gift Card" product the
	// open-value lines are recorded against (sale_items.product_id is a FK).
	systemGiftCardSKU = "SYS-GIFT-CARD"
	// maxGiftCardSaleValue bounds one open-value card.
	maxGiftCardSaleValue = 100000.0
)

// isGiftCardSaleItem reports a POS open-value gift card line.
func isGiftCardSaleItem(item types.ProcessSaleItem) bool {
	return item.IsGiftCard
}

// resolveGiftCardSaleLines points open-value gift card lines at the company's
// system gift card product (non-stock, tax exempt, product_type gift_card), so
// the sale records them like any line while the journal books their value as
// gift card liability and the card itself is issued in the sale transaction.
func (s *DefaultService) resolveGiftCardSaleLines(ctx context.Context, repo plugincaps.CRUDPort, p saleParams) (saleParams, error) {
	needSystem := false
	for _, item := range p.Items {
		if !isGiftCardSaleItem(item) {
			continue
		}
		if id := strings.TrimSpace(item.ProductID); id == "" || strings.EqualFold(id, giftCardSaleProductID) {
			needSystem = true
		}
	}
	if !needSystem {
		return p, nil
	}
	productID, err := s.systemGiftCardProductID(ctx, repo, p.TenantID, p.CompanyID)
	if err != nil {
		return p, err
	}
	items := append([]types.ProcessSaleItem(nil), p.Items...)
	for i := range items {
		if !isGiftCardSaleItem(items[i]) {
			continue
		}
		if id := strings.TrimSpace(items[i].ProductID); id == "" || strings.EqualFold(id, giftCardSaleProductID) {
			items[i].ProductID = productID
			items[i].VariantID = ""
		}
		items[i].IsGiftCard = true
	}
	p.Items = items
	return p, nil
}

// systemGiftCardProductID finds, or adds once per company, the system gift
// card product.
func (s *DefaultService) systemGiftCardProductID(ctx context.Context, repo plugincaps.CRUDPort, tenantID, companyID string) (string, error) {
	if strings.TrimSpace(companyID) == "" {
		return "", apperr.Validation("a gift card sale needs a company")
	}
	find := func() (string, error) {
		rows, _, err := repo.List(ctx, "Product", map[string]any{
			"tenant_id":    tenantID,
			"company_id":   companyID,
			"sku":          systemGiftCardSKU,
			"__skip_total": true,
		}, 1, 0)
		if err != nil {
			return "", err
		}
		if len(rows) > 0 {
			return crud.Stringify(rows[0]["id"]), nil
		}
		return "", nil
	}
	if id, err := find(); err != nil || id != "" {
		return id, err
	}
	if tx := db.TxFromContext(ctx); tx != nil {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('system-gift-card-product:' || $1::text || ':' || $2::text, 0))",
			tenantID, companyID); err != nil {
			return "", fmt.Errorf("lock gift card product: %w", err)
		}
		if id, err := find(); err != nil || id != "" {
			return id, err
		}
	}
	id := uuid.New().String()
	if _, err := createRecord(rulehooks.Settled(ctx), repo, "Product", map[string]any{
		"id":               id,
		"tenant_id":        tenantID,
		"company_id":       companyID,
		"name":             "Gift Card",
		"sku":              systemGiftCardSKU,
		"product_type":     "gift_card",
		"price":            0,
		"track_inventory":  false,
		"tax_category":     "exempt",
		"available_in_pos": false,
		"is_purchasable":   false,
		"is_sellable":      true,
		"is_active":        true,
		"description":      "Gift card value sold at the POS (system product)",
	}); err != nil {
		return "", fmt.Errorf("add system gift card product: %w", err)
	}
	return id, nil
}

// giftCardLineUnit is the unit price of an open-value gift card line: the
// amount the customer loads (the system product has no catalog price).
func giftCardLineUnit(p saleParams, item types.ProcessSaleItem) (float64, error) {
	unit := saleRound(p, item.UnitPrice.InexactFloat64())
	if unit <= 0 || math.IsNaN(unit) {
		return 0, apperr.Validation("a gift card line needs a positive amount")
	}
	if unit > maxGiftCardSaleValue {
		return 0, apperr.Validation(fmt.Sprintf("a gift card cannot be loaded with more than %.2f", maxGiftCardSaleValue))
	}
	if item.Quantity != 1 {
		return 0, apperr.Validation("sell one gift card per line (quantity 1)")
	}
	return unit, nil
}

// issueSaleGiftCards issues (or tops up) the card of every gift card line in
// the sale transaction, loaded with the line's net value — what the journal
// books to gift card liability. Idempotent per line: a resumed sale re-uses
// the cards already issued.
func (s *DefaultService) issueSaleGiftCards(ctx context.Context, p saleParams) ([]types.SaleGiftCard, error) {
	var out []types.SaleGiftCard
	for idx, item := range p.Items {
		if item.Quantity <= 0 || !isGiftCardProduct(p.ProductByID[item.ProductID]) {
			continue
		}
		// The till hides gift cards when the company turned them off; a
		// crafted request must not sell or load one either.
		if !features.CompanyFlagEnabled(ctx, giftCardsFeatureFlag) {
			return nil, apperr.Validation("This shop does not sell gift cards.").
				WithDetails(map[string]any{"reason": "gift_cards_off"})
		}
		value := item.LineTotal.InexactFloat64()
		if value <= 0 {
			continue
		}
		units := 1
		if !item.IsGiftCard {
			// A priced catalog gift card product: one card per unit.
			units = int(math.Round(item.Quantity))
			if float64(units) != item.Quantity || units < 1 {
				return nil, apperr.Validation("gift cards are sold in whole units")
			}
		}
		if units > 1 && strings.TrimSpace(item.GiftCardNumber) != "" {
			return nil, apperr.Validation("top up one gift card per line")
		}
		perUnit := saleRound(p, value/float64(units))
		customerID := strings.TrimSpace(item.GiftCardCustomerID)
		if customerID == "" {
			customerID = p.CustomerID
		}
		for u := 0; u < units; u++ {
			amount := perUnit
			if u == units-1 {
				amount = saleRound(p, value-perUnit*float64(units-1))
			}
			ref := p.SaleID + ":" + strconv.Itoa(idx)
			if units > 1 {
				ref += ":" + strconv.Itoa(u)
			}
			res, err := s.giftCards.IssueCard(ctx, plugincaps.GiftCardIssueRequest{
				TenantID:      p.TenantID,
				CompanyID:     p.CompanyID,
				Amount:        amount,
				Currency:      p.Currency,
				CardNumber:    strings.TrimSpace(item.GiftCardNumber),
				CustomerID:    customerID,
				ReferenceType: "sale",
				ReferenceID:   ref,
				IssuedBy:      p.CashierID,
			})
			if err != nil {
				return nil, err
			}
			if res == nil {
				continue
			}
			out = append(out, types.SaleGiftCard{
				CardID:     res.CardID,
				CardNumber: res.CardNumber,
				PIN:        res.PIN,
				Amount:     amount,
				Balance:    res.Balance,
				Reloaded:   res.Reloaded,
				// A resumed sale re-issues idempotently: the new card's PIN
				// was already shown and cannot be shown again.
				PINWithheld: res.Idempotent && !res.Reloaded && res.PIN == "",
			})
		}
	}
	return out, nil
}

// replayedSaleGiftCards lists the cards a completed sale issued or topped up,
// for a replayed request: the PIN was shown once and is not stored in
// plaintext, so a new card comes back with PINWithheld (the POS offers a PIN
// reset). References mirror issueSaleGiftCards ("<sale>:<line>[:<unit>]").
func (s *DefaultService) replayedSaleGiftCards(ctx context.Context, repo plugincaps.CRUDPort, p saleParams, saleID string) []types.SaleGiftCard {
	const maxReplayGiftCardUnitsPerLine = 5000
	const replayPageSize = 500

	var refs []any
	for idx, item := range p.Items {
		base := saleID + ":" + strconv.Itoa(idx)
		refs = append(refs, base)
		units := int(math.Round(item.Quantity))
		if units > maxReplayGiftCardUnitsPerLine {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.gift_cards.replay_units_capped",
				slog.String("sale_id", saleID),
				slog.Int("line_index", idx),
				slog.Int("requested_units", units),
				slog.Int("cap", maxReplayGiftCardUnitsPerLine),
			)
			units = maxReplayGiftCardUnitsPerLine
		}
		for u := 0; u < units; u++ {
			refs = append(refs, base+":"+strconv.Itoa(u))
		}
	}
	if len(refs) == 0 {
		return nil
	}
	var rows []map[string]any
	for offset := 0; ; offset += replayPageSize {
		page, _, err := repo.List(ctx, "GiftCardTransaction", map[string]any{
			"tenant_id":        p.TenantID,
			"company_id":       p.CompanyID,
			"reference_type":   "sale",
			"reference_id":     map[string]any{"$in": refs},
			"transaction_type": map[string]any{"$in": []any{"ISSUE", "LOAD"}},
			"__skip_total":     true,
		}, replayPageSize, int32(offset))
		if err != nil {
			logging.InfraEvent(ctx, slog.LevelWarn, "sales.gift_cards.replay_lookup_failed",
				logging.ErrorAttr(err),
				slog.String("sale_id", saleID),
				slog.Int("offset", offset),
			)
			if len(rows) == 0 {
				return nil
			}
			break
		}
		rows = append(rows, page...)
		if len(page) < replayPageSize {
			break
		}
	}
	if len(rows) == 0 {
		return nil
	}
	cardIDSet := make(map[string]struct{}, len(rows))
	cardIDs := make([]any, 0, len(rows))
	for _, row := range rows {
		cid := crud.Stringify(row["gift_card_id"])
		if cid == "" {
			continue
		}
		if _, seen := cardIDSet[cid]; !seen {
			cardIDSet[cid] = struct{}{}
			cardIDs = append(cardIDs, cid)
		}
	}
	cardsByID := make(map[string]map[string]any, len(cardIDs))
	if len(cardIDs) > 0 {
		for start := 0; start < len(cardIDs); start += replayPageSize {
			end := min(start+replayPageSize, len(cardIDs))
			chunk := cardIDs[start:end]
			cards, _, cerr := repo.List(ctx, "GiftCard", map[string]any{
				"tenant_id":    p.TenantID,
				"company_id":   p.CompanyID,
				"id":           map[string]any{"$in": chunk},
				"__skip_total": true,
			}, int32(len(chunk)), 0)
			if cerr != nil {
				logging.InfraEvent(ctx, slog.LevelWarn, "sales.gift_cards.replay_card_lookup_failed",
					logging.ErrorAttr(cerr),
					slog.String("sale_id", saleID),
				)
				continue
			}
			for _, c := range cards {
				if cid := crud.Stringify(c["id"]); cid != "" {
					cardsByID[cid] = c
				}
			}
		}
	}
	out := make([]types.SaleGiftCard, 0, len(rows))
	for _, row := range rows {
		cardID := crud.Stringify(row["gift_card_id"])
		card := types.SaleGiftCard{
			CardID:      cardID,
			Amount:      saleRound(p, conv.ToFloat64(row["amount"])),
			Reloaded:    strings.EqualFold(crud.Stringify(row["transaction_type"]), "LOAD"),
			PINWithheld: !strings.EqualFold(crud.Stringify(row["transaction_type"]), "LOAD"),
		}
		if c, ok := cardsByID[cardID]; ok {
			card.CardNumber = crud.Stringify(c["card_number"])
			card.Balance = saleRound(p, conv.ToFloat64(c["balance"]))
		}
		out = append(out, card)
	}
	return out
}

// voidSaleGiftCards takes back the value a voided sale loaded onto gift
// cards (a no-op when it sold none); the giftcards module refuses when a card
// was already spent below that value, which blocks the void.
func (s *DefaultService) voidSaleGiftCards(ctx context.Context, repo plugincaps.CRUDPort, sale map[string]any, tenantID, companyID, saleID string) error {
	_, err := s.giftCards.VoidIssue(ctx, tenantID, companyID, "sale", saleID)
	if appIsOff(err) {
		sold, lookupErr := saleSoldGiftCards(ctx, repo, sale, tenantID, companyID)
		if lookupErr != nil {
			return lookupErr
		}
		if sold {
			return voidNeedsApp("Gift cards")
		}
		return nil
	}
	return err
}
