package documents

import (
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/boombuler/barcode/qr"
)

// QRText is what the QR code of an invoice holds: the seller's name, its tax
// number, the time of issue, the total and the tax, each behind its number and
// its length, in base64. The till's receipts carry the same (escpos.ts,
// encodeZatcaTlvBase64). A seller without a tax number has none.
func QRText(seller, taxID string, issued time.Time, total, tax string) string {
	if strings.TrimSpace(taxID) == "" {
		return ""
	}
	var out []byte
	for i, value := range []string{seller, taxID, issued.UTC().Format(time.RFC3339), total, tax} {
		value = strings.TrimSpace(value)
		for len(value) > 255 {
			_, size := utf8.DecodeLastRuneInString(value)
			value = value[:len(value)-size]
		}
		out = append(append(out, byte(i+1), byte(len(value))), value...)
	}
	return base64.StdEncoding.EncodeToString(out)
}

// qrSide is how wide the code is printed: 3 cm, which a phone reads at arm's
// length.
const qrSide = 85.0

// qr draws the document's code at the left of the totals and returns how far
// down it goes. One that holds too much for a code is left off.
func (p *paper) qr(y float64) float64 {
	if p.doc.QR == "" {
		return y
	}
	code, err := qr.Encode(p.doc.QR, qr.M, qr.Auto)
	if err != nil {
		return y
	}
	count := code.Bounds().Dx()
	module := qrSide / float64(count)
	for row := range count {
		for from := 0; from < count; from++ {
			to := from
			for ; to < count; to++ {
				if level, _, _, _ := code.At(to, row).RGBA(); level != 0 {
					break
				}
			}
			if to > from {
				p.out.fill(margin+float64(from)*module, y+float64(row)*module, float64(to-from)*module, module, rgb{})
				from = to
			}
		}
	}
	return y + qrSide
}
