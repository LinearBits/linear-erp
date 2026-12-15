package plugincaps

import "context"

// CapAI is declared in plugincaps.go (capability name catalogue).

// AIPort is the cross-module text and image generation surface.
type AIPort interface {
	GenerateSimple(ctx context.Context, prompt, systemPrompt, model string) (string, string, string, error)
	GenerateImage(ctx context.Context, prompt string) (string, error)
	GetProvider(ctx context.Context) string
}

// AIMessage is one turn of a conversation. Role is "system", "user" or
// "assistant".
type AIMessage struct {
	Role    string
	Content string
}

// AITextRequest is a text generation call with explicit controls.
type AITextRequest struct {
	// Messages is the conversation, oldest first.
	Messages []AIMessage
	// Model asks for a specific model; empty means the platform default.
	Model string
	// RequireModel fails the call when Model is not enabled on the platform,
	// instead of answering with the default model.
	RequireModel bool
	// MaxTokens bounds the reply; zero means the platform default.
	MaxTokens int
	// Temperature of zero leaves the provider's default.
	Temperature float32
}

// AITextResponse is the reply to an AITextRequest. Model and Provider name
// what actually answered.
type AITextResponse struct {
	Text             string
	Model            string
	Provider         string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// AITextPort is the text generation surface for callers that need message
// roles, a specific model, output limits or token usage. It is separate from
// AIPort so implementations of AIPort that predate it stay valid.
type AITextPort interface {
	Generate(ctx context.Context, req AITextRequest) (AITextResponse, error)
}
