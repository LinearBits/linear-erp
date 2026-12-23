package functions

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

type paging struct {
	Page int `json:"page"`
}

type closedRequest struct {
	paging
	ID     string `json:"id,omitempty"`
	Hidden string `json:"-"`
}

type openRequest struct{ ID string }

func (*openRequest) UnmarshalJSON([]byte) error { return nil }

func TestPayloadFields(t *testing.T) {
	r := NewRegistry()
	RegisterTyped(r, "closed", func(context.Context, closedRequest) (any, error) { return nil, nil })
	RegisterTyped(r, "own", func(context.Context, openRequest) (any, error) { return nil, nil })
	RegisterMapFunc(r, "any", func(context.Context, map[string]any) (any, error) { return nil, nil })
	r.RegisterFunc("raw", func(context.Context, json.RawMessage) (any, error) { return nil, nil })

	require.Equal(t, map[string][]string{"closed": {"id", "page"}}, r.PayloadFields())
}
