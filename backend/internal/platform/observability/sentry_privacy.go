package observability

import (
	"fmt"
	"strings"

	"github.com/getsentry/sentry-go"
	sentryattribute "github.com/getsentry/sentry-go/attribute"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

const maxSentryStringLength = 4096

func privacySafeSentryString(value string) string {
	value = logging.RedactString(value)
	if len(value) > maxSentryStringLength {
		return value[:maxSentryStringLength] + "...[truncated]"
	}
	return value
}

func unsafeSentryField(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" || logging.IsSensitiveKey(key) {
		return true
	}
	if key == "path" || key == "url" || key == "client_ip" || key == "remote_addr" || key == "user_agent_prefix" {
		return true
	}
	for _, token := range []string{"body", "payload", "query", "cookie", "header"} {
		if strings.Contains(key, token) {
			return true
		}
	}
	return false
}

func sanitizeSentryEvent(event *sentry.Event) *sentry.Event {
	if event == nil {
		return nil
	}

	event.Message = privacySafeSentryString(event.Message)
	event.Transaction = privacySafeSentryString(event.Transaction)
	event.Attachments = nil
	for i := range event.Exception {
		event.Exception[i].Value = privacySafeSentryString(event.Exception[i].Value)
	}
	for i := range event.Fingerprint {
		event.Fingerprint[i] = privacySafeSentryString(event.Fingerprint[i])
	}

	for key, value := range event.Tags {
		if unsafeSentryField(key) {
			delete(event.Tags, key)
			continue
		}
		event.Tags[key] = privacySafeSentryString(value)
	}
	for key, value := range event.Contexts {
		if unsafeSentryField(key) {
			delete(event.Contexts, key)
			continue
		}
		event.Contexts[key] = sanitizeSentryMap(value, 0)
	}
	for _, breadcrumb := range event.Breadcrumbs {
		sanitizeSentryBreadcrumb(breadcrumb)
	}
	for _, span := range event.Spans {
		if span == nil {
			continue
		}
		for key, value := range span.Tags {
			if unsafeSentryField(key) {
				delete(span.Tags, key)
				continue
			}
			span.Tags[key] = privacySafeSentryString(value)
		}
		span.Data = sanitizeSentryMap(span.Data, 0)
	}

	if event.Request != nil {
		event.Request.URL = ""
		event.Request.Data = ""
		event.Request.QueryString = ""
		event.Request.Cookies = ""
		event.Request.Headers = nil
		event.Request.Env = nil
	}
	event.User = sentry.User{ID: privacySafeSentryString(event.User.ID)}
	return event
}

func sanitizeSentryBreadcrumb(breadcrumb *sentry.Breadcrumb) *sentry.Breadcrumb {
	if breadcrumb == nil {
		return nil
	}
	breadcrumb.Message = privacySafeSentryString(breadcrumb.Message)
	breadcrumb.Category = privacySafeSentryString(breadcrumb.Category)
	breadcrumb.Data = sanitizeSentryMap(breadcrumb.Data, 0)
	return breadcrumb
}

func sanitizeSentryMap(input map[string]any, depth int) map[string]any {
	if input == nil {
		return nil
	}
	if depth >= 4 {
		return map[string]any{"truncated": true}
	}
	out := make(map[string]any, len(input))
	count := 0
	for key, value := range input {
		if count >= 64 || unsafeSentryField(key) {
			continue
		}
		out[key] = sanitizeSentryValue(value, depth+1)
		count++
	}
	return out
}

func sanitizeSentryValue(value any, depth int) any {
	if depth >= 4 {
		return "[truncated]"
	}
	switch typed := value.(type) {
	case string:
		return privacySafeSentryString(typed)
	case error:
		return privacySafeSentryString(typed.Error())
	case map[string]any:
		return sanitizeSentryMap(typed, depth)
	case map[string]string:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			if !unsafeSentryField(key) {
				out[key] = privacySafeSentryString(item)
			}
		}
		return out
	case []any:
		limit := len(typed)
		if limit > 64 {
			limit = 64
		}
		out := make([]any, 0, limit)
		for _, item := range typed[:limit] {
			out = append(out, sanitizeSentryValue(item, depth+1))
		}
		return out
	case []string:
		limit := len(typed)
		if limit > 64 {
			limit = 64
		}
		out := make([]string, limit)
		for i, item := range typed[:limit] {
			out[i] = privacySafeSentryString(item)
		}
		return out
	default:
		return typed
	}
}

func sanitizeSentryLog(event *sentry.Log) *sentry.Log {
	if event == nil {
		return nil
	}
	event.Body = privacySafeSentryString(event.Body)
	for key, value := range event.Attributes {
		if unsafeSentryField(key) {
			delete(event.Attributes, key)
			continue
		}
		event.Attributes[key] = sanitizeSentryAttribute(value)
	}
	return event
}

func sanitizeSentryAttribute(value sentryattribute.Value) sentryattribute.Value {
	switch value.Type() {
	case sentryattribute.STRING:
		return sentryattribute.StringValue(privacySafeSentryString(value.AsString()))
	case sentryattribute.STRINGSLICE:
		values := value.AsStringSlice()
		for i := range values {
			values[i] = privacySafeSentryString(values[i])
		}
		return sentryattribute.StringSliceValue(values)
	default:
		return value
	}
}

func sentryStringValue(value any) string {
	return privacySafeSentryString(fmt.Sprint(value))
}
