package logging

import (
	"encoding/json"
	"sort"
	"strings"
)

const (
	maxSemantic2xxSummarizeLen = 8 * 1024
	maxContextMessageLogLen    = 512
)

// Inspect2xxJSONSemanticError parses a bounded JSON payload that was delivered with HTTP 2xx.
// Many handlers return structured business failures in-band ({ "data": { "success": false, ... },
// optional "context.message" }), or mistakenly emit the standard envelope with status 200.
// Returns nil when no semantic failure is detected.
func Inspect2xxJSONSemanticError(body []byte) *TwoXXSemanticErr {
	b := body
	if len(b) > maxSemantic2xxSummarizeLen {
		b = b[:maxSemantic2xxSummarizeLen]
	}
	var root map[string]any
	if err := json.Unmarshal(b, &root); err != nil {
		return nil
	}

	if env := ExtractErrorFromJSON(b); env != nil {
		return &TwoXXSemanticErr{
			Standard: env,
			Summary:  strings.TrimSpace(fmtSemanticErrLine(env.Code, env.Message)),
		}
	}

	candidates := make([]map[string]any, 0, 2)
	candidates = append(candidates, root)
	if dm, ok := root["data"].(map[string]any); ok && dm != nil {
		candidates = append(candidates, dm)
	}

	for _, obj := range candidates {
		if se := semanticErrFromCandidate(obj); se != nil {
			return se
		}
	}
	return nil
}

// TwoXXSemanticErr describes failure-like content inside a nominally-successful JSON body.
type TwoXXSemanticErr struct {
	Standard *ErrorEnvelope // set when standard .error envelope is present at root
	Summary  string         // concise line for structured logs / triage
}

func semanticErrFromCandidate(o map[string]any) *TwoXXSemanticErr {
	success, succOK := unpackBoolFlexible(o["success"])

	var (
		hasErrPayload bool
		errMsg        string
		code          string
	)

	switch e := o["error"].(type) {
	case nil:
	case string:
		t := strings.TrimSpace(e)
		if t != "" {
			hasErrPayload = true
			errMsg = t
		}
	case map[string]any:
		hasErrPayload = true
		if c, ok := e["code"].(string); ok {
			code = strings.TrimSpace(c)
		}
		if m, ok := e["message"].(string); ok {
			errMsg = strings.TrimSpace(m)
		}
		if errMsg == "" {
			raw, err := json.Marshal(e)
			if err == nil {
				errMsg = string(raw)
				errMsg = truncateAt(errMsg, 512)
			}
		}
	default:
		raw, err := json.Marshal(e)
		if err == nil && strings.TrimSpace(string(raw)) != "null" && string(raw) != "{}" && string(raw) != "[]" {
			hasErrPayload = true
			errMsg = string(raw)
			errMsg = truncateAt(errMsg, 384)
		}
	}

	ctxSnippet := summarizeContextMessageField(o["context"])

	if succOK && success {
		if !hasErrPayload {
			return nil
		}
		out := summarizeParts(false, code, errMsg, ctxSnippet)
		return &TwoXXSemanticErr{Summary: out}
	}

	if succOK && !success {
		return &TwoXXSemanticErr{Summary: summarizeParts(true, code, errMsg, ctxSnippet)}
	}

	if hasErrPayload {
		return &TwoXXSemanticErr{Summary: summarizeParts(false, code, errMsg, ctxSnippet)}
	}

	return nil
}

func summarizeParts(successFalse bool, code, errMsg string, ctxMsg string) string {
	parts := make([]string, 0, 4)
	if successFalse {
		parts = append(parts, "success=false")
	}
	line := strings.TrimSpace(fmtSemanticErrLine(code, errMsg))
	if line != "" {
		parts = append(parts, line)
	}
	cm := strings.TrimSpace(ctxMsg)
	if cm != "" {
		parts = append(parts, "context.message="+cm)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ")
}

func fmtSemanticErrLine(code, msg string) string {
	switch {
	case code != "" && msg != "":
		return RedactString(code + ": " + msg)
	case msg != "":
		return RedactString(msg)
	case code != "":
		return RedactString(code)
	default:
		return ""
	}
}

func unpackBoolFlexible(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case json.Number:
		if i, err := b.Int64(); err == nil {
			return i != 0, true
		}
		return false, false
	case float64:
		return b != 0, true
	case string:
		s := strings.ToLower(strings.TrimSpace(b))
		if s == "" {
			return false, false
		}
		switch s {
		case "true", "1", "yes":
			return true, true
		case "false", "0", "no":
			return false, true
		default:
			return false, false
		}
	default:
		return false, false
	}
}

func summarizeContextMessageField(v any) string {
	m, ok := v.(map[string]any)
	if !ok || m == nil {
		return ""
	}
	if cm, ok := m["message"].(string); ok {
		s := strings.TrimSpace(cm)
		if s == "" {
			return summarizeContextMap(metaKeys(m, "message"))
		}
		s = truncateAt(s, maxContextMessageLogLen)
		return RedactString(s)
	}
	return summarizeContextMap(m)
}

func metaKeys(m map[string]any, skip string) map[string]any {
	out := make(map[string]any, len(m)-1)
	for k, v := range m {
		if k == skip {
			continue
		}
		out[k] = v
	}
	return out
}

func summarizeContextMap(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	show := keys
	const maxKeys = 12
	truncKeys := false
	if len(show) > maxKeys {
		show = show[:maxKeys]
		truncKeys = true
	}
	var sb strings.Builder
	sb.WriteByte('[')
	for i, k := range show {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(k)
		sb.WriteByte('=')

		raw, err := json.Marshal(m[k])
		if err != nil {
			sb.WriteString("?")
			continue
		}
		part := strings.TrimSpace(string(raw))
		if len(part) > 80 {
			part = part[:80] + "…"
		}
		sb.WriteString(RedactString(part))
	}
	if truncKeys {
		sb.WriteString(", …")
	}
	sb.WriteByte(']')
	s := sb.String()
	if len(s) > maxContextMessageLogLen {
		return s[:maxContextMessageLogLen] + "...[truncated]"
	}
	return s
}
