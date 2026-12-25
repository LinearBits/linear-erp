package system

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

// personalData is what notifications keep about the person who caused them.
var personalData = []pluginkit.PersonalTable{
	{
		Table: "notifications", Of: pluginkit.PersonEmployee, Label: "Notices the employee caused",
		OnlyNamed: true,
		Where:     "t.actor_id = ANY ($3)",
		Names:     []string{"actor_name"},
		Clear:     []string{"actor_picture", "message"},
	},
	mailOf(pluginkit.PersonCustomer),
	mailOf(pluginkit.PersonEmployee),
	textsOf(pluginkit.PersonCustomer),
}

// textsOf is mailOf for text messages.
func textsOf(kind pluginkit.PersonKind) pluginkit.PersonalTable {
	return pluginkit.PersonalTable{
		Table: "outbound_texts", Of: kind, Label: "Text messages sent about their records",
		OfRecords: true,
		Clear:     []string{"recipient", "body", "error"},
		Set:       map[string]string{"status": "CASE WHEN t.status IN ('queued', 'sending') THEN 'cancelled' ELSE t.status END"},
		Internal:  []string{"provider_message_id", "attempts", "round", "claimed_at", "expires_at", "error"},
	}
}

// mailOf is the mail the company sent about the person's records. One that has
// not gone out yet is not sent any more.
func mailOf(kind pluginkit.PersonKind) pluginkit.PersonalTable {
	return pluginkit.PersonalTable{
		Table: "outbound_emails", Of: kind, Label: "Emails sent about their records",
		OfRecords: true,
		Clear:     []string{"recipient", "from_name", "reply_to", "subject", "html_body", "text_body", "attachments", "error", "unsubscribe_url"},
		Set:       map[string]string{"status": "CASE WHEN t.status IN ('queued', 'sending') THEN 'cancelled' ELSE t.status END"},
		Internal:  []string{"html_body", "attachments", "unsubscribe_url", "provider_message_id", "attempts", "round", "claimed_at", "expires_at", "error"},
	}
}
