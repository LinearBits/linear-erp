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
	"timer":  {},
	"lock":   {},
	"follow": {},
	"clear":  {},
	"ended":  {},
}

var elementOpKinds = map[string]struct{}{
	"upsert": {},
	"delete": {},
}

// GuestOpAllowed reports whether a guest peer may relay an op of the given
// kind. Facilitation ops are interviewer-only; element mutations are dropped
// while the canvas is locked.
func GuestOpAllowed(kind string, locked bool) bool {
	if _, only := interviewerOnlyOpKinds[kind]; only {
		return false
	}
	if locked {
		if _, isElement := elementOpKinds[kind]; isElement {
			return false
		}
	}
	return true
}

// isElementOpKind reports whether the op mutates board content ('clear' is
// interviewer-only but still an element mutation for ended-room gating).
func isElementOpKind(kind string) bool {
	if kind == "clear" {
		return true
	}
	_, ok := elementOpKinds[kind]
	return ok
}
