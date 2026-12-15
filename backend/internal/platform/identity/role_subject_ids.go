package identity

import "strings"

// ExpandRoleSubjectIDs returns deduped, trimmed subject ids (user id, employee id, etc.).
func ExpandRoleSubjectIDs(ids ...string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
