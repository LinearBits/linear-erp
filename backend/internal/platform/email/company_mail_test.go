package email

import (
	"errors"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestCompanyMailRendersBothBodies(t *testing.T) {
	html, text, err := CompanyMail{
		Company: "Nile <Repairs>", Heading: "TKT-000001: Till drawer", Intro: []string{"Hello Mona,"},
		Details: []MailDetail{{Label: "When", Value: "Mon 4 Jan"}},
		Message: "Fixed.\n<script>alert(1)</script>",
		Tables: []MailTable{{
			Title:   "Who owes",
			Columns: []MailColumn{{Label: "Customer"}, {Label: "Owed", Numeric: true}},
			Rows:    []MailRow{{Cells: []string{"Mona", "12.50"}}, {Cells: []string{"Total", "12.50"}, Strong: true}},
			Note:    "2 rows",
		}},
		Button: MailButton{Label: "Change it", URL: "https://example.test/b?t=1&x=2"},
		Footer: []string{"Sent for Nile Repairs"},
	}.Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Nile &lt;Repairs&gt;", "&lt;script&gt;", `href="https://example.test/b?t=1&amp;x=2"`, "text-align:right", "2 rows", "Who owes</h2>"} {
		if !strings.Contains(html, want) {
			t.Errorf("html is missing %q", want)
		}
	}
	if strings.Contains(html, "<script>") {
		t.Error("the message is not escaped")
	}
	for _, want := range []string{"Hello Mona,", "When: Mon 4 Jan", "Fixed.\n<script>", "Who owes\n\nCustomer | Owed\nMona | 12.50", "Change it: https://example.test/b?t=1&x=2"} {
		if !strings.Contains(text, want) {
			t.Errorf("text is missing %q in:\n%s", want, text)
		}
	}
}

// A message with marks is sent as the HTML made of it, the button of the HTML
// may go through an address that counts, and the text keeps the real one.
func TestCompanyMailWithAFormattedMessage(t *testing.T) {
	mail := CompanyMail{
		Company: "Nile", Heading: "Spring", Message: "Big sale", MessageHTML: `<p><strong>Big</strong> sale</p>`,
		Button:    MailButton{Label: "See", URL: "https://nile.example/spring"},
		ButtonVia: "https://erp.example/l/1?a=1&b=2", Pixel: "https://erp.example/o/1",
	}
	html, text, err := mail.Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`line-height:1.6;word-break:break-word"><p><strong>Big</strong> sale</p></div>`,
		`<a href="https://erp.example/l/1?a=1&amp;b=2" style="display:inline-block`,
		`<img src="https://erp.example/o/1" width="1" height="1" alt=""`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("html is missing %q", want)
		}
	}
	if strings.Contains(html, "https://nile.example/spring") || strings.Contains(html, "pre-wrap") {
		t.Error("the HTML shows the button's own address, or the message twice")
	}
	if !strings.Contains(text, "Big sale\n\nSee: https://nile.example/spring") || strings.Contains(text, "erp.example") {
		t.Errorf("text = %s", text)
	}
	mail.ButtonVia, mail.Pixel = "", ""
	if html, _, _ = mail.Render(); strings.Contains(html, "<img") || !strings.Contains(html, `href="https://nile.example/spring"`) {
		t.Error("a mail that counts nothing has an image, or no button")
	}
}

// A repeated delivery carries the Message-ID of the first, and the company's
// name stands before the configured address.
func TestMessageIdentity(t *testing.T) {
	first, err := newMessageID("LinearBits <no-reply@example.com>", "erp-mail:1:0")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := newMessageID("LinearBits <no-reply@example.com>", "erp-mail:1:0")
	other, _ := newMessageID("LinearBits <no-reply@example.com>", "erp-mail:1:1")
	if first != again || first == other || !strings.HasSuffix(first, "@example.com>") {
		t.Fatalf("message ids: %s, %s, %s", first, again, other)
	}
	raw, err := Message{To: []string{"a@example.com"}, FromName: "Nile Repairs", Subject: "s", Text: "b"}.
		compose("LinearBits <no-reply@example.com>", first, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `From: "Nile Repairs" <no-reply@example.com>`) {
		t.Fatalf("From header:\n%s", raw)
	}
	if err := (Message{To: []string{"a@example.com"}, FromName: "x\r\nBcc: b@example.com", Subject: "s", Text: "b"}).validate(); err == nil {
		t.Fatal("a line break in the sender name was accepted")
	}
}

func TestPermanentErrors(t *testing.T) {
	if !IsPermanent(errors.Join(Permanent(errors.New("no such mailbox")))) || IsPermanent(errors.New("dial timeout")) || Permanent(nil) != nil {
		t.Fatal("IsPermanent does not follow Permanent")
	}
	if !isSMTPRejection(&textproto.Error{Code: 550}) || isSMTPRejection(&textproto.Error{Code: 535}) || isSMTPRejection(&textproto.Error{Code: 451}) {
		t.Fatal("only 550-554 refuses a mail for good")
	}
}
