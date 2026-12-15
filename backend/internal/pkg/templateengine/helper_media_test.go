package templateengine

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

var qrImgSrcRe = regexp.MustCompile(`src="data:image/png;base64,([^"]+)"`)

func TestQRCodeHelperRendersLocally(t *testing.T) {
	engine := NewHandlebarsEngine(nil)
	out, err := engine.Render(context.Background(), `{{qrcode link}}`,
		map[string]any{"link": "https://pay.example.com/i/INV-1?a=1&b=<x>"}, nil)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if strings.Contains(out, "http") || strings.Contains(out, "qrserver") {
		t.Fatalf("QR code must not reference an external service: %s", out)
	}
	m := qrImgSrcRe.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no data: URI image in %s", out)
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png: %v", err)
	}
	side := img.Bounds().Dx()
	if side != img.Bounds().Dy() || side%qrModulePixels != 0 {
		t.Fatalf("image is %v", img.Bounds())
	}
	dark := func(mx, my int) bool {
		r, _, _, _ := img.At(mx*qrModulePixels, my*qrModulePixels).RGBA()
		return r == 0
	}
	// Quiet zone is blank; the top-left finder pattern starts right after it.
	if dark(0, 0) || dark(qrQuietZone-1, qrQuietZone-1) {
		t.Fatal("quiet zone is not blank")
	}
	q := qrQuietZone
	if !dark(q, q) || !dark(q+6, q) || !dark(q, q+6) || dark(q+1, q+1) || !dark(q+3, q+3) {
		t.Fatal("finder pattern missing at the top-left corner")
	}
}

func TestQRCodeHelperEmptyAndOversized(t *testing.T) {
	if got := qrCode("", nil); got != "" {
		t.Fatalf("empty data rendered %q", got)
	}
	if got := string(qrCode(strings.Repeat("x", 5000), nil)); !strings.Contains(got, "qr-code-error") || strings.Contains(got, "<img") {
		t.Fatalf("data too large for a QR code rendered %q", got)
	}
}

// A ZATCA phase-2 QR (TLV with hash, signature and public key, base64) is far
// denser than a URL: it must still encode, and be shown large enough to scan.
func TestQRCodeHelperDensePayload(t *testing.T) {
	payload := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x01, 0x9f, 0x42}, 240))
	out := string(qrCode(payload, nil))
	m := qrImgSrcRe.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("dense payload not encoded: %s", out)
	}
	raw, _ := base64.StdEncoding.DecodeString(m[1])
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	modules := img.Bounds().Dx() / qrModulePixels
	want := fmt.Sprintf(`width="%d" height="%d"`, 2*modules, 2*modules)
	if modules < 50 || !strings.Contains(out, want) {
		t.Fatalf("%d modules, img %s, want %s", modules, out[len(out)-80:], want)
	}
	// Past M's capacity it still encodes at L.
	if _, _, err := qrDataURI(strings.Repeat("y", 2600)); err != nil {
		t.Fatalf("2600 bytes (fits at L): %v", err)
	}
}

// A receipt's invoice number is drawn as Code 128 bars in inline SVG, so the
// till's scanner can read it; nothing is fetched.
func TestCode128HelperDrawsBars(t *testing.T) {
	engine := NewHandlebarsEngine(nil)
	out, err := engine.Render(context.Background(), `{{code128 n}}`, map[string]any{"n": "INV-2026-000123"}, nil)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.HasPrefix(out, `<svg class="barcode"`) || strings.Count(out, "<rect ") < 20 {
		t.Fatalf("no bars drawn: %s", out)
	}
	if !strings.Contains(out, `aria-label="INV-2026-000123"`) {
		t.Fatalf("barcode lacks its value: %s", out)
	}
	for _, v := range []string{"", "فاتورة-1"} {
		if got := string(code128Svg(v, nil)); got != "" {
			t.Fatalf("code128(%q) = %q, want nothing", v, got)
		}
	}
	if got := string(code128Svg(`"><script>`, nil)); strings.Contains(got, "<script") {
		t.Fatalf("value not escaped: %s", got)
	}
}
