package customers

import "github.com/LinearBits/linear-erp/internal/platform/pluginkit"

const splitRecord = "it records how the balance of that card was once corrected"

// customerRecords are the history of a customer: they move when two customers
// are joined.
var customerRecords = []pluginkit.CustomerRecords{
	{Table: "customer_transactions", Label: "Account movements"},
	{Table: "customer_interactions", Column: "entity_id", Type: "entity_type", Label: "Calls, messages and notes"},
	{Table: "customer_consents", Label: "Consent"},
	{Table: "customer_contacts", Label: "People to speak to"},
	{Table: "customer_enquiries", Label: "Enquiries"},
	{
		// A link already mailed to the other card's address must not open this
		// one's records: whoever has it asks for a new one.
		Table: "customer_page_visits",
		Before: []string{`UPDATE customer_page_visits v SET ended_at = COALESCE(v.ended_at, now()), link_expires_at = LEAST(v.link_expires_at, now())
			WHERE v.tenant_id = @tenant AND v.customer_id = @joined`},
	},
	{
		Table: "customer_segment_members", Label: "Segments",
		Before: []string{`DELETE FROM customer_segment_members m WHERE m.tenant_id = @tenant AND m.customer_id = @joined
			AND EXISTS (SELECT 1 FROM customer_segment_members k WHERE k.tenant_id = @tenant AND k.segment_id = m.segment_id AND k.customer_id = @keep)`},
	},
	{
		// One person is written to once: of two mails of one campaign the one
		// that already went, or was written, is kept. When both were written
		// the joined card keeps its own line, since the link in that mail must
		// still stop the next one.
		Table: "customer_campaign_people", Label: "Email campaigns",
		Before: []string{
			`DELETE FROM customer_campaign_people k WHERE k.tenant_id = @tenant AND k.customer_id = @keep AND k.status = 'waiting'
			AND EXISTS (SELECT 1 FROM customer_campaign_people j WHERE j.tenant_id = @tenant AND j.campaign_id = k.campaign_id AND j.customer_id = @joined AND j.status <> 'waiting')`,
			`DELETE FROM customer_campaign_people j WHERE j.tenant_id = @tenant AND j.customer_id = @joined AND j.unsubscribe_hash IS NULL
			AND EXISTS (SELECT 1 FROM customer_campaign_people k WHERE k.tenant_id = @tenant AND k.campaign_id = j.campaign_id AND k.customer_id = @keep)`,
			`UPDATE customer_campaign_people p SET status = 'skipped', reason = 'They got it at their other address.', settled_at = now()
			WHERE p.tenant_id = @tenant AND p.status = 'queued' AND p.customer_id IN (@keep, @joined)
			AND EXISTS (SELECT 1 FROM customer_campaign_people o WHERE o.tenant_id = @tenant AND o.campaign_id = p.campaign_id AND o.customer_id IN (@keep, @joined)
			            AND o.id <> p.id AND (o.status = 'sent' OR (o.status = 'queued' AND p.customer_id = @joined)))`,
		},
		Where: `t.customer_id = @joined AND NOT EXISTS (SELECT 1 FROM customer_campaign_people k
			WHERE k.tenant_id = @tenant AND k.campaign_id = t.campaign_id AND k.customer_id = @keep)`,
		Set: "customer_id = @keep",
	},
	{Table: "customer_balance_split_log", Stays: splitRecord},
	{Table: "customer_balance_split_review", Stays: splitRecord},
}
