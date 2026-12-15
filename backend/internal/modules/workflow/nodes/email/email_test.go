package email

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// fakeEmail records the messages the node hands to the email service.
type fakeEmail struct {
	unavailable bool
	err         error
	sent        []platformemail.Message
}

func (f *fakeEmail) Available() bool { return !f.unavailable }

func (f *fakeEmail) SendMessage(_ context.Context, message platformemail.Message) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.sent = append(f.sent, message)
	return "<msg-1@erp.example>", nil
}

func testQuota(t *testing.T, limit int) sendQuota {
	t.Helper()
	limiter := resilience.NewInMemoryRateLimiter()
	t.Cleanup(limiter.Stop)
	return sendQuota{limiter: limiter, limit: limit, window: time.Hour}
}

func send(t *testing.T, service nodes.EmailService, in map[string]any) nodes.NodeResult {
	t.Helper()
	return sendWith(t, service, testQuota(t, tenantRecipientsPerHour), "tenant-a", in)
}

func sendWith(t *testing.T, service nodes.EmailService, quota sendQuota, tenantID string, in map[string]any) nodes.NodeResult {
	t.Helper()
	env := nodes.Env{}
	if service != nil {
		env.Email = service
	}
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: tenantID})
	return sendEmail(nodes.NodeContext{Ctx: ctx, Env: env, Inputs: in}, quota)
}

func TestSendEmail(t *testing.T) {
	service := &fakeEmail{}
	res := send(t, service, map[string]any{
		"to": "user@example.com", "subject": "فاتورة جديدة", "html": "<p>Hi</p>", "text": "Hi",
	})
	if res.Error != "" {
		t.Fatalf("err: %s", res.Error)
	}
	if len(service.sent) != 1 {
		t.Fatalf("messages sent = %d, want 1", len(service.sent))
	}
	message := service.sent[0]
	if len(message.To) != 1 || message.To[0] != "user@example.com" || message.Subject != "فاتورة جديدة" ||
		message.HTML != "<p>Hi</p>" || message.Text != "Hi" {
		t.Fatalf("message = %+v", message)
	}
	if res.Outputs["messageId"] != "<msg-1@erp.example>" || res.Outputs["recipients"] != float64(1) || res.Cost != sendCost {
		t.Fatalf("outputs = %v cost=%d, want the provider's message id", res.Outputs, res.Cost)
	}
	if _, has := res.Outputs["error"]; has {
		t.Fatal("a successful send must not carry an error output")
	}
}

// Several recipients go out as one message; the senders used to reject the
// comma-joined string the node passed them.
func TestSendEmailToSeveralRecipients(t *testing.T) {
	tests := []struct {
		name   string
		in     map[string]any
		wantTo []string
		wantCc []string
		wantBc []string
	}{
		{"comma-separated", map[string]any{"to": "a@x.com, b@y.com,c@z.com"}, []string{"a@x.com", "b@y.com", "c@z.com"}, nil, nil},
		{"semicolons and a trailing separator", map[string]any{"to": "a@x.com; b@y.com;"}, []string{"a@x.com", "b@y.com"}, nil, nil},
		{"array", map[string]any{"to": []any{"a@x.com", "b@y.com"}}, []string{"a@x.com", "b@y.com"}, nil, nil},
		{"JSON array text", map[string]any{"to": `["a@x.com","b@y.com"]`}, []string{"a@x.com", "b@y.com"}, nil, nil},
		{"display names are dropped", map[string]any{"to": `"Smith, Ann" <a@x.com>, Bob <b@y.com>`}, []string{"a@x.com", "b@y.com"}, nil, nil},
		{"duplicates are sent once", map[string]any{"to": "a@x.com, A@X.com"}, []string{"a@x.com"}, nil, nil},
		{"cc and bcc", map[string]any{"to": "a@x.com", "cc": "c@x.com", "bcc": []any{"d@x.com", "e@x.com"}},
			[]string{"a@x.com"}, []string{"c@x.com"}, []string{"d@x.com", "e@x.com"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeEmail{}
			tc.in["subject"], tc.in["text"] = "s", "body"
			res := send(t, service, tc.in)
			if res.Error != "" || len(service.sent) != 1 {
				t.Fatalf("error=%q messages=%d", res.Error, len(service.sent))
			}
			got := service.sent[0]
			if strings.Join(got.To, "|") != strings.Join(tc.wantTo, "|") ||
				strings.Join(got.Cc, "|") != strings.Join(tc.wantCc, "|") ||
				strings.Join(got.Bcc, "|") != strings.Join(tc.wantBc, "|") {
				t.Fatalf("to=%v cc=%v bcc=%v", got.To, got.Cc, got.Bcc)
			}
			want := float64(len(tc.wantTo) + len(tc.wantCc) + len(tc.wantBc))
			if res.Outputs["recipients"] != want {
				t.Fatalf("recipients = %v, want %v", res.Outputs["recipients"], want)
			}
		})
	}
}

// A message that did not go out must fail the node.
func TestSendEmailFailures(t *testing.T) {
	valid := func() map[string]any {
		return map[string]any{"to": "u@e.com", "subject": "s", "html": "x"}
	}
	t.Run("email is not configured", func(t *testing.T) {
		service := &fakeEmail{unavailable: true}
		res := send(t, service, valid())
		if !strings.Contains(res.Error, "not configured") || len(service.sent) != 0 || len(res.Outputs) != 0 {
			t.Fatalf("unconfigured email must fail the node: error=%q outputs=%v", res.Error, res.Outputs)
		}
	})
	t.Run("no email service", func(t *testing.T) {
		if res := send(t, nil, valid()); !strings.Contains(res.Error, "not configured") {
			t.Fatalf("error = %q", res.Error)
		}
	})
	t.Run("the service reports an error", func(t *testing.T) {
		res := send(t, &fakeEmail{err: errors.New("550 mailbox unavailable")}, valid())
		if res.Error != "Email was not sent: 550 mailbox unavailable" || len(res.Outputs) != 0 {
			t.Fatalf("a send error must fail the node: error=%q outputs=%v", res.Error, res.Outputs)
		}
	})
	t.Run("the real service without a backend", func(t *testing.T) {
		service := platformemail.NewService(platformemail.NewDeliverer(platformemail.Config{}))
		if res := send(t, service, valid()); !strings.Contains(res.Error, "not configured") {
			t.Fatalf("error = %q", res.Error)
		}
	})
}

func TestSendEmailRejectsBadInputs(t *testing.T) {
	many := make([]any, maxEmailRecipients)
	for i := range many {
		many[i] = "user" + strings.Repeat("x", i) + "@example.com"
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, maxAttachmentBytes+1))
	tests := []struct {
		name    string
		in      map[string]any
		wantErr string
	}{
		{"missing to", map[string]any{"subject": "s", "html": "x"}, "'to' and 'subject' are required"},
		{"missing subject", map[string]any{"to": "a@x.com", "html": "x"}, "'to' and 'subject' are required"},
		{"missing body", map[string]any{"to": "a@x.com", "subject": "s"}, "At least one of 'html' or 'text'"},
		{"invalid address", map[string]any{"to": "not-an-address", "subject": "s", "html": "x"}, "'to' contains an invalid email address"},
		{"invalid cc", map[string]any{"to": "a@x.com", "cc": "nope", "subject": "s", "html": "x"}, "'cc' contains an invalid email address"},
		{"header injection in an address", map[string]any{"to": "a@x.com\r\nBcc: evil@x.com", "subject": "s", "html": "x"}, "'to' contains an invalid email address"},
		{"header injection in the subject", map[string]any{"to": "a@x.com", "subject": "s\r\nBcc: evil@x.com", "html": "x"}, "'subject' must be a single line"},
		{"too many recipients", map[string]any{"to": many, "cc": "one-more@example.com", "subject": "s", "html": "x"}, "too many recipients (51)"},
		{"two reply-to addresses", map[string]any{"to": "a@x.com", "replyTo": "b@x.com, c@x.com", "subject": "s", "html": "x"}, "'replyTo' takes a single address"},
		{"unknown template", map[string]any{"to": "a@x.com", "subject": "s", "html": "x", "template": "fancy"}, `unknown template "fancy"`},
		{"attachment without data", map[string]any{"to": "a@x.com", "subject": "s", "html": "x", "attachments": []any{map[string]any{"filename": "a.txt"}}}, "attachment 1 has no valid base64 'data'"},
		{"attachment that is not base64", map[string]any{"to": "a@x.com", "subject": "s", "html": "x", "attachments": []any{map[string]any{"data": "###"}}}, "attachment 1 has no valid base64 'data'"},
		{"attachments too large", map[string]any{"to": "a@x.com", "subject": "s", "html": "x", "attachments": []any{map[string]any{"data": big}}}, "larger than 10 MB"},
		{"attachments of the wrong shape", map[string]any{"to": "a@x.com", "subject": "s", "html": "x", "attachments": float64(3)}, "'attachments' must be a list"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeEmail{}
			res := send(t, service, tc.in)
			if !strings.Contains(res.Error, tc.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", res.Error, tc.wantErr)
			}
			if len(service.sent) != 0 {
				t.Fatal("an invalid message was handed to the email service")
			}
		})
	}
}

func TestSendEmailBodiesTemplateAndAttachments(t *testing.T) {
	service := &fakeEmail{}
	pdf := []byte("%PDF-1.7 fake")
	res := send(t, service, map[string]any{
		"to": "a@x.com", "replyTo": "Sales <sales@x.com>", "subject": "Report",
		"text": "Total: 1 < 2", "template": "branded",
		"attachments": []any{
			map[string]any{"filename": "report.pdf", "mimeType": "application/pdf", "data": base64.StdEncoding.EncodeToString(pdf)},
			map[string]any{"mimeType": "text/csv", "data": base64.StdEncoding.EncodeToString([]byte("a,b"))},
		},
	})
	if res.Error != "" {
		t.Fatalf("err: %s", res.Error)
	}
	message := service.sent[0]
	if message.ReplyTo != "sales@x.com" || message.Text != "Total: 1 < 2" {
		t.Fatalf("message = %+v", message)
	}
	if !strings.Contains(message.HTML, "Total: 1 &lt; 2") || !strings.Contains(message.HTML, "<html") {
		t.Fatalf("the branded template must wrap the escaped text in the platform layout: %.120q", message.HTML)
	}
	if len(message.Attachments) != 2 || message.Attachments[0].Filename != "report.pdf" ||
		string(message.Attachments[0].Content) != string(pdf) || message.Attachments[0].ContentType != "application/pdf" {
		t.Fatalf("attachments = %+v", message.Attachments)
	}
	if !strings.HasPrefix(message.Attachments[1].Filename, "attachment-2") {
		t.Fatalf("an unnamed attachment gets a default name, got %q", message.Attachments[1].Filename)
	}

	service = &fakeEmail{}
	send(t, service, map[string]any{"to": "a@x.com", "subject": "s", "text": "plain only"})
	if got := service.sent[0]; got.HTML != "" || got.Text != "plain only" {
		t.Fatalf("a text-only message must stay text: %+v", got)
	}
}

func TestSendEmailTenantLimit(t *testing.T) {
	service := &fakeEmail{}
	quota := testQuota(t, 3)
	in := func(to string) map[string]any { return map[string]any{"to": to, "subject": "s", "text": "x"} }

	if res := sendWith(t, service, quota, "tenant-a", in("a@x.com, b@x.com")); res.Error != "" {
		t.Fatalf("inside the allowance: %s", res.Error)
	}
	res := sendWith(t, service, quota, "tenant-a", in("c@x.com, d@x.com"))
	if !strings.Contains(res.Error, "email send limit reached") || len(service.sent) != 1 {
		t.Fatalf("over the allowance: error=%q messages=%d", res.Error, len(service.sent))
	}
	if res := sendWith(t, service, quota, "tenant-b", in("a@x.com")); res.Error != "" {
		t.Fatalf("another tenant has its own allowance: %s", res.Error)
	}
}

func TestRegistered(t *testing.T) {
	for _, nt := range []nodes.NodeType{sendEmailType} {
		if _, ok := nodes.Default.Create(nt.ID); !ok {
			t.Fatalf("%s not registered", nt.ID)
		}
		if problems := nt.Lint(); len(problems) > 0 {
			t.Fatalf("%s metadata: %v", nt.ID, problems)
		}
	}
}
