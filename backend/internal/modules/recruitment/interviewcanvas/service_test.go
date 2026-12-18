package interviewcanvas

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestNewGuestToken(t *testing.T) {
	seen := make(map[string]struct{}, 64)
	for i := 0; i < 64; i++ {
		tok, err := NewGuestToken()
		if err != nil {
			t.Fatalf("NewGuestToken: %v", err)
		}
		if len(tok) != 64 {
			t.Fatalf("expected 64-char hex token, got %d chars", len(tok))
		}
		if _, dup := seen[tok]; dup {
			t.Fatal("duplicate guest token generated")
		}
		seen[tok] = struct{}{}
	}
}

func TestGuestOpAllowed(t *testing.T) {
	cases := []struct {
		kind   string
		locked bool
		want   bool
	}{
		{"upsert", false, true},
		{"delete", false, true},
		{"code", false, true},
		{"code_update", false, true},
		{"cursor", false, true},
		{"laser", false, true},
		{"viewport", false, true},
		{"upsert", true, false},
		{"delete", true, false},
		{"code", true, false},
		{"code_update", true, false},
		{"cursor", true, true},
		{"timer", false, false},
		{"lock", false, false},
		{"follow", false, false},
		{"clear", false, false},
		{"ended", false, false},
		{"prompt", false, false},
		{"prompt", true, false},
		{"language", false, false},
		{"language", true, false},
		{"locked", false, false},
		{"session_ended", false, false},
		{"unknown_custom_kind", false, false},
		{"timer", true, false},
	}
	for _, c := range cases {
		if got := GuestOpAllowed(c.kind, c.locked); got != c.want {
			t.Errorf("GuestOpAllowed(%q, locked=%v) = %v, want %v", c.kind, c.locked, got, c.want)
		}
	}
}

func TestIsElementOpKind(t *testing.T) {
	for kind, want := range map[string]bool{
		"upsert": true, "delete": true, "clear": true,
		"code": true, "code_update": true, "prompt": true, "language": true,
		"cursor": false, "laser": false, "timer": false, "lock": false, "viewport": false,
	} {
		if got := isElementOpKind(kind); got != want {
			t.Errorf("isElementOpKind(%q) = %v, want %v", kind, got, want)
		}
	}
}

func TestSanitizeRelayedOpBlocksPayloadSmugglingAndSpoofing(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		role   string
		locked bool
		ended  bool
		wantOK bool
	}{
		{"guest clean code unlocked", `{"kind":"code","code":"return 1"}`, "guest", false, false, true},
		{"guest code smuggles prompt", `{"kind":"code","code":"x","prompt":"SPOOF"}`, "guest", false, false, false},
		{"guest code smuggles language", `{"kind":"code","code":"x","language":"python"}`, "guest", false, false, false},
		{"guest code smuggles locked", `{"kind":"code","code":"x","locked":false}`, "guest", false, false, false},
		{"guest cursor locked clean", `{"kind":"cursor","x":12,"y":34}`, "guest", true, false, true},
		{"guest cursor locked smuggles code", `{"kind":"cursor","x":1,"code":"HACK"}`, "guest", true, false, false},
		{"guest cursor unlocked smuggles code", `{"kind":"cursor","code":"HACK"}`, "guest", false, false, false},
		{"guest alias locked kind", `{"kind":"locked","value":false}`, "guest", false, false, false},
		{"guest alias session_ended kind", `{"kind":"session_ended"}`, "guest", false, false, false},
		{"interviewer session_ended blocked", `{"kind":"session_ended"}`, "interviewer", false, false, false},
		{"interviewer code+language allowed active", `{"kind":"code","code":"x=1","language":"python"}`, "interviewer", true, false, true},
		{"interviewer prompt allowed active", `{"kind":"prompt","prompt":"Design LRU"}`, "interviewer", false, false, true},
		{"interviewer cursor smuggling code in ended room blocked", `{"kind":"cursor","code":"LATE"}`, "interviewer", false, true, false},
		{"interviewer cursor clean in ended room allowed", `{"kind":"cursor","x":5,"y":9}`, "interviewer", false, true, true},
	}
	for _, tc := range cases {
		if _, got := SanitizeRelayedOp(json.RawMessage(tc.raw), tc.role, tc.locked, tc.ended); got != tc.wantOK {
			t.Errorf("%s: SanitizeRelayedOp(%s, role=%s, locked=%v, ended=%v) = %v, want %v",
				tc.name, tc.raw, tc.role, tc.locked, tc.ended, got, tc.wantOK)
		}
	}
}

func TestSanitizers(t *testing.T) {
	if got := SanitizeTitle("  "); got != "Untitled interview" {
		t.Errorf("SanitizeTitle blank = %q", got)
	}
	long := make([]byte, 500)
	for i := range long {
		long[i] = 'a'
	}
	if got := SanitizeTitle(string(long)); len(got) != maxTitleLen {
		t.Errorf("SanitizeTitle long = %d chars, want %d", len(got), maxTitleLen)
	}
	if got := SanitizeGuestName(""); got != "Guest" {
		t.Errorf("SanitizeGuestName blank = %q", got)
	}
	if got := SanitizeGuestName(string(long)); len(got) != maxGuestNameLen {
		t.Errorf("SanitizeGuestName long = %d chars, want %d", len(got), maxGuestNameLen)
	}
	// Limits are characters, not bytes: an Arabic name the guest form accepts
	// (up to 40 characters) is kept whole, and a longer one is cut between
	// characters.
	arabic := "عبدالرحمن بن محمد العبدالله"
	if got := SanitizeGuestName(arabic); got != arabic {
		t.Errorf("SanitizeGuestName cut a %d-character name to %q", utf8.RuneCountInString(arabic), got)
	}
	for name, got := range map[string]string{
		"guest name": SanitizeGuestName(strings.Repeat("م ", 30)),
		"title":      SanitizeTitle(strings.Repeat("مقابلة ", 60)),
	} {
		if !utf8.ValidString(got) {
			t.Errorf("%s was cut inside a character: %q", name, got)
		}
	}
	if got := SanitizeTitle(strings.Repeat("م", 300)); utf8.RuneCountInString(got) != maxTitleLen {
		t.Errorf("SanitizeTitle long Arabic = %d characters, want %d", utf8.RuneCountInString(got), maxTitleLen)
	}
}

func TestPublicDTOSanitization(t *testing.T) {
	row := &SessionRow{
		ID:               "s1",
		TenantID:         "t1",
		Title:            "Backend interview",
		Status:           StatusActive,
		GuestToken:       "secret-token",
		GuestLinkEnabled: true,
		Notes:            "private notes",
		Rubric:           json.RawMessage(`[{"id":"r1"}]`),
		Questions:        json.RawMessage(`[{"id":"q1"}]`),
		Canvas:           json.RawMessage(`{"elements":{}}`),
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}
	data, err := json.Marshal(toPublicDTO(row))
	if err != nil {
		t.Fatalf("marshal public dto: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, forbidden := range []string{"guest_token", "notes", "rubric", "questions", "created_by_id"} {
		if _, present := out[forbidden]; present {
			t.Errorf("public DTO leaks %q", forbidden)
		}
	}
	for _, required := range []string{"id", "title", "status", "canvas_locked", "canvas"} {
		if _, present := out[required]; !present {
			t.Errorf("public DTO missing %q", required)
		}
	}
	if s, _ := out["title"].(string); s != "Backend interview" {
		t.Errorf("title = %q", s)
	}
}

func TestUpdatePatchIsEmpty(t *testing.T) {
	if !(UpdatePatch{}).IsEmpty() {
		t.Error("zero patch should be empty")
	}
	title := "x"
	if (UpdatePatch{Title: &title}).IsEmpty() {
		t.Error("patch with title should not be empty")
	}
	if (UpdatePatch{Canvas: json.RawMessage(`{}`)}).IsEmpty() {
		t.Error("patch with canvas should not be empty")
	}
}
