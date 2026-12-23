package documents

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/storage"
)

func invoice(lines int) *Document {
	d := &Document{
		Title: "Invoice", Number: "INV-0042",
		Seller: SellerParty(map[string]any{
			"name": "Nile Coffee", "legal_name": "شركة النيل للقهوة ش.م.م", "address": "12 Market Street", "city": "Cairo", "country": "Egypt",
			"phone": "+20 2 5555 0100", "email": "billing@nile.example", "tax_id": "312-445-678", "registration_number": "88210",
		}),
		Parties: []Party{CustomerParty("Bill to", map[string]any{"customer_name": "مطعم الأصدقاء"}, map[string]any{
			"billing_address": "٤٥ شارع الجمهورية، الدور 3", "billing_city": "الإسكندرية", "tax_id": "900-1",
		})},
		Facts: []Fact{{"Date", "2 Dec 2026"}, {"Due", "1 Jan 2027"}},
		Lines: Table{Columns: []Column{{Title: "Item"}, {Title: "Qty", Number: true}, {Title: "Unit price", Number: true}, {Title: "Amount", Number: true}}},
		Totals: []Total{
			{Label: "Subtotal", Amount: "EGP 1,250.00"}, {Label: "Tax 14%", Amount: "EGP 175.00"}, {Label: "Total", Amount: "EGP 1,425.00", Strong: true},
		},
		Sections: []Section{
			{"Notes", "Deliver to the side door before 10:00."},
			{"Terms", "الدفع خلال 30 يومًا من تاريخ الفاتورة، وتضاف غرامة تأخير بنسبة 2% عن كل شهر. البضاعة المباعة لا ترد ولا تستبدل بعد 14 يومًا من الاستلام."},
		},
		Footer: "Thank you for your business",
	}
	names := []string{"Espresso beans 1 kg", "قهوة تركية محوجة 250 جم", "Charger شاحن 20 واط (أبيض)", "Paper cups, double wall, 8 oz, box of 500 with matching lids and sleeves, kraft brown"}
	for i := range lines {
		d.Lines.Rows = append(d.Lines.Rows, Row{Cells: []Cell{
			{Text: names[i%len(names)], Detail: fmt.Sprintf("SKU-%03d", i+1)}, {Text: strconv.Itoa(i + 1)}, {Text: "EGP 12.50"}, {Text: Amount("EGP", 12.5*float64(i+1), 2)},
		}})
	}
	return d
}

func render(t *testing.T, d *Document) []string {
	t.Helper()
	data, err := d.PDF()
	if err != nil {
		t.Fatal(err)
	}
	return readPages(t, data)
}

func TestPDFShowsWhatTheDocumentSays(t *testing.T) {
	d := invoice(4)
	d.Mark = "Draft"
	pages := render(t, d)
	if len(pages) != 1 {
		t.Fatalf("a short invoice takes %d pages", len(pages))
	}
	for _, want := range []string{
		"Nile Coffee", "شركة النيل للقهوة", "Tax ID: 312-445-678", "Reg. No: 88210", "INV-0042", "Draft", "2 Dec 2026",
		"مطعم الأصدقاء", "Tax ID: 900-1", "Espresso beans 1 kg", "SKU-004", "EGP 50.00",
		"EGP 1,250.00", "Tax 14%", "EGP 175.00", "EGP 1,425.00", "Deliver to the side door before 10:00.", "Thank you for your business", "Page 1 of 1",
	} {
		if !strings.Contains(pages[0], want) {
			t.Errorf("the paper lacks %q", want)
		}
	}
}

func TestPDFIsTheSameEveryTime(t *testing.T) {
	first, err := invoice(30).PDF()
	if err != nil {
		t.Fatal(err)
	}
	second, err := invoice(30).PDF()
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("the same document gave other bytes (%v)", err)
	}
}

// A long document repeats its headings, prints each row once, and keeps its
// sums together.
func TestPDFBreaksPagesBetweenRows(t *testing.T) {
	const rows = 137
	pages := render(t, invoice(rows))
	if len(pages) < 4 {
		t.Fatalf("%d rows took %d pages", rows, len(pages))
	}
	all := strings.Join(pages, "\n")
	for i := 1; i <= rows; i++ {
		if n := strings.Count(all, fmt.Sprintf("SKU-%03d", i)); n != 1 {
			t.Fatalf("row %d is printed %d times", i, n)
		}
	}
	for i, page := range pages {
		if strings.Contains(page, "SKU-") && !strings.Contains(page, "Unit price") {
			t.Errorf("page %d has rows without headings", i+1)
		}
		if want := fmt.Sprintf("Page %d of %d", i+1, len(pages)); !strings.Contains(page, want) {
			t.Errorf("page %d lacks %q", i+1, want)
		}
	}
	sums := pages[slices.IndexFunc(pages, func(p string) bool { return strings.Contains(p, "Subtotal") })]
	for _, want := range []string{"EGP 1,250.00", "EGP 175.00", "EGP 1,425.00"} {
		if !strings.Contains(sums, want) {
			t.Errorf("the sums are parted: their page lacks %q", want)
		}
	}
}

// Wherever the last row falls on the page, the sums stay on one page.
func TestPDFNeverPartsTheSums(t *testing.T) {
	for rows := 8; rows < 32; rows++ {
		for _, page := range render(t, invoice(rows)) {
			if strings.Contains(page, "EGP 1,250.00") != strings.Contains(page, "EGP 1,425.00") {
				t.Fatalf("with %d rows the total is on another page than the subtotal", rows)
			}
		}
	}
}

func TestPDFCarriesARowTallerThanAPageOver(t *testing.T) {
	d := invoice(1)
	words := make([]string, 4000)
	for i := range words {
		words[i] = fmt.Sprintf("w%04d", i)
	}
	d.Lines.Rows[0].Cells[0].Text = strings.Join(words, " ")
	d.Lines.Rows = append(d.Lines.Rows, Row{Cells: []Cell{{Text: "the next row"}, {}, {}, {}}})
	all := strings.Join(render(t, d), "\n")
	for _, word := range words {
		if strings.Count(all, word) != 1 {
			t.Fatalf("%s is printed %d times", word, strings.Count(all, word))
		}
	}
	if !strings.Contains(all, "the next row") {
		t.Error("the row after it is lost")
	}
}

func TestPDFWithoutLinesSaysSo(t *testing.T) {
	d := invoice(0)
	d.Lines.Empty = "No lines on this document."
	if page := render(t, d)[0]; !strings.Contains(page, "No lines on this document.") {
		t.Error("an empty table is blank")
	}
}

func TestPDFDrawsTheLogoAndLivesWithoutABrokenOne(t *testing.T) {
	picture := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	picture.Set(3, 3, color.NRGBA{R: 200, A: 120})
	var file bytes.Buffer
	if err := png.Encode(&file, picture); err != nil {
		t.Fatal(err)
	}
	d := invoice(1)
	d.Logo = file.Bytes()
	data, err := d.PDF()
	if err != nil || !bytes.Contains(data, []byte("/Subtype /Image /Width 40 /Height 20")) || !bytes.Contains(data, []byte("/SMask")) {
		t.Fatalf("the logo is not in the file (%v)", err)
	}
	for _, broken := range [][]byte{[]byte("<svg onload=alert(1)>"), file.Bytes()[:60]} {
		d.Logo = broken
		if data, err = d.PDF(); err != nil || bytes.Contains(data, []byte("/Subtype /Image")) {
			t.Fatalf("a broken logo: %v", err)
		}
	}
}

func TestLogosReadOnlyTheTenantsOwnUploads(t *testing.T) {
	files := storage.NewLocalStorage(t.TempDir())
	const key = "t1/c1/0b2f6a52-5d0c-4a3e-9b57-2f7a1f1f0c11.png"
	if err := files.Upload(t.Context(), key, strings.NewReader("picture"), "image/png"); err != nil {
		t.Fatal(err)
	}
	logos := &Logos{files: files}
	for address, found := range map[string]bool{
		publicFilesPath + key + "?sig=abc":                    true,
		"https://api.example.com" + publicFilesPath + key:     true,
		"https://elsewhere.example/logo.png":                  false,
		publicFilesPath + strings.Replace(key, "t1", "t2", 1): false,
		publicFilesPath + "../" + key:                         false,
		"default:logo/circle-teal":                            false,
		"":                                                    false,
	} {
		if got := logos.Of(t.Context(), "t1", address); (string(got) == "picture") != found {
			t.Errorf("logo at %q = %q", address, got)
		}
	}
	if got := logos.Of(t.Context(), "t2", publicFilesPath+key); got != nil {
		t.Error("another tenant's logo was read")
	}
}

func TestHTMLShowsTheSameAndEscapes(t *testing.T) {
	d := invoice(2)
	d.Lines.Rows[0].Cells[0].Text = "Beans <script>"
	html, err := d.HTML(Email{Intro: "Your invoice is attached.", Totals: []Total{{Label: "Balance due", Amount: "EGP 25.00", Strong: true}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Your invoice is attached.", "Nile Coffee", "Tax ID: 312-445-678", "Tax ID: 900-1", "Invoice INV-0042", "Beans &lt;script&gt;",
		"EGP 1,425.00", "Balance due", "EGP 25.00", "الدفع خلال 30", "Thank you for your business",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the email lacks %q", want)
		}
	}
	if strings.Contains(html, "<script>") {
		t.Error("the email is not escaped")
	}
}

func TestHTMLCarriesTheLinkItIsGiven(t *testing.T) {
	doc := invoice(1)
	without, err := doc.HTML(Email{Intro: "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(without, "<a ") {
		t.Error("an email without a link shows one")
	}
	mail := Email{Until: "This link works until 2 Jan 2027."}
	mail.Button.Label, mail.Button.URL = "View online", "https://shop.example.com/erp/shared#abc"
	with, err := doc.HTML(mail)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`href="https://shop.example.com/erp/shared#abc"`, ">View online</a>", "This link works until 2 Jan 2027."} {
		if !strings.Contains(with, want) {
			t.Errorf("the email lacks %q", want)
		}
	}
}

func TestDay(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value any
		want  string
	}{
		{time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), "2 Dec 2026"},
		{time.Date(2026, 12, 2, 23, 30, 0, 0, time.UTC), "3 Dec 2026"},
		{"2026-11-09", "9 Nov 2026"},
		{"soon", "soon"},
		{nil, ""},
	} {
		if got := Day(tc.value, cairo); got != tc.want {
			t.Errorf("Day(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestFileName(t *testing.T) {
	if got := (&Document{Title: "Invoice", Number: `A/1\"2`}).FileName(); got != "Invoice A-1--2.pdf" {
		t.Errorf("file name = %q", got)
	}
}
