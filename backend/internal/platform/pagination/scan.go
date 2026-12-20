package pagination

import "context"

// SkipTotal copies filters and sets __skip_total so list pages skip COUNT(*).
func SkipTotal(filters map[string]any) map[string]any {
	out := filters
	if out == nil {
		out = map[string]any{}
	} else {
		out = make(map[string]any, len(filters)+1)
		for k, v := range filters {
			out[k] = v
		}
	}
	out["__skip_total"] = true
	return out
}

// WantsTotal reports whether list filters explicitly request a COUNT(*).
func WantsTotal(filters map[string]any) bool {
	if filters == nil {
		return false
	}
	if v, ok := filters["include_total"]; ok {
		if b, ok := v.(bool); ok && b {
			return true
		}
	}
	if v, ok := filters["__skip_total"]; ok {
		if b, ok := v.(bool); ok && b {
			return false
		}
	}
	return false
}

// IncludeTotal copies filters and sets include_total so list pages run COUNT(*).
func IncludeTotal(filters map[string]any) map[string]any {
	out := filters
	if out == nil {
		out = map[string]any{}
	} else {
		out = make(map[string]any, len(filters)+1)
		for k, v := range filters {
			out[k] = v
		}
	}
	out["include_total"] = true
	return out
}

type scanCtxKey struct{}

// ScanPageSize is the page a service asks for when it reads every matching row
// itself, under WithScan. A page at an offset reads and sorts the rows before
// it again, so a large table read in small pages costs many times its rows.
const ScanPageSize int32 = 10_000

// WithScan marks ctx as a service's own read of every matching row: the
// repository then answers pages of up to ScanPageSize, past the cap it keeps on
// any other list. Page through the rows with ScanPageSize.
func WithScan(ctx context.Context) context.Context {
	return context.WithValue(ctx, scanCtxKey{}, true)
}

// IsScan reports whether ctx carries WithScan.
func IsScan(ctx context.Context) bool {
	scan, _ := ctx.Value(scanCtxKey{}).(bool)
	return scan
}

// ScanCapped walks list pages of InternalScanBatch until cap or a short page.
// cap <= 0 means no row cap (scan until a short page).
func ScanCapped[T any](cap int, list func(limit, offset int32) ([]T, error)) ([]T, error) {
	if list == nil {
		return nil, nil
	}
	unlimited := cap <= 0
	batch := int32(InternalScanBatch)
	var all []T
	var offset int32
	for unlimited || len(all) < cap {
		limit := batch
		if !unlimited {
			if remain := cap - len(all); remain < int(batch) {
				limit = int32(remain)
			}
			if limit <= 0 {
				break
			}
		}
		page, err := list(limit, offset)
		if err != nil {
			return all, err
		}
		if len(page) > int(limit) {
			page = page[:limit]
		}
		all = append(all, page...)
		if len(page) < int(limit) {
			break
		}
		offset += limit
	}
	return all, nil
}
