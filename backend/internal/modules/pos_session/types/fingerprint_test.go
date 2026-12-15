package types

import "testing"

func TestDeviceFingerprint_HashAndMatch(t *testing.T) {
	fp := DeviceFingerprint{
		UserAgent:    "Mozilla/5.0",
		ScreenWidth:  1920,
		ScreenHeight: 1080,
		Language:     "en-US",
		Platform:     "MacIntel",
	}
	hash := fp.Hash()
	if hash == "" {
		t.Fatal("expected hash")
	}
	if hash2 := fp.Hash(); hash2 != hash {
		t.Fatal("hash must be deterministic")
	}
	// The same device across daylight saving and browser zoom.
	later := fp
	later.TimezoneOffset, later.DevicePixelRatio = -60, 1.25
	if later.Hash() != hash {
		t.Fatal("timezone offset and pixel ratio must not change the hash")
	}
	empty := DeviceFingerprint{}
	if empty.Hash() != "" {
		t.Fatal("empty fingerprint should hash to empty")
	}
}

func TestPairingMode_IsValid(t *testing.T) {
	if !PairingModeAny.IsValid() || !PairingModeCodeOnly.IsValid() || !PairingModeAdminOnly.IsValid() {
		t.Fatal("expected valid pairing modes")
	}
	if PairingMode("invalid").IsValid() {
		t.Fatal("unexpected valid mode")
	}
}
