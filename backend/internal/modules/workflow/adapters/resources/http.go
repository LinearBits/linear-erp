package resources

import (
	"context"
	"net/http"
)

// HTTPDeps bundles callbacks from the workflow handler layer.
type HTTPDeps struct {
	AuthView   func(*http.Request) error
	AuthEdit   func(*http.Request) error
	DecodeJSON func(*http.Request, any) error
	RespondErr func(http.ResponseWriter, *http.Request, error)
	// ErrNotFound is the repository's bare not-found error; handlers answer it
	// with a 404 that names the resource.
	ErrNotFound error

	ListSecrets  func(context.Context) ([]Secret, error)
	CreateSecret func(context.Context, string, string) (*Secret, error)
	GetSecret    func(context.Context, string) (*Secret, error)
	UpdateSecret func(context.Context, string, string, string) (*Secret, error)
	DeleteSecret func(context.Context, string) error
}

// HTTP serves the company's workflow secrets: the named values the webhook
// trigger and the integration nodes (Slack) authenticate with.
type HTTP struct {
	deps HTTPDeps
}

func NewHTTP(deps HTTPDeps) *HTTP {
	return &HTTP{deps: deps}
}
