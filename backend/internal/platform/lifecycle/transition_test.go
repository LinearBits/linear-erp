package lifecycle

import (
	"context"
	"strings"
	"testing"
)

func TestApplyTransition_happyPath(t *testing.T) {
	data := map[string]any{"status": "draft", "name": "x"}
	err := ApplyTransition(context.Background(), data, Transition{
		EntityLabel:    "campaign",
		From:           []string{"draft"},
		To:             "active",
		TimestampField: "launched_at",
		DefaultFrom:    "draft",
		FromMessage:    "only draft campaigns can be launched",
	}, func(_ context.Context, d map[string]any) error {
		if d["status"] != "active" {
			t.Fatalf("normalize saw status=%v", d["status"])
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ApplyTransition: %v", err)
	}
	if data["status"] != "active" {
		t.Fatalf("status=%v", data["status"])
	}
	if ts, _ := data["launched_at"].(string); ts == "" {
		t.Fatal("expected launched_at timestamp")
	}
}

func TestApplyTransition_nilData(t *testing.T) {
	err := ApplyTransition(context.Background(), nil, Transition{
		EntityLabel:     "campaign",
		RequiredMessage: "campaign is required",
		To:              "active",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "campaign is required") {
		t.Fatalf("got %v", err)
	}
}

func TestApplyTransition_wrongFrom(t *testing.T) {
	data := map[string]any{"status": "paused"}
	err := ApplyTransition(context.Background(), data, Transition{
		EntityLabel: "campaign",
		From:        []string{"draft"},
		To:          "active",
		FromMessage: "only draft campaigns can be launched",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "only draft campaigns can be launched") {
		t.Fatalf("got %v", err)
	}
}

func TestApplyTransition_already(t *testing.T) {
	data := map[string]any{"status": "paused"}
	err := ApplyTransition(context.Background(), data, Transition{
		EntityLabel:    "campaign",
		From:           []string{"active"},
		To:             "paused",
		AlreadyMessage: "campaign is already paused",
		FromMessage:    "only active campaigns can be paused",
	}, nil)
	if err == nil || !strings.Contains(err.Error(), "campaign is already paused") {
		t.Fatalf("got %v", err)
	}
}

func TestApplyTransition_idempotent(t *testing.T) {
	data := map[string]any{"status": "active", "launched_at": "old"}
	err := ApplyTransition(context.Background(), data, Transition{
		EntityLabel:     "campaign",
		From:            []string{"draft"},
		To:              "active",
		TimestampField:  "launched_at",
		AllowIdempotent: true,
	}, func(context.Context, map[string]any) error {
		t.Fatal("normalize should not run on idempotent success")
		return nil
	})
	if err != nil {
		t.Fatalf("ApplyTransition: %v", err)
	}
	if data["launched_at"] != "old" {
		t.Fatalf("timestamp should not change: %v", data["launched_at"])
	}
}

func TestStatusOf(t *testing.T) {
	if got := StatusOf(map[string]any{"status": " Draft "}, "x"); got != "draft" {
		t.Fatalf("got %q", got)
	}
	if got := StatusOf(map[string]any{}, "draft"); got != "draft" {
		t.Fatalf("got %q", got)
	}
}
