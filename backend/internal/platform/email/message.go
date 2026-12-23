package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"net/url"
	"strings"
	"time"
)

// ErrNotConfigured is returned by SendMessage when no delivery backend is
// configured. Callers that must know whether mail really left use it; the
// older Send and SendRaw calls skip silently instead.
var ErrNotConfigured = errors.New("email delivery is not configured")

// Message is one outbound email. Addresses are bare ("a@example.com"); at
// least one recipient and one of HTML or Text are required.
type Message struct {
	To  []string
	Cc  []string
	Bcc []string
	// FromName is the name shown as the sender, before the configured sending
	// address: the company the mail is from. Empty keeps the configured name.
	FromName string
	ReplyTo  string
	Subject  string
	HTML     string
	Text     string

	Attachments []Attachment

	// UnsubscribeURL stops mail like this for its reader; mail programs offer
	// it as a button. A message that carries one goes to many people, so it
	// leaves through the company's own mail server or not at all.
	UnsubscribeURL string

	// IdempotencyKey names this delivery. A repeated call with the same key is
	// the same mail: Resend answers it with the first result, and over SMTP it
	// carries the same Message-ID, which mail servers fold into one. Empty makes
	// every call a delivery of its own.
	IdempotencyKey string
}

// Attachment is a file sent with a Message.
type Attachment struct {
	Filename string
	// ContentType defaults to application/octet-stream.
	ContentType string
	Content     []byte
}

// messageDeliverer is implemented by deliverers that send a full Message and
// report the message id the provider assigned.
type messageDeliverer interface {
	SendMessage(ctx context.Context, message Message) (messageID string, err error)
}

// recipients returns every address the message is delivered to.
func (m Message) recipients() []string {
	all := make([]string, 0, len(m.To)+len(m.Cc)+len(m.Bcc))
	all = append(all, m.To...)
	all = append(all, m.Cc...)
	return append(all, m.Bcc...)
}

// validate rejects a message that cannot be sent safely: no recipient, an
// address that is not a single RFC 5322 address, line breaks in a header
// value (header injection), or no body.
func (m Message) validate() error {
	recipients := m.recipients()
	if len(recipients) == 0 {
		return errors.New("email has no recipient")
	}
	addresses := recipients
	if m.ReplyTo != "" {
		addresses = append(addresses, m.ReplyTo)
	}
	for _, address := range addresses {
		parsed, err := mail.ParseAddress(address)
		if err != nil || parsed.Address != address {
			return fmt.Errorf("invalid email address %q", address)
		}
	}
	if strings.ContainsAny(m.Subject+m.FromName, "\r\n") {
		return errors.New("invalid CR/LF in email subject or sender name")
	}
	if m.UnsubscribeURL != "" {
		if u, err := url.Parse(m.UnsubscribeURL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(m.UnsubscribeURL, "<> \r\n") {
			return errors.New("invalid unsubscribe address")
		}
	}
	for _, attachment := range m.Attachments {
		if attachment.Filename == "" || strings.ContainsAny(attachment.Filename+attachment.ContentType, "\r\n") {
			return errors.New("invalid attachment name or content type")
		}
	}
	if m.HTML == "" && m.Text == "" {
		return errors.New("email has no body")
	}
	return nil
}

// from is the From header value: the configured sender under FromName.
func (m Message) from(configured string) string {
	name := strings.TrimSpace(m.FromName)
	if name == "" {
		return configured
	}
	parsed, err := mail.ParseAddress(configured)
	if err != nil {
		return configured
	}
	return (&mail.Address{Name: name, Address: parsed.Address}).String()
}

// newMessageID returns a Message-ID in the sender's domain: the one key
// stands for, or a new one.
func newMessageID(from, key string) (string, error) {
	domain := "localhost"
	if parsed, err := mail.ParseAddress(from); err == nil {
		if _, host, found := strings.Cut(parsed.Address, "@"); found && host != "" {
			domain = host
		}
	}
	if key != "" {
		sum := sha256.Sum256([]byte(key))
		return "<" + hex.EncodeToString(sum[:16]) + "@" + domain + ">", nil
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("generate message id: %w", err)
	}
	return "<" + hex.EncodeToString(random) + "@" + domain + ">", nil
}

// compose renders the message as RFC 5322 text. Non-ASCII subjects are
// RFC 2047 encoded; text bodies are quoted-printable and attachments base64,
// so no line exceeds the SMTP limit. Bcc recipients never appear in a header.
func (m Message) compose(from, messageID string, now time.Time) ([]byte, error) {
	var out bytes.Buffer
	header := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&out, "%s: %s\r\n", name, value)
		}
	}
	header("From", m.from(from))
	header("To", strings.Join(m.To, ", "))
	header("Cc", strings.Join(m.Cc, ", "))
	header("Reply-To", m.ReplyTo)
	header("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", messageID)
	if m.UnsubscribeURL != "" {
		header("List-Unsubscribe", "<"+m.UnsubscribeURL+">")
		header("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	}
	header("MIME-Version", "1.0")

	contentType, body, err := m.body()
	if err != nil {
		return nil, err
	}
	if len(m.Attachments) > 0 {
		contentType, body, err = m.withAttachments(contentType, body)
		if err != nil {
			return nil, err
		}
	}
	for name, values := range contentType {
		header(name, values[0])
	}
	out.WriteString("\r\n")
	out.Write(body)
	return out.Bytes(), nil
}

// body returns the headers and encoded content of the text part: one part
// for a single format, multipart/alternative when both are present.
func (m Message) body() (textproto.MIMEHeader, []byte, error) {
	switch {
	case m.HTML == "":
		return textPart("text/plain", m.Text)
	case m.Text == "":
		return textPart("text/html", m.HTML)
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for _, part := range []struct{ mediaType, content string }{{"text/plain", m.Text}, {"text/html", m.HTML}} {
		partHeader, encoded, err := textPart(part.mediaType, part.content)
		if err != nil {
			return nil, nil, err
		}
		if err := writePart(writer, partHeader, encoded); err != nil {
			return nil, nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, nil, fmt.Errorf("compose email body: %w", err)
	}
	return multipartHeader("alternative", writer.Boundary()), buf.Bytes(), nil
}

// withAttachments wraps the text part and the attachments in multipart/mixed.
func (m Message) withAttachments(bodyHeader textproto.MIMEHeader, body []byte) (textproto.MIMEHeader, []byte, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writePart(writer, bodyHeader, body); err != nil {
		return nil, nil, err
	}
	for _, attachment := range m.Attachments {
		contentType := attachment.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		partHeader := textproto.MIMEHeader{}
		partHeader.Set("Content-Type", contentType)
		partHeader.Set("Content-Transfer-Encoding", "base64")
		partHeader.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": attachment.Filename}))
		if err := writePart(writer, partHeader, base64Lines(attachment.Content)); err != nil {
			return nil, nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, nil, fmt.Errorf("compose email attachments: %w", err)
	}
	return multipartHeader("mixed", writer.Boundary()), buf.Bytes(), nil
}

func multipartHeader(subtype, boundary string) textproto.MIMEHeader {
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", mime.FormatMediaType("multipart/"+subtype, map[string]string{"boundary": boundary}))
	return header
}

func textPart(mediaType, content string) (textproto.MIMEHeader, []byte, error) {
	var buf bytes.Buffer
	writer := quotedprintable.NewWriter(&buf)
	if _, err := writer.Write([]byte(content)); err != nil {
		return nil, nil, fmt.Errorf("encode email body: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, nil, fmt.Errorf("encode email body: %w", err)
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Type", mediaType+"; charset=UTF-8")
	header.Set("Content-Transfer-Encoding", "quoted-printable")
	return header, buf.Bytes(), nil
}

func writePart(writer *multipart.Writer, header textproto.MIMEHeader, content []byte) error {
	part, err := writer.CreatePart(header)
	if err != nil {
		return fmt.Errorf("compose email part: %w", err)
	}
	if _, err := part.Write(content); err != nil {
		return fmt.Errorf("compose email part: %w", err)
	}
	return nil
}

// base64Lines encodes content as base64 in 76-character lines.
func base64Lines(content []byte) []byte {
	const lineLength = 76
	encoded := base64.StdEncoding.EncodeToString(content)
	var out bytes.Buffer
	for len(encoded) > lineLength {
		out.WriteString(encoded[:lineLength])
		out.WriteString("\r\n")
		encoded = encoded[lineLength:]
	}
	out.WriteString(encoded)
	return out.Bytes()
}
