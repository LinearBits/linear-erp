package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type JSONRPCRequest struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Method  string           `json:"method"`
	Params  json.RawMessage  `json:"params,omitempty"`
}

type JSONRPCResponse struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      *json.RawMessage `json:"id,omitempty"`
	Result  any              `json:"result,omitempty"`
	Error   *JSONRPCError    `json:"error,omitempty"`
}

type JSONRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

var stdoutMu sync.Mutex

// sendResponse safely encodes and writes the JSON-RPC response to standard output.
func sendResponse(ctx context.Context, req JSONRPCRequest, resp JSONRPCResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelError, "cmd.mcp.response_marshal_failed", logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "cmd.mcp.protocol.send_response"),
			slog.String("request_method", req.Method),
		)
		return
	}
	stdoutMu.Lock()
	defer stdoutMu.Unlock()
	os.Stdout.Write(data)
	os.Stdout.Write([]byte("\n"))
}

// handleRequest evaluates JSON-RPC standard MCP commands.
func handleRequest(ctx context.Context, dbPool *pgxpool.Pool, req JSONRPCRequest) {
	var resp JSONRPCResponse
	resp.JSONRPC = "2.0"
	resp.ID = req.ID

	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		resp.Error = &JSONRPCError{
			Code:    -32600,
			Message: fmt.Sprintf("Unsupported JSON-RPC version: %s", req.JSONRPC),
		}
		if req.ID != nil {
			sendResponse(ctx, req, resp)
		}
		return
	}

	switch req.Method {
	case "initialize":
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &initParams)
		negotiated := "2025-11-25"
		switch initParams.ProtocolVersion {
		case "2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05":
			negotiated = initParams.ProtocolVersion
		}
		resp.Result = map[string]any{
			"protocolVersion": negotiated,
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"prompts":   map[string]any{},
				"resources": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "linearbits-postgres-mcp",
				"version": "1.1.0",
			},
		}

	case "notifications/initialized":
		// No response required for notifications
		return

	case "ping":
		resp.Result = map[string]any{}

	case "tools/list":
		resp.Result = map[string]any{
			"tools": getToolsList(),
		}

	case "tools/call":
		var callParams struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &callParams); err != nil {
			resp.Error = &JSONRPCError{
				Code:    -32602,
				Message: fmt.Sprintf("Invalid params: %v", err),
			}
			break
		}

		result, err := handleToolCall(ctx, dbPool, callParams.Name, callParams.Arguments)
		if err != nil {
			resp.Result = map[string]any{
				"content": []map[string]any{
					{
						"type": "text",
						"text": fmt.Sprintf("Error: %v", err),
					},
				},
				"isError": true,
			}
		} else {
			resp.Result = result
		}

	case "prompts/list":
		resp.Result = map[string]any{
			"prompts": getPromptsList(),
		}

	case "prompts/get":
		var getParams struct {
			Name      string            `json:"name"`
			Arguments map[string]string `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &getParams); err != nil {
			resp.Error = &JSONRPCError{
				Code:    -32602,
				Message: fmt.Sprintf("Invalid params: %v", err),
			}
			break
		}

		result, err := handleGetPrompt(getParams.Name, getParams.Arguments)
		if err != nil {
			resp.Error = &JSONRPCError{
				Code:    -32602,
				Message: fmt.Sprintf("Error getting prompt: %v", err),
			}
		} else {
			resp.Result = result
		}

	case "resources/list":
		resList, err := getResourcesList(ctx, dbPool)
		if err != nil {
			resp.Error = &JSONRPCError{
				Code:    -32603,
				Message: fmt.Sprintf("Error getting resources: %v", err),
			}
		} else {
			resp.Result = map[string]any{
				"resources": resList,
			}
		}

	case "resources/read":
		var readParams struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &readParams); err != nil {
			resp.Error = &JSONRPCError{
				Code:    -32602,
				Message: fmt.Sprintf("Invalid params: %v", err),
			}
			break
		}

		result, err := handleReadResource(ctx, dbPool, readParams.URI)
		if err != nil {
			resp.Error = &JSONRPCError{
				Code:    -32603,
				Message: fmt.Sprintf("Error reading resource: %v", err),
			}
		} else {
			resp.Result = result
		}

	default:
		resp.Error = &JSONRPCError{
			Code:    -32601,
			Message: fmt.Sprintf("Method not found: %s", req.Method),
		}
	}

	if req.ID != nil {
		sendResponse(ctx, req, resp)
	}
}
