package service

import (
	"context"
	"crypto/rand"
	"log/slog"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// Product types that keep no stock: work or time (service) and codes, files
// or licences (digital), and bundles, whose parts are what is in stock.
// Inventory skips them on invoices as well.
var stocklessProductTypes = map[string]bool{
	"service": true, "digital": true, "non_inventory": true, "non-inventory": true, plugincaps.ProductTypeBundle: true,
}

// applyProductTypeDefaults fills what a product create leaves out the way the
// new-product sheet does (frontend productTypeDefaults.ts): a standard
// product sold per unit (a service by the hour), stock counted unless the
// type keeps none.
func applyProductTypeDefaults(data map[string]any) {
	productType := strings.ToLower(strings.TrimSpace(conv.AsString(data["product_type"])))
	if productType == "" {
		productType = "standard"
	}
	data["product_type"] = productType
	if strings.TrimSpace(conv.AsString(data["unit_of_measure"])) == "" {
		if productType == "service" {
			data["unit_of_measure"] = "hour"
		} else {
			data["unit_of_measure"] = "unit"
		}
	}
	if v, ok := data["track_inventory"]; !ok || v == nil {
		data["track_inventory"] = !stocklessProductTypes[productType]
	}
}

// skuToken is up to four upper-case letters and digits of s ("Black pepper"
// is BLAC); empty when s has none (an Arabic name).
func skuToken(s string) string { return skuTokenN(s, 4) }

// skuTokenN is up to n upper-case Latin letters and digits of s.
func skuTokenN(s string, n int) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			if b.Len() == n {
				break
			}
		}
	}
	return b.String()
}

// variantSKUBase is a product's SKU as the start of its variants' SKUs, whole
// (TSHIRT, not TSHI): Latin letters, digits and inner dashes, upper-case.
func variantSKUBase(sku string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(sku)) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case (r == '-' || r == ' ' || r == '_') && b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() >= 24 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

const skuAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func randomSKUSuffix(n int) string {
	out := make([]byte, n)
	for i := range out {
		k, err := rand.Int(rand.Reader, big.NewInt(int64(len(skuAlphabet))))
		if err != nil {
			logging.InfraEvent(logging.RootContext("catalog", "product_defaults"), slog.LevelWarn, "catalog.sku_suffix.entropy_fallback",
				logging.ErrorAttr(err),
			)
			out[i] = skuAlphabet[i%len(skuAlphabet)]
			continue
		}
		out[i] = skuAlphabet[k.Int64()]
	}
	return string(out)
}

// skuTaken reports whether a product or variant of the company already has
// the SKU (any case, archived or not): a generated SKU must pass
// requireUniqueSKU and the unique index.
func (s *DefaultService) skuTaken(ctx context.Context, _ string, companyID, sku string) (bool, error) {
	for _, kind := range []string{"Product", "ProductVariant"} {
		taken, err := s.skuHolder(ctx, kind, companyID, sku, "")
		if err != nil {
			return false, logging.LogInfraErrorAndReturn(ctx, "catalog.sku_taken.list_failed", "catalog.service.skuTaken", "list", err)
		}
		if taken {
			return true, nil
		}
	}
	return false, nil
}

func companyOf(ctx context.Context, data map[string]any) string {
	if id := strings.TrimSpace(conv.AsString(data["company_id"])); id != "" {
		return id
	}
	return tenant.FromContext(ctx).CompanyID
}

// defaultProductSKU gives a product created without a SKU one made from its
// name (BLAC-7K2Q; PRD-… for a name with no Latin letters), unique in the company.
func (s *DefaultService) defaultProductSKU(ctx context.Context, data map[string]any) error {
	if strings.TrimSpace(crud.Stringify(data["sku"])) != "" {
		return nil
	}
	base := skuToken(conv.AsString(data["name"]))
	if base == "" {
		base = "PRD"
	}
	companyID := companyOf(ctx, data)
	for attempt := 0; attempt < 10; attempt++ {
		candidate := base + "-" + randomSKUSuffix(4)
		taken, err := s.skuTaken(ctx, "Product", companyID, candidate)
		if err != nil {
			return err
		}
		if !taken {
			data["sku"] = candidate
			return nil
		}
	}
	return apperr.Conflict("could not pick a free SKU; enter one")
}

// attributeValues are a variant's option values in a stable order (by option name).
func attributeValues(raw any) []string {
	attrs, ok := raw.(map[string]any)
	if !ok || len(attrs) == 0 {
		return nil
	}
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if v := strings.TrimSpace(conv.AsString(attrs[k])); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// variantDefaultsFromProduct fills what a variant create leaves out from its
// product: the name ("Tee - M / Red"), a SKU (TEE-M-RED, unique in the
// company) and the cost. With no price or pricing mode it sells at the
// product's price already.
func (s *DefaultService) variantDefaultsFromProduct(ctx context.Context, data map[string]any) error {
	productID := strings.TrimSpace(conv.AsString(data["product_id"]))
	if productID == "" {
		return nil
	}
	_, hasCost := data["cost_price"]
	needName := strings.TrimSpace(conv.AsString(data["name"])) == ""
	needSKU := strings.TrimSpace(crud.Stringify(data["sku"])) == ""
	if !needName && !needSKU && hasCost {
		return nil
	}
	product, err := s.repo.Get(ctx, "Product", productID)
	if err != nil {
		if apperr.IsNotFound(err) {
			return nil
		}
		return err
	}
	values := attributeValues(data["attributes"])
	if needName {
		name := strings.TrimSpace(conv.AsString(product["name"]))
		if len(values) > 0 {
			name += " - " + strings.Join(values, " / ")
		}
		data["name"] = name
	}
	if !hasCost && product["cost_price"] != nil {
		data["cost_price"] = product["cost_price"]
	}
	if !needSKU {
		return nil
	}
	// TSHIRT-S-BLACK: the product's whole SKU, then each option value (up to 8).
	parts := []string{variantSKUBase(conv.AsString(product["sku"]))}
	if parts[0] == "" {
		parts[0] = skuTokenN(conv.AsString(product["name"]), 6)
	}
	if parts[0] == "" {
		parts[0] = "VAR"
	}
	for _, v := range values {
		if t := skuTokenN(v, 8); t != "" {
			parts = append(parts, t)
		}
	}
	base := strings.Join(parts, "-")
	if len(parts) == 1 {
		base += "-" + randomSKUSuffix(4)
	}
	companyID := companyOf(ctx, data)
	candidate := base
	for n := 2; n < 50; n++ {
		taken, err := s.skuTaken(ctx, "ProductVariant", companyID, candidate)
		if err != nil {
			return err
		}
		if !taken {
			data["sku"] = candidate
			return nil
		}
		candidate = base + "-" + strconv.Itoa(n)
	}
	return apperr.Conflict("could not pick a free variant SKU; enter one")
}

// internalEANPrefix starts in-store EAN-13 codes when the company has no
// numeric barcode prefix: a GS1 restricted-circulation range that never
// clashes with a manufacturer's code or a weighed-item label (prefix 2).
const internalEANPrefix = "04"

var numericPrefixRe = regexp.MustCompile(`^\d{1,8}$`)

func ean13CheckDigit(first12 string) int {
	sum := 0
	for i, r := range first12 {
		d := int(r - '0')
		if i%2 == 1 {
			d *= 3
		}
		sum += d
	}
	return (10 - sum%10) % 10
}

// internalEAN13 is a random EAN-13 starting with prefix (04 unless all digits).
func internalEAN13(prefix string) string {
	if !numericPrefixRe.MatchString(prefix) {
		prefix = internalEANPrefix
	}
	var b strings.Builder
	b.WriteString(prefix)
	for b.Len() < 12 {
		k, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			logging.InfraEvent(logging.RootContext("catalog", "product_defaults"), slog.LevelWarn, "catalog.ean13.entropy_fallback",
				logging.ErrorAttr(err),
			)
			b.WriteByte('0')
			continue
		}
		b.WriteByte(byte('0' + k.Int64()))
	}
	body := b.String()
	return body + strconv.Itoa(ean13CheckDigit(body))
}

// companyBarcodePrefix is the barcode start saved in Settings → Inventory
// (system_settings inventory/barcode_prefix), or "" when none is saved.
func (s *DefaultService) companyBarcodePrefix(ctx context.Context, data map[string]any) string {
	companyID := companyOf(ctx, data)
	if companyID == "" {
		return ""
	}
	rows, err := s.repo.ListData(ctx, "SystemSetting", map[string]any{
		"category": "inventory", "setting_key": "barcode_prefix", "company_id": companyID, "__skip_total": true,
	}, 1, 0)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "catalog.barcode_prefix.lookup_failed",
			logging.ErrorAttr(err),
			slog.String("company_id", companyID),
		)
		return ""
	}
	if len(rows) == 0 {
		return ""
	}
	return strings.Trim(strings.TrimSpace(conv.AsString(rows[0]["setting_value"])), `"`)
}

// barcodeTaken reports whether a product or variant of the company scans as code.
func (s *DefaultService) barcodeTaken(ctx context.Context, companyID, code string) (bool, error) {
	for _, entity := range []string{"Product", "ProductVariant"} {
		filters := map[string]any{"barcode": code, "__skip_total": true}
		if companyID != "" {
			filters["company_id"] = companyID
		}
		rows, err := s.repo.ListData(ctx, entity, filters, 1, 0)
		if err != nil {
			return false, logging.LogInfraErrorAndReturn(ctx, "catalog.barcode_taken.list_failed", "catalog.service.barcodeTaken", "list", err)
		}
		if len(rows) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// defaultProductBarcode gives a single item off the shelf (not a variant style,
// not a service) created without any barcode an in-store EAN-13; the user
// can replace it later.
func (s *DefaultService) defaultProductBarcode(ctx context.Context, data map[string]any) error {
	productType := conv.AsString(data["product_type"])
	unscanned := stocklessProductTypes[productType] && productType != plugincaps.ProductTypeBundle
	if productType == "variant" || unscanned || strings.TrimSpace(crud.Stringify(data["barcode"])) != "" {
		return nil
	}
	if list, ok := data["barcodes"].([]any); ok && len(list) > 0 {
		return nil
	}
	if list, ok := data["barcodes"].([]string); ok && len(list) > 0 {
		return nil
	}
	prefix := s.companyBarcodePrefix(ctx, data)
	companyID := companyOf(ctx, data)
	for attempt := 0; attempt < 10; attempt++ {
		code := internalEAN13(prefix)
		taken, err := s.barcodeTaken(ctx, companyID, code)
		if err != nil {
			return err
		}
		if !taken {
			data["barcode"] = code
			return nil
		}
	}
	return nil
}
