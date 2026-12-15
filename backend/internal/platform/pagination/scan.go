package pagination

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
