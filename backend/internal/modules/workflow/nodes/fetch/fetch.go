// Package fetch holds the "fetch" node: one outbound HTTP request to a URL the
// workflow author supplies.
//
// The request goes through nodes/httpbreaker (SSRF-safe client, circuit
// breaker, tenant rate limit, retries for idempotent methods, response cap).
// A request that fails, is refused, or is answered with an error status fails
// the node unless failOnError is switched off, in which case the node reports
// the outcome on its ok, status and error outputs instead.
//
// The body output is a parsed value for JSON, a string for text, and a base64
// string for anything else; bodyEncoding says which.
package fetch

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/httpbreaker"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/redact"
)

const (
	integration = "workflow-fetch"
	// callCost is the usage one fetch adds to a run.
	callCost = 10
	// defaultRetries is how many extra attempts a retryable failure gets.
	defaultRetries = 2
	maxRetries     = httpbreaker.MaxAttempts - 1

	authNone   = "none"
	authBearer = "bearer"
	authBasic  = "basic"
	authAPIKey = "apiKey"

	//nolint:gosec // G101: HTTP header name constant, not credentials.
	defaultAPIKeyHeader = "X-API-Key"

	encodingJSON   = "json"
	encodingText   = "text"
	encodingBase64 = "base64"
)

var allowedMethods = []string{
	http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch,
	http.MethodDelete, http.MethodHead, http.MethodOptions,
}

type FetchNode struct{}

var fetchType = nodes.NodeType{
	ID: "fetch", Name: "Fetch", Type: "fetch",
	Category:    nodes.CategoryIntegration,
	SideEffects: true,
	Description: "Call a URL over HTTP. Returns JSON as an object, text as a string and any other content as base64. Fails the step when the request fails or the server answers with an error status, unless failOnError is off.",
	Icon:        "globe", Tags: []string{"Network", "HTTP", "Fetch"},
	Inputs: []nodes.Parameter{
		{Name: "url", Type: "string", Description: "The URL to call (http or https; private and internal addresses are refused)", Required: true},
		{Name: "method", Type: "string", Description: "HTTP method: GET, POST, PUT, PATCH, DELETE, HEAD or OPTIONS", Value: http.MethodGet},
		{Name: "headers", Type: "json", Description: "Request headers as a JSON object (optional)"},
		{Name: "body", Type: "any", Description: "Request body for POST, PUT, PATCH and DELETE: a string is sent as is, anything else as JSON"},
		{Name: "query", Type: "json", Description: "Query parameters as a JSON object; a list value repeats the parameter (optional)"},
		{Name: "auth", Type: "string", Description: "Authentication taken from the step's credential: none, bearer (field token), basic (fields username and password) or apiKey (field apiKey)", Value: authNone},
		{Name: "apiKeyHeader", Type: "string", Description: "Header that carries the key when auth is apiKey", Value: defaultAPIKeyHeader},
		{Name: "timeout", Type: "number", Description: "Time limit per attempt in milliseconds (default 30000; never longer than the step's own time limit)"},
		{Name: "retries", Type: "number", Description: "Extra attempts after a rate-limit answer (429) or, for GET, HEAD, PUT, DELETE and OPTIONS, a network failure or 502/503/504 (0-4, default 2)", Value: float64(defaultRetries)},
		{Name: "failOnError", Type: "boolean", Description: "Fail the step when the request fails or the status is 400 or above. Switch off to continue and read ok, status and error instead.", Value: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "status", Type: "number", Description: "HTTP status code (0 when no response was received)"},
		{Name: "statusText", Type: "string", Description: "HTTP status line, such as \"404 Not Found\""},
		{Name: "ok", Type: "boolean", Description: "True when the status is 200-299"},
		{Name: "headers", Type: "json", Description: "Response headers, names in lower case"},
		{Name: "body", Type: "any", Description: "Response body: an object for JSON, a string for text, base64 for other content"},
		{Name: "bodyEncoding", Type: "string", Description: "How body is encoded: json, text or base64"},
		{Name: "truncated", Type: "boolean", Description: "True when the response was longer than 10 MB and body holds only the first part"},
		{Name: "error", Type: "string", Description: "Why the request failed; empty on success. Only set when failOnError is off."},
	},
}

func (FetchNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	request, err := buildRequest(nc)
	//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
	if err != nil {
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	failOnError := true
	if value, ok := nodes.ToBool(nc.Inputs["failOnError"]); ok {
		failOnError = value
	}

	// A POST or PATCH the destination may have processed is not repeated
	// by the step's retry setting; any other method may be sent again.
	repeatable := idempotent(request.Method)
	resp, err := httpbreaker.Send(nc.Ctx, nodes.HTTPClientFrom(nc), request)
	if err != nil {
		if failOnError {
			return nodes.NodeResult{Error: err.Error(), NotDelivered: repeatable || httpbreaker.NotSent(err)}, nil
		}
		return nodes.NodeResult{Outputs: failureOutputs(err)}, nil
	}

	outputs := responseOutputs(resp)
	if resp.StatusCode >= http.StatusBadRequest {
		statusErr := resp.StatusError(request.Method + " " + httpbreaker.HostOf(request.URL))
		if failOnError {
			return nodes.NodeResult{Error: statusErr.Error(), Cost: callCost, NotDelivered: repeatable}, nil
		}
		outputs["error"] = statusErr.Error()
	}
	return nodes.NodeResult{Outputs: outputs, Cost: callCost}, nil
}

// idempotent reports a method whose request may be sent twice with the
// effect of once.
func idempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodDelete:
		return true
	}
	return false
}

// buildRequest validates the inputs and assembles the outbound request.
func buildRequest(nc nodes.NodeContext) (httpbreaker.Request, error) {
	rawURL := strings.TrimSpace(nodes.CoerceString(nc.Inputs["url"]))
	if rawURL == "" {
		return httpbreaker.Request{}, errors.New("'url' is a required input")
	}
	method := strings.ToUpper(strings.TrimSpace(nodes.CoerceString(nc.Inputs["method"])))
	if method == "" {
		method = http.MethodGet
	}
	if !slices.Contains(allowedMethods, method) {
		return httpbreaker.Request{}, fmt.Errorf("unsupported method %q: use one of %s", method, strings.Join(allowedMethods, ", "))
	}
	if err := nodes.ValidateOutboundURL(nc.Ctx, rawURL); err != nil {
		return httpbreaker.Request{}, err
	}
	query, err := nodes.ObjectInput(nc.Inputs["query"], "query")
	if err != nil {
		return httpbreaker.Request{}, err
	}
	headers, err := nodes.ObjectInput(nc.Inputs["headers"], "headers")
	if err != nil {
		return httpbreaker.Request{}, err
	}
	target, err := withQuery(rawURL, query)
	if err != nil {
		return httpbreaker.Request{}, err
	}

	request := httpbreaker.Request{
		Integration: integration,
		Method:      method,
		URL:         target,
		Header:      http.Header{},
		Attempts:    attempts(nc.Inputs["retries"]),
	}
	if ms, ok := nodes.ToNumber(nc.Inputs["timeout"]); ok && ms > 0 {
		request.Timeout = time.Duration(ms * float64(time.Millisecond))
	}
	for name, value := range headers {
		text := nodes.CoerceString(value)
		request.Header.Set(name, text)
		if redact.IsSecretKey(name) {
			request.Secrets = append(request.Secrets, text)
		}
	}
	if err := applyAuth(nc, &request); err != nil {
		return httpbreaker.Request{}, err
	}
	if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
		if err := applyBody(nc.Inputs["body"], &request); err != nil {
			return httpbreaker.Request{}, err
		}
	}
	if err := validateHeaders(request.Header); err != nil {
		return httpbreaker.Request{}, err
	}
	return request, nil
}

// validateHeaders refuses a header that cannot be sent, whether it comes from
// the headers input, the credential or apiKeyHeader. It is the author's
// mistake, so it fails the step whatever failOnError says. Headers are checked
// in name order so the same inputs always report the same one.
func validateHeaders(header http.Header) error {
	for _, name := range slices.Sorted(maps.Keys(header)) {
		if err := httpbreaker.ValidateHeader(name, header[name]...); err != nil {
			return fmt.Errorf("invalid request header: %w", err)
		}
	}
	return nil
}

// attempts turns the retries input into the helper's total attempt count.
func attempts(input any) int {
	retries := defaultRetries
	if value, ok := nodes.ToInt(input); ok {
		retries = min(max(value, 0), maxRetries)
	}
	return retries + 1
}

// withQuery adds the query input to the URL's own query string. A list value
// repeats the parameter.
func withQuery(rawURL string, params map[string]any) (string, error) {
	if len(params) == 0 {
		return rawURL, nil
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", errors.New("invalid URL")
	}
	query := parsed.Query()
	for name, value := range params {
		if list, ok := value.([]any); ok {
			query.Del(name)
			for _, item := range list {
				query.Add(name, nodes.CoerceString(item))
			}
			continue
		}
		query.Set(name, nodes.CoerceString(value))
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// applyAuth sets the authentication header from the step's credential. The
// credential's fields reach the node as secrets under their own names.
func applyAuth(nc nodes.NodeContext, request *httpbreaker.Request) error {
	preset := strings.TrimSpace(nodes.CoerceString(nc.Inputs["auth"]))
	if preset == "" || strings.EqualFold(preset, authNone) {
		return nil
	}
	var secrets map[string]string
	if env, ok := nc.Env.(nodes.Env); ok {
		secrets = env.Secrets
	}
	field := func(name string) (string, error) {
		if value := secrets[name]; value != "" {
			request.Secrets = append(request.Secrets, value)
			return value, nil
		}
		return "", fmt.Errorf("auth is %q but the step's credential has no %q field", preset, name)
	}
	switch {
	case strings.EqualFold(preset, authBearer):
		token, err := field("token")
		if err != nil {
			return err
		}
		request.Header.Set("Authorization", "Bearer "+token)
	case strings.EqualFold(preset, authBasic):
		username, err := field("username")
		if err != nil {
			return err
		}
		password, err := field("password")
		if err != nil {
			return err
		}
		encoded := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		request.Secrets = append(request.Secrets, encoded)
		request.Header.Set("Authorization", "Basic "+encoded)
	case strings.EqualFold(preset, authAPIKey):
		key, err := field("apiKey")
		if err != nil {
			return err
		}
		header := strings.TrimSpace(nodes.CoerceString(nc.Inputs["apiKeyHeader"]))
		if header == "" {
			header = defaultAPIKeyHeader
		}
		request.Header.Set(header, key)
	default:
		return fmt.Errorf("unknown auth %q: use %s, %s, %s or %s", preset, authNone, authBearer, authBasic, authAPIKey)
	}
	return nil
}

// applyBody encodes the body input. Text is sent as written; any other value
// is sent as JSON. The content type is set only when the headers left it open.
func applyBody(body any, request *httpbreaker.Request) error {
	if body == nil {
		return nil
	}
	contentType := "application/json"
	if text, ok := body.(string); ok {
		request.Body = []byte(text)
		if !json.Valid(request.Body) {
			contentType = "text/plain; charset=utf-8"
		}
	} else {
		encoded, err := nodes.EncodeJSON(body, false)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		request.Body = []byte(encoded)
	}
	if request.Header.Get("Content-Type") == "" {
		request.Header.Set("Content-Type", contentType)
	}
	return nil
}

// failureOutputs is what a continue-on-error fetch reports when no response
// was received.
func failureOutputs(err error) map[string]any {
	return map[string]any{
		"status": float64(0), "statusText": "", "ok": false,
		"headers": map[string]any{}, "body": "", "bodyEncoding": encodingText,
		"truncated": false, "error": err.Error(),
	}
}

func responseOutputs(resp *httpbreaker.Response) map[string]any {
	headers := make(map[string]any, len(resp.Header))
	for name, values := range resp.Header {
		headers[strings.ToLower(name)] = strings.Join(values, ", ")
	}
	body, encoding := decodeBody(resp)
	return map[string]any{
		"status":       float64(resp.StatusCode),
		"statusText":   resp.Status,
		"ok":           resp.OK(),
		"headers":      headers,
		"body":         body,
		"bodyEncoding": encoding,
		"truncated":    resp.Truncated,
		"error":        "",
	}
}

// decodeBody turns the response bytes into the value downstream nodes read
// and names its encoding. JSON that does not parse (for example because the
// response was cut at the size cap) is returned as text.
func decodeBody(resp *httpbreaker.Response) (any, string) {
	mediaType, params, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if isJSON(mediaType) {
		var value any
		if json.Unmarshal(resp.Body, &value) == nil {
			return value, encodingJSON
		}
	}
	if isTextual(mediaType) || (mediaType == "" && utf8.Valid(resp.Body)) {
		if text, ok := decodeText(resp.Body, params["charset"]); ok {
			return text, encodingText
		}
	}
	return base64.StdEncoding.EncodeToString(resp.Body), encodingBase64
}

func isJSON(mediaType string) bool {
	return mediaType == "application/json" || strings.HasSuffix(mediaType, "+json")
}

var textualSubtypes = []string{"json", "xml", "javascript", "x-www-form-urlencoded", "yaml", "x-yaml", "csv", "graphql", "x-ndjson"}

func isTextual(mediaType string) bool {
	if strings.HasPrefix(mediaType, "text/") {
		return true
	}
	_, subtype, found := strings.Cut(mediaType, "/")
	if !found {
		return false
	}
	if i := strings.LastIndexByte(subtype, '+'); i >= 0 {
		subtype = subtype[i+1:]
	}
	return slices.Contains(textualSubtypes, subtype)
}

// decodeText converts body from the declared charset to UTF-8. It reports
// false when the bytes are not text in that charset.
func decodeText(body []byte, charset string) (string, bool) {
	if charset != "" && !strings.EqualFold(charset, "utf-8") {
		if encoding, err := htmlindex.Get(charset); err == nil {
			if decoded, err := encoding.NewDecoder().Bytes(body); err == nil {
				return string(decoded), true
			}
		}
	}
	if !utf8.Valid(body) {
		return "", false
	}
	return string(body), true
}

func init() {
	nodes.Register[FetchNode](fetchType)
}
