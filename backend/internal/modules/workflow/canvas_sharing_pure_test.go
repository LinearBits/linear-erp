package workflow

import (
	"strings"
	"testing"
)

func TestNameFromEmail(t *testing.T) {
	if nameFromEmail("alice@corp.com") != "alice" {
		t.Fatal("expected local part")
	}
	if nameFromEmail("nouser") != "nouser" {
		t.Fatal("no @ returns full string")
	}
}

func TestAvatarURLFromEmail(t *testing.T) {
	url := avatarURLFromEmail("Alice@Example.com")
	if url == "" || !strings.Contains(url, "gravatar.com/avatar/") {
		t.Fatalf("unexpected url: %q", url)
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
