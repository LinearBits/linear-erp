package email

import (
	"bufio"
	"context"
	"mime"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// smtpExchange is what a fake SMTP relay received in one transaction.
type smtpExchange struct {
	mu         sync.Mutex
	mailFrom   string
	recipients []string
	data       string
}

// fakeSMTP is a loopback relay that accepts one message without TLS, which
// the sender permits for loopback hosts only.
func fakeSMTP(t *testing.T) (Config, *smtpExchange) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })
	exchange := &smtpExchange{}

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		reply := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
		reply("220 fake ESMTP")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			command := strings.TrimSpace(line)
			exchange.mu.Lock()
			switch upper := strings.ToUpper(command); {
			case strings.HasPrefix(upper, "EHLO"), strings.HasPrefix(upper, "HELO"):
				reply("250 fake")
			case strings.HasPrefix(upper, "MAIL FROM:"):
				exchange.mailFrom = strings.TrimSpace(command[len("MAIL FROM:"):])
				reply("250 ok")
			case strings.HasPrefix(upper, "RCPT TO:"):
				exchange.recipients = append(exchange.recipients, strings.Trim(strings.TrimSpace(command[len("RCPT TO:"):]), "<>"))
				reply("250 ok")
			case upper == "DATA":
				reply("354 go ahead")
				var data strings.Builder
				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil || dataLine == ".\r\n" {
						break
					}
					data.WriteString(dataLine)
				}
				exchange.data = data.String()
				reply("250 queued")
			case upper == "QUIT":
				reply("221 bye")
				exchange.mu.Unlock()
				return
			default:
				reply("250 ok")
			}
			exchange.mu.Unlock()
		}
	}()

	_, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ := strconv.Atoi(portText)
	return Config{Host: "127.0.0.1", Port: port, From: "ERP <no-reply@erp.example>"}, exchange
}

func (e *smtpExchange) message(t *testing.T) *mail.Message {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	parsed, err := mail.ReadMessage(strings.NewReader(e.data))
	if err != nil {
		t.Fatalf("relay received an unparseable message: %v\n%s", err, e.data)
	}
	return parsed
}

func TestSMTPSendMessageDeliversToEveryRecipient(t *testing.T) {
	cfg, exchange := fakeSMTP(t)
	subject := "تأكيد الطلب رقم ١٠٠"
	messageID, err := NewService(NewSender(cfg)).SendMessage(context.Background(), Message{
		To: []string{"a@example.com", "b@example.com"}, Cc: []string{"c@example.com"}, Bcc: []string{"d@example.com"},
		Subject: subject, Text: "plain", HTML: "<p>rich</p>",
	})
	if err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	parsed := exchange.message(t)

	exchange.mu.Lock()
	gotFrom, gotRecipients := exchange.mailFrom, strings.Join(exchange.recipients, ",")
	exchange.mu.Unlock()
	if !strings.HasPrefix(gotFrom, "<no-reply@erp.example>") {
		t.Fatalf("MAIL FROM = %q, want the bare sender address", gotFrom)
	}
	if gotRecipients != "a@example.com,b@example.com,c@example.com,d@example.com" {
		t.Fatalf("RCPT TO = %q, want every to, cc and bcc address", gotRecipients)
	}
	if messageID == "" || parsed.Header.Get("Message-Id") != messageID || !strings.HasSuffix(messageID, "@erp.example>") {
		t.Fatalf("message id = %q, header = %q", messageID, parsed.Header.Get("Message-Id"))
	}
	if decoded, _ := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject")); decoded != subject {
		t.Fatalf("subject = %q", decoded)
	}
	if strings.Contains(strings.ToLower(parsed.Header.Get("To")+parsed.Header.Get("Cc")), "d@example.com") || parsed.Header.Get("Bcc") != "" {
		t.Fatal("the bcc recipient must not appear in the headers")
	}
}

// Send is what password resets and invitations use: it must keep working and
// now encodes a non-ASCII subject.
func TestSMTPSendEncodesTheSubject(t *testing.T) {
	cfg, exchange := fakeSMTP(t)
	if err := NewSender(cfg).Send(context.Background(), "user@example.com", "إعادة تعيين كلمة المرور", "<p>مرحبا</p>"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	parsed := exchange.message(t)
	raw := parsed.Header.Get("Subject")
	if decoded, _ := new(mime.WordDecoder).DecodeHeader(raw); !strings.HasPrefix(raw, "=?utf-8?") || decoded != "إعادة تعيين كلمة المرور" {
		t.Fatalf("subject header = %q", raw)
	}
	if parsed.Header.Get("To") != "user@example.com" || !strings.HasPrefix(parsed.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("headers = %v", parsed.Header)
	}
}
