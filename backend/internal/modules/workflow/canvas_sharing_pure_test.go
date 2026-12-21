package workflow

import "testing"

func TestNameFromEmail(t *testing.T) {
	if nameFromEmail("alice@corp.com") != "alice" {
		t.Fatal("expected local part")
	}
	if nameFromEmail("nouser") != "nouser" {
		t.Fatal("no @ returns full string")
	}
}

func TestAvatarURLFromEmail(t *testing.T) {
	// Collaborator emails must never be leaked (even MD5-hashed) to third-party Gravatar.
	if url := avatarURLFromEmail("Alice@Example.com"); url != "" {
		t.Fatalf("expected empty avatar url, got %q", url)
	}
	if avatarURLFromEmail("  ") != "" {
		t.Fatal("blank email should be empty url")
	}
}

func TestNewShareToken(t *testing.T) {
	tok, err := newShareToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != shareTokenBytes*2 {
		t.Fatalf("hex length = %d want %d", len(tok), shareTokenBytes*2)
	}
	tok2, err := newShareToken()
	if err != nil || tok == tok2 {
		t.Fatal("tokens should be unique")
	}
}
