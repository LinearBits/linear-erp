package types

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
)

// DeviceFingerprint is the set of browser/device signals collected on the
// terminal side and submitted during bind, claim, and verify calls.
type DeviceFingerprint struct {
	UserAgent           string  `json:"user_agent,omitempty"`
	ScreenWidth         int     `json:"screen_width,omitempty"`
	ScreenHeight        int     `json:"screen_height,omitempty"`
	DevicePixelRatio    float64 `json:"device_pixel_ratio,omitempty"`
	TimezoneOffset      int     `json:"timezone_offset,omitempty"`
	Language            string  `json:"language,omitempty"`
	Platform            string  `json:"platform,omitempty"`
	HardwareConcurrency int     `json:"hardware_concurrency,omitempty"`
	WebGLRenderer       string  `json:"webgl_renderer,omitempty"`
	WebGLVendor         string  `json:"webgl_vendor,omitempty"`
}

// Hash returns a deterministic SHA-256 hex hash of the fingerprint's stable
// signals, or "" for an empty fingerprint. The timezone offset (daylight
// saving) and the device pixel ratio (browser zoom) change on the same device,
// so they are not part of it.
func (fp DeviceFingerprint) Hash() string {
	if fp.IsEmpty() {
		return ""
	}
	fp.TimezoneOffset = 0
	fp.DevicePixelRatio = 0
	// Normalize: lowercase the variable-case fields.
	fp.UserAgent = strings.ToLower(fp.UserAgent)
	fp.Language = strings.ToLower(fp.Language)
	fp.Platform = strings.ToLower(fp.Platform)
	fp.WebGLRenderer = strings.ToLower(fp.WebGLRenderer)
	fp.WebGLVendor = strings.ToLower(fp.WebGLVendor)

	// Deterministic JSON encoding (Go's json.Marshal is deterministic for structs).
	b, err := json.Marshal(fp)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

func (fp DeviceFingerprint) IsEmpty() bool {
	return fp.UserAgent == "" &&
		fp.ScreenWidth == 0 &&
		fp.ScreenHeight == 0 &&
		fp.Language == "" &&
		fp.Platform == ""
}
