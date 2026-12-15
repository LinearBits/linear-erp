package templateengine

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/aymerick/raymond"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
)

func registerMediaHelpers() {
	registerHelper("qrcode", qrCode)
	registerHelper("barcode", barcode)
	registerHelper("code128", code128Svg)
}

// qrCode draws the QR code locally as a data: URI PNG; the encoded data (often
// a payment or invoice link) never leaves the server.
func qrCode(data string, _ *raymond.Options) raymond.SafeString {
	if data == "" {
		return ""
	}
	uri, side, err := qrDataURI(data)
	if err != nil {
		// Visible in the rendered document rather than a silently missing code.
		return raymond.SafeString(`<span class="qr-code qr-code-error">QR code data is too long</span>`)
	}
	// Two CSS pixels per module (100px at least) keeps dense codes, such as
	// a ZATCA e-invoice QR, scannable when printed.
	display := max(100, 2*side/qrModulePixels)
	return raymond.SafeString(fmt.Sprintf(
		`<img src="%s" width="%d" height="%d" alt="QR Code" class="qr-code" />`, uri, display, display))
}

// qrModulePixels is the pixel size of one QR module; qrQuietZone is the
// blank border (in modules) scanners need around the code.
const (
	qrModulePixels = 4
	qrQuietZone    = 4
)

// qrDataURI is data as a QR code PNG data: URI and the image's side in
// pixels. Error correction drops from M to L when data only fits at L.
func qrDataURI(data string) (string, int, error) {
	code, err := qr.Encode(data, qr.M, qr.Auto)
	if err != nil {
		if code, err = qr.Encode(data, qr.L, qr.Auto); err != nil {
			return "", 0, err
		}
	}
	modules := code.Bounds().Dx()
	side := (modules + 2*qrQuietZone) * qrModulePixels
	img := image.NewGray(image.Rect(0, 0, side, side))
	for i := range img.Pix {
		img.Pix[i] = 0xFF
	}
	for y := 0; y < modules; y++ {
		for x := 0; x < modules; x++ {
			if c, _, _, _ := code.At(x, y).RGBA(); c != 0 {
				continue
			}
			px, py := (x+qrQuietZone)*qrModulePixels, (y+qrQuietZone)*qrModulePixels
			for dy := 0; dy < qrModulePixels; dy++ {
				for dx := 0; dx < qrModulePixels; dx++ {
					img.SetGray(px+dx, py+dy, color.Gray{})
				}
			}
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return "", 0, err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), side, nil
}

// code128QuietZone is the blank margin (in modules) scanners need on each
// side of a Code 128 symbol.
const code128QuietZone = 10

// code128Svg draws value as a Code 128 barcode in inline SVG, one unit per
// module, so a till's scanner can read a receipt's invoice number. Nothing
// is fetched; a value Code 128 cannot encode renders nothing.
func code128Svg(value string, _ *raymond.Options) raymond.SafeString {
	if value == "" {
		return ""
	}
	code, err := code128.Encode(value)
	if err != nil {
		return ""
	}
	modules := code.Bounds().Dx()
	width := modules + 2*code128QuietZone
	var bars strings.Builder
	for x := 0; x < modules; {
		if c, _, _, _ := code.At(x, 0).RGBA(); c != 0 {
			x++
			continue
		}
		run := 1
		for x+run < modules {
			if c, _, _, _ := code.At(x+run, 0).RGBA(); c != 0 {
				break
			}
			run++
		}
		fmt.Fprintf(&bars, `<rect x="%d" y="0" width="%d" height="40"/>`, x+code128QuietZone, run)
		x += run
	}
	return raymond.SafeString(fmt.Sprintf(
		`<svg class="barcode" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 40" width="%d" height="40" role="img" aria-label="%s" shape-rendering="crispEdges">%s</svg>`,
		width, width, html.EscapeString(value), bars.String()))
}

func barcode(value string, barcodeType string, _ *raymond.Options) raymond.SafeString {
	escapedType := html.EscapeString(barcodeType)
	escapedValue := html.EscapeString(value)
	return raymond.SafeString(fmt.Sprintf(
		`<code class="barcode" data-type="%s" data-value="%s">%s</code>`,
		escapedType, escapedValue, escapedValue,
	))
}
