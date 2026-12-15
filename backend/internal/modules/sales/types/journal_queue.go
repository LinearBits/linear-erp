package types

// Sources of the journals sales asks finance to post
// (journal_post_requests.source_type).
const (
	JournalSourceSale     = "sale"
	JournalSourceSaleVoid = "sale_void"
	JournalSourceReturn   = "return"
)

// Statuses of a journal posting request.
const (
	JournalPostingPending   = "pending"
	JournalPostingPosted    = "posted"
	JournalPostingCancelled = "cancelled"
)
