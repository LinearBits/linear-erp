package erp

import (
	"context"

	"github.com/LinearBits/linear-bits/shared/erpcontract"

	platformemail "github.com/LinearBits/linear-erp/internal/platform/email"
)

// hostMessageSender adapts the host's full-message sender to the ERP mail
// service; nil stays nil, so the ERP knows the host cannot send full messages.
func hostMessageSender(send func(context.Context, erpcontract.MailMessage) (string, error)) platformemail.ExternalMessageFunc {
	if send == nil {
		return nil
	}
	return func(ctx context.Context, m platformemail.Message) (string, error) {
		out := erpcontract.MailMessage{
			To: m.To[0], FromName: m.FromName, ReplyTo: m.ReplyTo, Subject: m.Subject,
			HTML: m.HTML, Text: m.Text, IdempotencyKey: m.IdempotencyKey,
		}
		for _, a := range m.Attachments {
			out.Attachments = append(out.Attachments, erpcontract.MailAttachment(a))
		}
		return send(ctx, out)
	}
}
