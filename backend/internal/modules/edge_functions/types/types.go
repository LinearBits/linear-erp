package types

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
)

type InvokeFunctionRequest struct {
	Name    string `json:"name"`
	Payload any    `json:"payload"`
}

type InvokeFunctionResponse struct {
	Result       any    `json:"result,omitempty"`
	Error        string `json:"error,omitempty"`
	FunctionID   string `json:"functionId,omitempty"`
	ScriptSHA256 string `json:"scriptSha256,omitempty"`
	Source       string `json:"source,omitempty"`
}

type Service interface {
	crud.Service
	InvokeFunction(ctx context.Context, req InvokeFunctionRequest) (*InvokeFunctionResponse, error)
}
