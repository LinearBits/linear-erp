package documents

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestQRTextSaysWhatTheTillsReceiptsSay(t *testing.T) {
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.FixedZone("Cairo", 2*3600))
	// The same as hardware.test.ts of the till expects.
	const want = "AQxBbCBOb29yIENhZmUCDzMxMDEyMzQ1NjcwMDAwMwMUMjAyNi0xMi0wNVQxMDowMDowMFoEBjE1LjUwMAUFMi4wMDA="
	if got := QRText(" Al Noor Cafe", "310123456700003", at, "15.500", "2.000"); got != want {
		t.Fatalf("got %s", got)
	}
	if QRText("Al Noor Cafe", " ", at, "15.500", "2.000") != "" {
		t.Fatal("a seller without a tax number has a code")
	}
	raw, _ := base64.StdEncoding.DecodeString(QRText(strings.Repeat("ش", 200), "3", at, "1", "0"))
	if raw[1] != 254 || !strings.HasPrefix(string(raw[2:]), strings.Repeat("ش", 127)) {
		t.Fatalf("a long name is cut to %d bytes", raw[1])
	}
}

func TestPDFDrawsTheCodeBesideTheTotals(t *testing.T) {
	d := invoice(4)
	plain, err := d.PDF()
	if err != nil {
		t.Fatal(err)
	}
	d.QR = QRText("Nile Coffee", "312-445-678", time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC), "1425.00", "175.00")
	coded, err := d.PDF()
	if err != nil {
		t.Fatal(err)
	}
	if len(coded) <= len(plain) {
		t.Fatal("no code was drawn")
	}
	// It keeps to one page with the sums, and the notes start below it.
	for lines := 10; lines < 40; lines++ {
		long := invoice(lines)
		long.QR = d.QR
		pages := render(t, long)
		for _, page := range pages {
			if strings.Contains(page, "Subtotal") != strings.Contains(page, "EGP 1,425.00") {
				t.Fatalf("%d lines part the sums", lines)
			}
		}
	}
	d.QR = strings.Repeat("x", 4000)
	if unfit := render(t, d); !strings.Contains(unfit[0], "EGP 1,425.00") {
		t.Fatal("a code that holds too much costs the document")
	}
}
