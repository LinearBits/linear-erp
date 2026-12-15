package core

import (
	"encoding/base64"
	"testing"
	"time"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

func TestExecutionCursorRoundTrip(t *testing.T) {
	at := time.Date(2026, 10, 1, 9, 0, 0, 123456000, time.FixedZone("EEST", 3*3600))
	cursor := encodeExecutionCursor(wftypes.ExecutionPosition{CreatedAt: at, ID: "run|9"})
	got, ok := decodeExecutionCursor(cursor)
	if !ok || !got.CreatedAt.Equal(at) || got.ID != "run|9" {
		t.Fatalf("decode(%q) = %+v, %v", cursor, got, ok)
	}
	for _, bad := range []string{"nope", "", "bm8tc2VwYXJhdG9y", encodeRaw("2026-10-01T09:00:00Z|"), encodeRaw("yesterday|run-1")} {
		if _, ok := decodeExecutionCursor(bad); ok {
			t.Errorf("decodeExecutionCursor(%q) accepted a cursor this list never returned", bad)
		}
	}
}

func encodeRaw(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
