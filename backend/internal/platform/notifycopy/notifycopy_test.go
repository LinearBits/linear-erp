package notifycopy

import (
	"reflect"
	"testing"
)

func TestMetadataAddsTheTranslationContract(t *testing.T) {
	base := map[string]any{"source_event": "e1"}
	got := Metadata(base, "notifications.approval.requested.title", "notifications.approval.message", map[string]any{"reference": "PO-1"})
	want := map[string]any{
		"source_event": "e1",
		TitleKey:       "notifications.approval.requested.title",
		MessageKey:     "notifications.approval.message",
		Params:         map[string]any{"reference": "PO-1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if _, touched := base[TitleKey]; touched {
		t.Fatal("the caller's metadata must not be changed")
	}
	if got := Metadata(nil, "", "", nil); len(got) != 0 {
		t.Fatalf("empty contract = %#v, want nothing added", got)
	}
}
