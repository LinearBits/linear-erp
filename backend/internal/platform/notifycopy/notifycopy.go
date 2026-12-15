// Package notifycopy is the contract between a notification producer and the
// client that shows the notification in the reader's language. A producer
// writes its title and message in English, as before, and adds to the
// notification's metadata the translation keys and parameters the client
// renders them from (frontend components/notifications/notificationCopy.ts).
// A client without the keys, or without a translation for them, shows the
// English text.
package notifycopy

import "maps"

// Metadata keys.
const (
	// TitleKey is the translation key of the title.
	TitleKey = "title_key"
	// MessageKey is the translation key of the message.
	MessageKey = "message_key"
	// Params holds the values the translations interpolate ({{name}}).
	Params = "params"
)

// Metadata returns metadata with the translation keys and params added. A
// nil metadata starts empty; metadata itself is not changed.
func Metadata(metadata map[string]any, titleKey, messageKey string, params map[string]any) map[string]any {
	out := maps.Clone(metadata)
	if out == nil {
		out = map[string]any{}
	}
	if titleKey != "" {
		out[TitleKey] = titleKey
	}
	if messageKey != "" {
		out[MessageKey] = messageKey
	}
	if len(params) > 0 {
		out[Params] = params
	}
	return out
}
