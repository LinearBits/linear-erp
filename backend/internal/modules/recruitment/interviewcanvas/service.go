package interviewcanvas

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// StatusActive / StatusEnded are the session lifecycle states.
	StatusActive = "active"
	StatusEnded  = "ended"

	// maxCanvasBytes bounds the persisted canvas snapshot (PATCH payloads).
	maxCanvasBytes = 2 << 20 // 2 MiB
	// maxSideJSONBytes bounds questions/rubric payloads.
	maxSideJSONBytes = 256 << 10
	maxTitleLen      = 200
	maxNotesLen      = 100_000
	maxGuestNameLen  = 40
)

// NewGuestToken returns a 64-char hex token from 32 crypto-random bytes.
func NewGuestToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// NewSessionID returns a fresh session id.
func NewSessionID() string { return uuid.New().String() }

// SessionDTO is the authed API shape. Field names mirror
// InterviewCanvasSession in the frontend contract (canvas/types.ts).
type SessionDTO struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Status           string  `json:"status"`
	JobApplicationID *string `json:"job_application_id"`
	GuestToken       string  `json:"guest_token"`
	GuestLinkEnabled bool    `json:"guest_link_enabled"`
	// GuestTokenExpiresAt is when the guest link stops working.
	GuestTokenExpiresAt time.Time       `json:"guest_token_expires_at"`
	CanvasLocked        bool            `json:"canvas_locked"`
	Canvas              json.RawMessage `json:"canvas"`
	Questions           json.RawMessage `json:"questions"`
	Notes               string          `json:"notes"`
	Rubric              json.RawMessage `json:"rubric"`
	Recommendation      string          `json:"recommendation"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
	EndedAt             *time.Time      `json:"ended_at"`
}

// PublicSessionDTO is the sanitized anonymous shape: no guest token echo, no
// interviewer-private notes/rubric/question bank.
type PublicSessionDTO struct {
	ID           string          `json:"id"`
	Title        string          `json:"title"`
	Status       string          `json:"status"`
	CanvasLocked bool            `json:"canvas_locked"`
	Canvas       json.RawMessage `json:"canvas"`
}

func toDTO(s *SessionRow) *SessionDTO {
	var jobApp *string
	if s.JobApplicationID != "" {
		v := s.JobApplicationID
		jobApp = &v
	}
	return &SessionDTO{
		ID:                  s.ID,
		Title:               s.Title,
		Status:              s.Status,
		JobApplicationID:    jobApp,
		GuestToken:          s.GuestToken,
		GuestLinkEnabled:    s.GuestLinkEnabled,
		GuestTokenExpiresAt: s.GuestTokenExpiresAt,
		CanvasLocked:        s.CanvasLocked,
		Canvas:              normalizeJSON(s.Canvas, "{}"),
		Questions:           normalizeJSON(s.Questions, "[]"),
		Notes:               s.Notes,
		Rubric:              normalizeJSON(s.Rubric, "[]"),
		Recommendation:      s.Recommendation,
		CreatedAt:           s.CreatedAt,
		UpdatedAt:           s.UpdatedAt,
		EndedAt:             s.EndedAt,
	}
}

// GuestLinkOpen reports whether a guest may use the session's link at now:
// the link is enabled and has not expired.
func GuestLinkOpen(s *SessionRow, now time.Time) bool {
	return s.GuestLinkEnabled && now.Before(s.GuestTokenExpiresAt)
}

func toPublicDTO(s *SessionRow) *PublicSessionDTO {
	return &PublicSessionDTO{
		ID:           s.ID,
		Title:        s.Title,
		Status:       s.Status,
		CanvasLocked: s.CanvasLocked,
		Canvas:       normalizeJSON(s.Canvas, "{}"),
	}
}

func normalizeJSON(raw json.RawMessage, fallback string) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(fallback)
	}
	return raw
}

// SanitizeTitle trims and bounds a session title; empty falls back to a default.
func SanitizeTitle(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Untitled interview"
	}
	return truncateRunes(title, maxTitleLen)
}

// SanitizeGuestName trims/bounds a guest display name, defaulting to "Guest".
func SanitizeGuestName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Guest"
	}
	return truncateRunes(name, maxGuestNameLen)
}

// truncateRunes keeps the first limit characters of s. Limits count
// characters, as the forms do: cutting bytes would halve the limit for Arabic
// text and could split a character.
func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}

/* ------------------------------------------------------------------ */
/* Op gating — mirrors INTERVIEWER_ONLY_OP_KINDS in canvas/types.ts    */
/* ------------------------------------------------------------------ */

var interviewerOnlyOpKinds = map[string]struct{}{
	"timer":         {},
	"lock":          {},
	"locked":        {},
	"follow":        {},
	"clear":         {},
	"ended":         {},
	"session_ended": {},
	"prompt":        {},
	"language":      {},
}

var elementOpKinds = map[string]struct{}{
	"upsert":      {},
	"delete":      {},
	"code":        {},
	"code_update": {},
}

var guestEphemeralOpKinds = map[string]struct{}{
	"cursor":   {},
	"laser":    {},
	"viewport": {},
}

var contentPayloadKeys = []string{
	"code",
	"content",
	"prompt",
	"language",
	"element",
	"elements",
	"ids",
}

var interviewerOnlyPayloadKeys = []string{
	"prompt",
	"language",
	"locked",
}

// GuestOpAllowed reports whether a guest peer may relay an op of the given
// kind using a strict allowlist: ephemeral presence ops are always allowed,
// element/code mutations are allowed only while unlocked, and facilitation,
// prompt/language, and unknown op kinds are always rejected.
func GuestOpAllowed(kind string, locked bool) bool {
	if _, ephemeral := guestEphemeralOpKinds[kind]; ephemeral {
		return true
	}
	if !locked {
		if _, isElement := elementOpKinds[kind]; isElement {
			return true
		}
	}
	return false
}

// isElementOpKind reports whether the op mutates board or canvas content
// ('clear', 'prompt', and 'language' are interviewer-only but still content
// mutations for ended-room gating).
func isElementOpKind(kind string) bool {
	if kind == "clear" || kind == "prompt" || kind == "language" {
		return true
	}
	_, ok := elementOpKinds[kind]
	return ok
}

func hasAnyField(fields map[string]json.RawMessage, keys []string) bool {
	for _, k := range keys {
		if _, ok := fields[k]; ok {
			return true
		}
	}
	return false
}

// SanitizeRelayedOp validates both the op kind and top-level JSON payload keys
// before relaying a WebSocket "op" frame so guests cannot spoof prompt/language
// or smuggle code/board mutations inside cursor/unknown ops on locked or ended
// rooms.
func SanitizeRelayedOp(raw json.RawMessage, role string, locked, ended bool) (json.RawMessage, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || len(fields) == 0 {
		return nil, false
	}
	rawKind, ok := fields["kind"]
	if !ok {
		return nil, false
	}
	var kind string
	if err := json.Unmarshal(rawKind, &kind); err != nil || kind == "" {
		return nil, false
	}
	// Session termination comes from the REST endpoint alone, never peer ops.
	if kind == "ended" || kind == "session_ended" {
		return nil, false
	}
	if ended && (isElementOpKind(kind) || hasAnyField(fields, contentPayloadKeys)) {
		return nil, false
	}
	if role == "guest" {
		if !GuestOpAllowed(kind, locked) {
			return nil, false
		}
		if hasAnyField(fields, interviewerOnlyPayloadKeys) {
			return nil, false
		}
		if _, ephemeral := guestEphemeralOpKinds[kind]; ephemeral && hasAnyField(fields, contentPayloadKeys) {
			return nil, false
		}
	}
	return raw, true
}
