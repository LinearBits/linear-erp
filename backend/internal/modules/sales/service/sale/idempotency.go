package sale

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"strings"

	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/modules/sales/types"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// LockIdempotencyKey serializes checkouts that share an idempotency key for the
// rest of the caller's transaction, so a retry that arrives while the first
// attempt is still running waits for it and then finds its sale.
func LockIdempotencyKey(ctx context.Context, tenantID, companyID, key string) error {
	tx := db.TxFromContext(ctx)
	if tx == nil {
		return nil
	}
	if _, err := tx.Exec(ctx,
		"SELECT pg_advisory_xact_lock(hashtextextended('sale-idempotency:' || $1::text || ':' || $2::text || ':' || $3::text, 0))",
		tenantID, companyID, key,
	); err != nil {
		return fmt.Errorf("lock sale idempotency key: %w", err)
	}
	return nil
}

// LookupExistingSale finds the sale a prior attempt with the same idempotency
// key committed in the caller's company.
func LookupExistingSale(ctx context.Context, repo plugincaps.CRUDPort, p Params) (types.Sale, bool, error) {
	items, _, err := repo.List(ctx, "Sale", map[string]any{
		"tenant_id":       p.TenantID,
		"company_id":      p.CompanyID,
		"idempotency_key": p.IdempotencyKey,
		"__skip_total":    true,
	}, 1, 0)
	if err != nil {
		return types.Sale{}, false, fmt.Errorf("look up sale by idempotency key: %w", err)
	}
	if len(items) == 0 {
		return types.Sale{}, false, nil
	}
	saleID := conv.AsString(items[0]["id"])
	if saleID == "" {
		return types.Sale{}, false, fmt.Errorf("sale idempotency lookup returned a row without an id")
	}
	// List uses a lean Sale projection that omits the request hash.
	row, err := repo.Get(ctx, "Sale", saleID)
	if err != nil {
		return types.Sale{}, false, fmt.Errorf("load existing sale: %w", err)
	}
	if row == nil {
		return types.Sale{}, false, fmt.Errorf("sale %s disappeared during idempotency lookup", saleID)
	}
	existing, err := conv.ToStructResult[types.Sale](row)
	if err != nil {
		return types.Sale{}, false, fmt.Errorf("decode existing sale: %w", err)
	}
	return existing, true, nil
}

// RequestHash fingerprints a checkout request: a retry of the same checkout
// sends the same request, anything else under its key is a different sale.
// queued_at is left out: it only says when an offline terminal queued it, and
// so are the discount approval and the gift card redemption tokens, which a
// retry may add or renew. Raw JSON object keys and number spellings are
// normalized so a reserialized offline retry has the same hash.
func RequestHash(req types.ProcessSaleRequest) (string, error) {
	req.QueuedAt = nil
	req.DiscountApprovalToken = ""
	req.TaxExemptApprovalToken = ""
	req.GiftCardTokens = nil
	for _, raw := range []*json.RawMessage{&req.SplitPayments, &req.AppliedPromos, &req.GiftCards} {
		canonical, err := canonicalRawJSON(*raw)
		if err != nil {
			return "", fmt.Errorf("fingerprint sale request: %w", err)
		}
		*raw = canonical
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("fingerprint sale request: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func canonicalRawJSON(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("unexpected JSON after value")
		}
		return nil, err
	}
	if value == nil {
		return nil, nil
	}
	return json.Marshal(canonicalJSONNumbers(value))
}

func canonicalJSONNumbers(value any) any {
	switch v := value.(type) {
	case json.Number:
		return canonicalJSONNumber(v)
	case []any:
		for i := range v {
			v[i] = canonicalJSONNumbers(v[i])
		}
	case map[string]any:
		for key, item := range v {
			v[key] = canonicalJSONNumbers(item)
		}
	}
	return value
}

func canonicalJSONNumber(number json.Number) json.Number {
	raw := number.String()
	negative := strings.HasPrefix(raw, "-")
	if negative {
		raw = raw[1:]
	}
	exponent := new(big.Int)
	if i := strings.IndexAny(raw, "eE"); i >= 0 {
		if _, ok := exponent.SetString(raw[i+1:], 10); !ok {
			return number
		}
		raw = raw[:i]
	}
	scale := 0
	if i := strings.IndexByte(raw, '.'); i >= 0 {
		scale = len(raw) - i - 1
		raw = raw[:i] + raw[i+1:]
	}
	raw = strings.TrimLeft(raw, "0")
	if raw == "" {
		return "0"
	}
	trimmed := strings.TrimRight(raw, "0")
	exponent.Add(exponent, big.NewInt(int64(len(raw)-len(trimmed)-scale)))
	if negative {
		trimmed = "-" + trimmed
	}
	if exponent.Sign() == 0 {
		return json.Number(trimmed)
	}
	return json.Number(trimmed + "e" + exponent.String())
}

// BuildIdempotentResponse is the success response a replayed checkout returns
// for the sale its first attempt committed.
func BuildIdempotentResponse(existing types.Sale) *types.ProcessSaleResponse {
	// The request fingerprint is the server's replay check, not sale data.
	existing.RequestHash = ""
	return &types.ProcessSaleResponse{
		Success:       true,
		SaleID:        existing.ID,
		InvoiceNumber: existing.SaleNumber,
		Total:         decimal.NewFromFloat(existing.Total),
		Sale:          &existing,
		WasIdempotent: true,
	}
}
