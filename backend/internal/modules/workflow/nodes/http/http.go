// Package http holds the HTTP webhook trigger node.
//
// http-webhook is a trigger: it exposes the incoming request the signed public
// trigger endpoint stored on Env.HTTPTrigger. A manual run has no request and
// reads empty values.
package http

import (
	"encoding/json"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// HTTPTriggerData is set on Env.HTTPTrigger when a workflow is executed via
// an incoming HTTP webhook. The trigger node reads from it; nil for dev-mode runs.
type HTTPTriggerData struct {
	Method      string
	URL         string
	Path        string
	Headers     map[string]string
	QueryParams map[string]string
	Body        string
	ContentType string
}

func httpTrigger(nc nodes.NodeContext) *HTTPTriggerData {
	if env, ok := nc.Env.(nodes.Env); ok {
		td, _ := env.HTTPTrigger.(*HTTPTriggerData)
		return td
	}
	return nil
}

type HTTPWebhookNode struct{}

var httpWebhookType = nodes.NodeType{
	ID: "http-webhook", Name: "HTTP Webhook", Type: "http-webhook",
	Category:    nodes.CategoryTrigger,
	Description: "Receives an incoming HTTP webhook request.",
	Icon:        "log-in", Tags: []string{"Data", "Parameter", "HTTP", "Webhook"},
	Inputs: []nodes.Parameter{
		{Name: "endpointId", Type: "string", Description: "Webhook endpoint ID", Hidden: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "method", Type: "string", Description: "HTTP method"},
		{Name: "url", Type: "string", Description: "Full request URL"},
		{Name: "path", Type: "string", Description: "URL path"},
		{Name: "headers", Type: "json", Description: "Request headers"},
		{Name: "queryParams", Type: "json", Description: "Query parameters"},
		{Name: "body", Type: "any", Description: "Request body (string or JSON)"},
	},
}

func (HTTPWebhookNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	td := httpTrigger(nc)
	if td == nil {
		return nodes.NodeResult{Outputs: map[string]any{
			"method": "", "url": "", "path": "",
			"headers": map[string]any{}, "queryParams": map[string]any{}, "body": "",
		}}, nil
	}
	var body any = td.Body
	if strings.Contains(td.ContentType, "application/json") {
		var v any
		if json.Unmarshal([]byte(td.Body), &v) == nil {
			body = v
		}
	}
	headers := make(map[string]any, len(td.Headers))
	for k, v := range td.Headers {
		headers[k] = v
	}
	qp := make(map[string]any, len(td.QueryParams))
	for k, v := range td.QueryParams {
		qp[k] = v
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"method": td.Method, "url": td.URL, "path": td.Path,
		"headers": headers, "queryParams": qp, "body": body,
	}}, nil
}

func init() {
	nodes.Register[HTTPWebhookNode](httpWebhookType)
}
