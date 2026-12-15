// Package email holds the send-email node: it delivers one message through
// the platform's email service: any number of recipients up to a limit,
// cc/bcc, reply-to, text and HTML bodies, attachments. A message that is not
// delivered fails the node.
package email

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func init() {
	nodes.Register[SendEmailNode](sendEmailType)
}
