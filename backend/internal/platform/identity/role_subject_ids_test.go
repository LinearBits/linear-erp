package identity

import "testing"

func TestExpandRoleSubjectIDs_dedupesUserAndEmployee(t *testing.T) {
	ids := ExpandRoleSubjectIDs("u1", "u1", "e1")
	if len(ids) != 2 || ids[0] != "u1" || ids[1] != "e1" {
		t.Fatalf("ids=%v", ids)
	}
}

func TestExpandRoleSubjectIDs_skipsEmpty(t *testing.T) {
	if got := ExpandRoleSubjectIDs("", "  ", "u1"); len(got) != 1 || got[0] != "u1" {
		t.Fatalf("got=%v", got)
	}
}

func TestExpandRoleSubjectIDs_noAliasExpansion(t *testing.T) {
	const uuid = "3e15d916-b325-57fc-8ca2-4a15b7637e5a"
	ids := ExpandRoleSubjectIDs(uuid)
	if len(ids) != 1 || ids[0] != uuid {
		t.Fatalf("expected single id without alias expansion, got %v", ids)
	}
}
