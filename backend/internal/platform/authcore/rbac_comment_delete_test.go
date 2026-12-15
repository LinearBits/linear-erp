package authcore

import "testing"

// Whoever may post a comment may delete one. The comment service lets a
// delete through for its author only, so the grant covers their own comments.
func TestRolesThatPostCommentsMayDeleteThem(t *testing.T) {
	roleRegistryMu.RLock()
	names := make([]string, 0, len(roleRegistry))
	for name := range roleRegistry {
		names = append(names, name)
	}
	roleRegistryMu.RUnlock()

	posting := 0
	for _, name := range names {
		if !HasPermission(name, "comment", ActionCreate) {
			continue
		}
		posting++
		if !HasPermission(name, "comment", ActionDelete) {
			t.Errorf("%s may post a comment but not delete its own", name)
		}
	}
	if posting == 0 {
		t.Fatal("no role may post a comment")
	}
	for _, name := range []string{"viewer", "read_only"} {
		if HasPermission(name, "comment", ActionDelete) {
			t.Errorf("%s only reads comments and must not delete them", name)
		}
	}
}
