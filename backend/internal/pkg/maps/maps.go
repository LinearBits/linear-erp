package maps

import stdmaps "maps"

// CloneAny returns a shallow copy of m. Nil input yields an empty map.
func CloneAny(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return stdmaps.Clone(m)
}

// CloneAnyOrNil returns nil when m is nil or empty; otherwise a shallow copy.
func CloneAnyOrNil(m map[string]any) map[string]any {
	if len(m) == 0 {
		return nil
	}
	return stdmaps.Clone(m)
}

// CloneString returns a shallow copy of m. Nil or empty input yields nil.
func CloneString(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return stdmaps.Clone(m)
}

// MergeAny merges extra into base (extra wins on key collision). Both nil/empty yields nil.
func MergeAny(base, extra map[string]any) map[string]any {
	if len(base) == 0 && len(extra) == 0 {
		return nil
	}
	out := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
