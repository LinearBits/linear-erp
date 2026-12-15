package email

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"mime"
	"net/mail"
	"strings"
	"sync"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
	"github.com/LinearBits/linear-erp/internal/platform/resilience"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

const (
	// maxEmailRecipients bounds one send-email node across to, cc and bcc.
	maxEmailRecipients = 50
	maxAttachments     = 10
	// maxAttachmentBytes bounds the decoded size of all attachments together.
	maxAttachmentBytes = 10 << 20

	// tenantRecipientsPerHour is how many recipients one tenant's workflows
	// may mail per hour on this instance.
	tenantRecipientsPerHour = 500

	// sendCost is the usage one delivered message adds to a run.
	sendCost = 10

	templateNone    = "none"
	templateBranded = "branded"
)

// *platformemail.Service is what production wires into Env.Email.
var _ nodes.EmailService = (*platformemail.Service)(nil)

type SendEmailNode struct{}

var sendEmailType = nodes.NodeType{
	ID: "send-email", Name: "Send Email", Type: "send-email",
	Category: nodes.CategoryIntegration, SideEffects: true,
	Description: "Send an email through the ERP's email service. The step fails when the message is not delivered.", Icon: "mail",
	Tags: []string{"Social", "Email", "Send"},
	Inputs: []nodes.Parameter{
		{Name: "to", Type: "string", Description: "Recipient addresses: one address, a comma-separated list or a JSON array (to, cc and bcc together: at most 50)", Required: true},
		{Name: "cc", Type: "string", Description: "Copy recipients: comma-separated list or JSON array"},
		{Name: "bcc", Type: "string", Description: "Hidden copy recipients: comma-separated list or JSON array"},
		{Name: "replyTo", Type: "string", Description: "Address replies go to"},
		{Name: "subject", Type: "string", Description: "Email subject", Required: true},
		{Name: "html", Type: "string", Description: "Email body (HTML)"},
		{Name: "text", Type: "string", Description: "Email body (plain text); sent alongside html, or alone when html is empty"},
		{Name: "template", Type: "string", Description: "none sends the body as written; branded wraps it in the ERP's email layout", Value: templateNone},
		{Name: "attachments", Type: "json", Description: "Files to attach: a list of {filename, data (base64), mimeType}; at most 10 files and 10 MB"},
	},
	Outputs: []nodes.Parameter{
		{Name: "messageId", Type: "string", Description: "Message id assigned by the email service"},
		{Name: "recipients", Type: "number", Description: "Number of addresses the message was sent to"},
	},
}

// sendQuota limits how many recipients one tenant may mail per window.
type sendQuota struct {
	limiter resilience.RateLimiter
	limit   int
	window  time.Duration
}

// defaultQuota is created on first use so importing the package starts nothing.
var defaultQuota = sync.OnceValue(func() sendQuota {
	return sendQuota{limiter: resilience.NewInMemoryRateLimiter(), limit: tenantRecipientsPerHour, window: time.Hour}
})

// reserve takes one unit of the tenant's allowance per recipient.
func (q sendQuota) reserve(ctx context.Context, recipients int) error {
	key := "workflow-email:" + tenant.FromContext(ctx).TenantID
	for i := 0; i < recipients; i++ {
		allowed, err := q.limiter.Allow(ctx, key, q.limit, q.window)
		if err != nil {
			return fmt.Errorf("check email send limit: %w", err)
		}
		if !allowed {
			return fmt.Errorf("email send limit reached: this workspace's workflows may mail at most %d recipients per %s", q.limit, q.window)
		}
	}
	return nil
}

func (SendEmailNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	return sendEmail(nc, defaultQuota()), nil
}

func sendEmail(nc nodes.NodeContext, quota sendQuota) nodes.NodeResult {
	message, err := buildMessage(nc.Inputs)
	if err != nil {
		return nodes.NodeResult{Error: err.Error()}
	}
	env, ok := nc.Env.(nodes.Env)
	if !ok || env.Email == nil {
		return nodes.NodeResult{Error: "Email service is not configured on this server"}
	}
	if !env.Email.Available() {
		return nodes.NodeResult{Error: "Email delivery is not configured on this server: an administrator must set up SMTP or Resend before workflows can send email"}
	}
	recipients := len(message.To) + len(message.Cc) + len(message.Bcc)
	if err := quota.reserve(nc.Ctx, recipients); err != nil {
		return nodes.NodeResult{Error: err.Error(), NotDelivered: true}
	}
	messageID, err := env.Email.SendMessage(nc.Ctx, message)
	if err != nil {
		return nodes.NodeResult{Error: "Email was not sent: " + err.Error()}
	}
	return nodes.NodeResult{
		Outputs: map[string]any{"messageId": messageID, "recipients": float64(recipients)},
		Cost:    sendCost,
	}
}

// buildMessage validates the inputs and assembles the message.
func buildMessage(inputs map[string]any) (platformemail.Message, error) {
	var message platformemail.Message
	var err error
	if message.To, err = addressList(inputs["to"], "to"); err != nil {
		return message, err
	}
	if message.Cc, err = addressList(inputs["cc"], "cc"); err != nil {
		return message, err
	}
	if message.Bcc, err = addressList(inputs["bcc"], "bcc"); err != nil {
		return message, err
	}
	message.Subject = strings.TrimSpace(nodes.CoerceString(inputs["subject"]))
	switch total := len(message.To) + len(message.Cc) + len(message.Bcc); {
	case len(message.To) == 0 || message.Subject == "":
		return message, errors.New("'to' and 'subject' are required inputs")
	case total > maxEmailRecipients:
		return message, fmt.Errorf("too many recipients (%d); at most %d are allowed", total, maxEmailRecipients)
	case strings.ContainsAny(message.Subject, "\r\n"):
		return message, errors.New("'subject' must be a single line")
	}

	replyTo, err := addressList(inputs["replyTo"], "replyTo")
	switch {
	case err != nil:
		return message, err
	case len(replyTo) > 1:
		return message, errors.New("'replyTo' takes a single address")
	case len(replyTo) == 1:
		message.ReplyTo = replyTo[0]
	}

	message.HTML = nodes.CoerceString(inputs["html"])
	message.Text = nodes.CoerceString(inputs["text"])
	if message.HTML == "" && message.Text == "" {
		return message, errors.New("At least one of 'html' or 'text' body must be provided")
	}
	if message.HTML, err = applyTemplate(nodes.CoerceString(inputs["template"]), message.HTML, message.Text); err != nil {
		return message, err
	}
	if message.Attachments, err = attachmentList(inputs["attachments"]); err != nil {
		return message, err
	}
	return message, nil
}

// applyTemplate returns the HTML body for the chosen template. The branded
// template wraps the body (or the escaped text, when there is no HTML) in the
// platform's email layout.
func applyTemplate(name, htmlBody, textBody string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", templateNone:
		return htmlBody, nil
	case templateBranded:
		if htmlBody == "" {
			htmlBody = `<p style="white-space:pre-wrap">` + html.EscapeString(textBody) + `</p>`
		}
		return platformemail.WrapHTML(htmlBody), nil
	default:
		return "", fmt.Errorf("unknown template %q: use %s or %s", name, templateNone, templateBranded)
	}
}

// addressList reads an address input: one address, a comma- or
// semicolon-separated list, or an array. It returns bare addresses without
// duplicates; a display name ("Ann <ann@example.com>") is accepted and dropped.
func addressList(input any, field string) ([]string, error) {
	var entries []string
	if list := nodes.CoerceSlice(input); list != nil {
		for _, item := range list {
			entries = append(entries, nodes.CoerceString(item))
		}
	} else {
		entries = []string{nodes.CoerceString(input)}
	}

	var addresses []string
	seen := map[string]bool{}
	for _, entry := range entries {
		entry = strings.Trim(strings.ReplaceAll(entry, ";", ","), ", \t\r\n")
		if entry == "" {
			continue
		}
		parsed, err := mail.ParseAddressList(entry)
		if err != nil {
			return nil, fmt.Errorf("'%s' contains an invalid email address", field)
		}
		for _, address := range parsed {
			if key := strings.ToLower(address.Address); !seen[key] {
				seen[key] = true
				addresses = append(addresses, address.Address)
			}
		}
	}
	return addresses, nil
}

// attachmentList reads the attachments input: a list of, or a single,
// {filename, data, mimeType} object, where data is base64. This is the blob
// shape document and media nodes emit, plus a file name.
func attachmentList(input any) ([]platformemail.Attachment, error) {
	if input == nil || input == "" {
		return nil, nil
	}
	items := nodes.CoerceSlice(input)
	if items == nil {
		single := nodes.CoerceMap(input)
		if single == nil {
			return nil, errors.New("'attachments' must be a list of {filename, data, mimeType} objects")
		}
		items = []any{single}
	}
	if len(items) > maxAttachments {
		return nil, fmt.Errorf("too many attachments (%d); at most %d are allowed", len(items), maxAttachments)
	}

	attachments := make([]platformemail.Attachment, 0, len(items))
	total := 0
	for i, item := range items {
		fields := nodes.CoerceMap(item)
		if fields == nil {
			return nil, fmt.Errorf("attachment %d must be a {filename, data, mimeType} object", i+1)
		}
		content, err := base64.StdEncoding.DecodeString(strings.TrimSpace(nodes.CoerceString(fields["data"])))
		if err != nil || len(content) == 0 {
			return nil, fmt.Errorf("attachment %d has no valid base64 'data'", i+1)
		}
		if total += len(content); total > maxAttachmentBytes {
			return nil, fmt.Errorf("attachments are larger than %d MB in total", maxAttachmentBytes>>20)
		}
		contentType := strings.TrimSpace(nodes.CoerceString(fields["mimeType"]))
		filename := strings.TrimSpace(nodes.CoerceString(fields["filename"]))
		if filename == "" {
			filename = defaultFilename(i+1, contentType)
		}
		if strings.ContainsAny(filename+contentType, "\r\n") {
			return nil, fmt.Errorf("attachment %d has an invalid filename or mimeType", i+1)
		}
		attachments = append(attachments, platformemail.Attachment{
			Filename: filename, ContentType: contentType, Content: content,
		})
	}
	return attachments, nil
}

// defaultFilename names an attachment that came without one.
func defaultFilename(position int, contentType string) string {
	name := fmt.Sprintf("attachment-%d", position)
	if extensions, err := mime.ExtensionsByType(contentType); err == nil && len(extensions) > 0 {
		name += extensions[0]
	}
	return name
}
