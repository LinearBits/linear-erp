// Package documents is the one model of the papers a business sends (a
// quotation, an order, an invoice, a credit note, a statement, a purchase
// order) and its two renderings: the PDF kept, attached and downloaded, and the
// HTML of the email that carries it. A module fills a Document from its record;
// both renderings show the same lines and totals.
package documents

import (
	"strconv"
	"strings"
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/pkg/money"
	"github.com/LinearBits/linear-erp/internal/pkg/postal"
	"github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/mailqueue"
)

// ContentType is the media type of a rendered PDF.
const ContentType = "application/pdf"

// Document is a paper as its reader sees it: every value is already worded and
// formatted.
type Document struct {
	Title  string `json:"title"`
	Number string `json:"number"`
	// Mark says what the paper is not: "Draft", "Cancelled".
	Mark string `json:"mark,omitempty"`
	// Logo is the seller's logo (PNG or JPEG), when it is stored here.
	Logo    []byte  `json:"-"`
	Seller  Party   `json:"seller"`
	Parties []Party `json:"parties,omitempty"`
	Facts   []Fact  `json:"facts,omitempty"`
	Lines   Table   `json:"lines"`
	Totals  []Total `json:"totals,omitempty"`
	// QR is the text of the code beside the totals (QRText); blank prints none.
	QR string `json:"qr,omitempty"`
	// After are tables below the totals (a statement's ageing).
	After    []Table   `json:"after,omitempty"`
	Sections []Section `json:"sections,omitempty"`
	Footer   string    `json:"footer,omitempty"`
}

// Party is a business or person on the paper. Label says who they are to it
// ("Bill to"); the seller has none.
type Party struct {
	Label   string   `json:"label,omitempty"`
	Name    string   `json:"name"`
	Details []string `json:"details,omitempty"`
	// Email is where the seller reads its mail. It is not printed.
	Email string `json:"-"`
}

// Fact is one labelled value beside the title: the date, what it falls due.
type Fact struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Table is a list of rows under headings.
type Table struct {
	Columns []Column `json:"columns"`
	Rows    []Row    `json:"rows"`
	// Empty is said in place of the rows when there are none.
	Empty string `json:"empty,omitempty"`
}

// Column is a table heading; a Number column is set flush right.
type Column struct {
	Title  string `json:"title"`
	Number bool   `json:"number,omitempty"`
}

// Row is a table row; a Strong one is a result (a closing balance).
type Row struct {
	Cells  []Cell `json:"cells"`
	Strong bool   `json:"strong,omitempty"`
}

// Cell is a value with an optional smaller second line.
type Cell struct {
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
}

// Total is one line of the sums; a Strong one is a result.
type Total struct {
	Label  string `json:"label"`
	Amount string `json:"amount"`
	Strong bool   `json:"strong,omitempty"`
}

// Section is a titled text: notes, terms.
type Section struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// SellerParty is the company's own block: its name, its registered name when it
// trades under another, how to reach it, and the tax and registration numbers a
// tax invoice must carry.
func SellerParty(company map[string]any) Party {
	field := fieldOf(company)
	p := Party{Name: field("name")}
	if legal := field("legal_name"); p.Name == "" {
		p.Name = legal
	} else if legal != p.Name {
		p.add(legal)
	}
	p.add(postal.Of(company))
	p.add(joined(field("phone"), field("email")))
	p.add(field("website"))
	p.addNumbers(field)
	p.Email = mailqueue.ValidAddress(field("email"))
	return p
}

// VendorFields are what VendorParty prints of a supplier's record.
var VendorFields = []string{
	"legal_name", "name", "address", "city", "state", "postal_code", "country", "phone", "email", "tax_id", "registration_number",
}

// VendorParty is a supplier's block.
func VendorParty(label string, vendor map[string]any) Party {
	field := fieldOf(vendor)
	p := Party{Label: label, Name: firstOf(field("legal_name"), field("name"))}
	p.add(postal.Of(vendor))
	p.add(joined(field("phone"), field("email")))
	p.addNumbers(field)
	return p
}

// CustomerFields are what CustomerParty prints of a customer's record.
var CustomerFields = []string{
	"full_name", "billing_address", "address", "billing_city", "shipping_city", "billing_country", "phone", "email", "tax_id", "registration_number",
}

// CustomerParty is the customer's block. What the document recorded about them
// wins over the customer record, which may have moved on; either may be nil.
func CustomerParty(label string, doc, customer map[string]any) Party {
	onDoc, known := fieldOf(doc), fieldOf(customer)
	p := Party{Label: label, Name: firstOf(onDoc("customer_name"), known("full_name"), "Customer")}
	if address := onDoc("customer_address"); address != "" {
		p.add(address)
	} else {
		p.add(firstOf(known("billing_address"), known("address")))
		p.add(joinedBy(", ", firstOf(known("billing_city"), known("shipping_city")), known("billing_country")))
	}
	p.add(joined(firstOf(onDoc("customer_phone"), known("phone")), firstOf(onDoc("customer_email"), known("email"))))
	p.addNumbers(known)
	return p
}

func (p *Party) add(line string) {
	if line = strings.TrimSpace(line); line != "" {
		p.Details = append(p.Details, line)
	}
}

func (p *Party) addNumbers(field func(string) string) {
	if id := field("tax_id"); id != "" {
		p.add("Tax ID: " + id)
	}
	if reg := field("registration_number"); reg != "" {
		p.add("Reg. No: " + reg)
	}
}

func fieldOf(record map[string]any) func(string) string {
	return func(key string) string { return strings.TrimSpace(conv.AsString(record[key])) }
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func joined(values ...string) string { return joinedBy(" · ", values...) }

func joinedBy(sep string, values ...string) string {
	kept := values[:0:0]
	for _, v := range values {
		if v != "" {
			kept = append(kept, v)
		}
	}
	return strings.Join(kept, sep)
}

// Amount writes v with its currency and that currency's decimals: "EGP 1,250.00".
func Amount(currency string, v float64, decimals int) string {
	return strings.TrimSpace(currency + " " + money.Text(v, decimals))
}

// Quantity writes v without trailing zeros, and its unit when it has one to
// say.
func Quantity(v float64, unit string) string {
	if unit = strings.TrimSpace(unit); unit == "unit" {
		unit = ""
	}
	return strings.TrimSpace(strconv.FormatFloat(v, 'f', -1, 64) + " " + unit)
}

// Day writes a stored date or moment as the company's calendar day, "2 Jan
// 2006"; a value that is no date is written as it is.
func Day(v any, loc *time.Location) string {
	if t := conv.ToTime(v); !t.IsZero() {
		return companyday.OfDocument(t, loc).Format("2 Jan 2006")
	}
	text, _ := v.(string)
	return strings.TrimSpace(text)
}

// FileName is a name to save the document under: "Invoice INV-0042.pdf".
func (d *Document) FileName() string {
	return SafeFileName(joinedBy(" ", d.Title, d.Number)) + ".pdf"
}

// SafeFileName is name without what a file name cannot hold.
func SafeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < ' ' {
			return '-'
		}
		return r
	}, name)
	return firstOf(name, "Document")
}

// File is a document ready to save, attach or keep. Its content is base64 in
// JSON.
type File struct {
	Name        string `json:"file_name"`
	ContentType string `json:"content_type"`
	Content     []byte `json:"content"`
}

// Attachment is the file as sent with an email.
func (f *File) Attachment() email.Attachment {
	return email.Attachment{Filename: f.Name, ContentType: f.ContentType, Content: f.Content}
}

// File draws the document as a PDF under its own name.
func (d *Document) File() (*File, error) {
	content, err := d.PDF()
	if err != nil {
		return nil, err
	}
	return &File{Name: d.FileName(), ContentType: ContentType, Content: content}, nil
}
