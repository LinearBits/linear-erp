package documents

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestTypstSourceEscapesMarkupInjection(t *testing.T) {
	d := invoice(2)
	d.Lines.Rows[0].Cells[0].Text = `Widget #eval("1+1") #read("/etc/passwd") "quoted" \ backslash`
	src, err := d.TypstSource()
	if err != nil {
		t.Fatalf("TypstSource: %v", err)
	}
	if !strings.HasPrefix(src, `#let doc = json(bytes("`) {
		t.Fatalf("unexpected source header: %.40s", src)
	}
	if strings.Contains(src, `#eval("1+1")`) {
		t.Fatalf("unescaped Typst string reached source: %s", src[:300])
	}
}

func TestPDFWithTypstCompilesUnicodeAndArabicInvoice(t *testing.T) {
	if !TypstAvailable() {
		t.Skip("typst CLI not installed on PATH")
	}
	d := invoice(6)
	d.Mark = "Draft"
	pdf, err := d.PDFWithTypst(context.Background())
	if err != nil {
		t.Fatalf("PDFWithTypst: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("expected PDF signature, got %q", pdf[:min(16, len(pdf))])
	}
	autoPDF, err := d.PDFAuto(context.Background())
	if err != nil {
		t.Fatalf("PDFAuto: %v", err)
	}
	if !bytes.HasPrefix(autoPDF, []byte("%PDF-")) {
		t.Fatalf("PDFAuto expected PDF signature, got %q", autoPDF[:min(16, len(autoPDF))])
	}
}
