package types

import (
	"context"
)

// AI Provider types
const (
	ProviderGemini    = "gemini"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
)

// GenerateRequest represents a request to generate text from an LLM.
type GenerateRequest struct {
	Prompt       string  `json:"prompt"`
	SystemPrompt string  `json:"system_prompt,omitempty"`
	Model        string  `json:"model,omitempty"`
	Provider     string  `json:"provider,omitempty"` // defaults to the platform's provider (see GetProvider)
	Temperature  float32 `json:"temperature,omitempty"`
	MaxTokens    int     `json:"max_tokens,omitempty"`
}

// GenerateResponse represents the result of an LLM generation.
type GenerateResponse struct {
	Text     string `json:"text"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Usage    Usage  `json:"usage,omitempty"`
	// Truncated says the answer stopped at the output limit, not at its end.
	Truncated bool `json:"truncated,omitempty"`
}

// Usage tracks token consumption.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatRequest represents a conversational turn.
type ChatRequest struct {
	Messages    []ChatMessage `json:"messages"`
	Model       string        `json:"model,omitempty"`
	Provider    string        `json:"provider,omitempty"`
	Temperature float32       `json:"temperature,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	// RequireModel is set by a caller that was promised the answer comes from
	// Model itself: a provider must not hand the request to another model.
	RequireModel bool `json:"-"`
}

// ChatMessage is a single message in a chat history.
type ChatMessage struct {
	Role    string `json:"role"` // system, user, assistant
	Content string `json:"content"`
}

// Service defines the interface for the AI engine.
type Service interface {
	// GenerateText performs a simple text generation.
	GenerateText(ctx context.Context, req GenerateRequest) (*GenerateResponse, error)

	// GenerateSimple returns (text, model, provider) for a prompt; it is the
	// generation call other modules make through the AI capability.
	GenerateSimple(ctx context.Context, prompt, systemPrompt, model string) (string, string, string, error)

	// GenerateImage creates one image from a prompt and returns its URL.
	GenerateImage(ctx context.Context, prompt string) (string, error)

	// Chat performs a conversational generation with history.
	Chat(ctx context.Context, req ChatRequest) (*GenerateResponse, error)

	// GetProvider returns the current default provider based on config.
	GetProvider(ctx context.Context) string
}

// AssistRequest is a question to the assistant with the conversation so far.
// Messages are the user's and the assistant's turns, oldest first, ending
// with the question; the server owns the instructions, so a system message is
// refused.
type AssistRequest struct {
	Messages []ChatMessage `json:"messages"`
}

// AssistStep is one lookup the assistant made to answer.
type AssistStep struct {
	// Tool is the lookup's name and Title what to call it on screen.
	Tool  string `json:"tool"`
	Title string `json:"title"`
	// Input is what the assistant asked the lookup for.
	Input map[string]any `json:"input,omitempty"`
	OK    bool           `json:"ok"`
	// Error says why a failed lookup gave nothing.
	Error string `json:"error,omitempty"`
	// Partial marks a result too long to read whole: its lists were cut.
	Partial bool `json:"partial,omitempty"`
}

// AssistCallout highlights an anomaly, outlier, overdue spike, margin drop, or
// ML risk score discovered during an assistant run.
type AssistCallout struct {
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	Severity   string `json:"severity"` // info, warn, bad
	Metric     string `json:"metric,omitempty"`
	TargetPath string `json:"target_path,omitempty"`
}

// AssistProposal is a safe, non-mutating draft action the user may review and
// open inside the ERP. The assistant never executes writes itself.
type AssistProposal struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Entity      string            `json:"entity,omitempty"`
	TargetPath  string            `json:"target_path"`
	Prefill     map[string]string `json:"prefill,omitempty"`
}

// AssistResponse is the assistant's answer and what it read to give it.
type AssistResponse struct {
	Text      string           `json:"text"`
	Model     string           `json:"model"`
	Provider  string           `json:"provider"`
	Usage     Usage            `json:"usage"`
	Steps     []AssistStep     `json:"steps"`
	Callouts  []AssistCallout  `json:"callouts,omitempty"`
	Proposals []AssistProposal `json:"proposals,omitempty"`
}

// AssistTopic is one thing the assistant can look up for the caller.
type AssistTopic struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

// AssistantStatus says whether the assistant can answer the caller, and about
// what.
type AssistantStatus struct {
	Available bool `json:"available"`
	// Reason is "not_configured" (the platform has no Claude key) or
	// "no_access" (the caller may read none of the assistant's topics).
	Reason string        `json:"reason,omitempty"`
	Topics []AssistTopic `json:"topics"`
}

// Assistant answers questions about the workspace's own data. It reads the
// ERP as the signed-in user and changes nothing.
type Assistant interface {
	Assist(ctx context.Context, req AssistRequest) (*AssistResponse, error)
	AssistantStatus(ctx context.Context) AssistantStatus
}

// ReportRequest asks for a report in words.
type ReportRequest struct {
	Question string `json:"question"`
	// Current is the specification of the report on screen, when the question
	// asks to change it rather than for a new one.
	Current map[string]any `json:"current,omitempty"`
}

// ReportResponse is the report made for a question.
type ReportResponse struct {
	Title string `json:"title,omitempty"`
	// Summary says in a sentence or two what the report shows or, when none
	// could be made, why not and what could be asked instead.
	Summary string `json:"summary"`
	// Report is the report as the ERP ran it (its columns, rows, totals,
	// notes and specification), or nil when none was made. The figures come
	// from the ERP: the model writes the specification and never the numbers.
	Report   any    `json:"report"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Usage    Usage  `json:"usage"`
}

// ReportPlanner makes reports from questions. It reads the ERP as the
// signed-in user and changes nothing.
type ReportPlanner interface {
	PlanReport(ctx context.Context, req ReportRequest) (*ReportResponse, error)
}

// BillExtractRequest is a supplier bill to read (a PDF or a picture): the key
// the files route returned for it, or the document itself, which is then not
// stored.
type BillExtractRequest struct {
	FileKey  string `json:"file_key"`
	FileName string `json:"-"`
	Document []byte `json:"-"`
}

// ExtractedBillLine is one line of a bill as printed on it. A figure the
// document does not show is nil, not zero.
type ExtractedBillLine struct {
	Description string   `json:"description"`
	SKU         string   `json:"sku,omitempty"`
	Quantity    *float64 `json:"quantity"`
	UnitPrice   *float64 `json:"unit_price"`
	Discount    *float64 `json:"discount"`
	Amount      *float64 `json:"amount"`
}

// ExtractedBill is what a supplier bill says, read off the document. Dates
// are YYYY-MM-DD; a field the document does not show is empty or nil.
type ExtractedBill struct {
	// IsBill is false when the document is not a bill or invoice from a
	// supplier (a quotation, a statement, a delivery note, something else).
	IsBill        bool   `json:"is_bill"`
	DocumentKind  string `json:"document_kind"`
	SupplierName  string `json:"supplier_name"`
	SupplierTaxID string `json:"supplier_tax_id,omitempty"`
	BillNumber    string `json:"bill_number"`
	BillDate      string `json:"bill_date"`
	DueDate       string `json:"due_date"`
	Currency      string `json:"currency"`
	PaymentTerms  string `json:"payment_terms,omitempty"`
	PurchaseOrder string `json:"purchase_order,omitempty"`

	Lines []ExtractedBillLine `json:"lines"`

	Subtotal     *float64 `json:"subtotal"`
	Discount     *float64 `json:"discount"`
	Tax          *float64 `json:"tax"`
	OtherCharges *float64 `json:"other_charges"`
	Total        *float64 `json:"total"`

	// Uncertain names the fields the reader could not make out for sure
	// ("due_date", "lines[2].quantity").
	Uncertain []string `json:"uncertain"`
}

// BillCheck is one thing verified about an extracted bill by arithmetic, not
// by the model: whether its lines add up to its totals, and what is missing.
type BillCheck struct {
	Code    string `json:"code"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type BillExtractResponse struct {
	Bill     ExtractedBill `json:"bill"`
	Checks   []BillCheck   `json:"checks"`
	Model    string        `json:"model"`
	Provider string        `json:"provider"`
	Usage    Usage         `json:"usage"`
}

// BillReader reads supplier bills off uploaded documents. It writes nothing:
// the person reviews what was read and saves the bill themself.
type BillReader interface {
	ExtractBill(ctx context.Context, req BillExtractRequest) (*BillExtractResponse, error)
}
