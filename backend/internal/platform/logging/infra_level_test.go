package logging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestInfraLevel(t *testing.T) {
	if InfraLevel(nil) != slog.LevelError {
		t.Fatal("nil")
	}
	if InfraLevel(context.Canceled) != slog.LevelInfo {
		t.Fatal("canceled")
	}
	if InfraLevel(errors.New("db")) != slog.LevelError {
		t.Fatal("db")
	}
}

func TestInfraEventDoesNotRaiseAnErrorForACallerThatLeft(t *testing.T) {
	left, cancel := context.WithCancel(context.Background())
	cancel()
	late, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	for _, tc := range []struct {
		name string
		ctx  context.Context
		err  error
		want string
	}{
		{"closed page", left, fmt.Errorf("query: %w", context.Canceled), "INFO"},
		{"a real failure beside it", left, errors.New("relation does not exist"), "ERROR"},
		{"timeout", late, fmt.Errorf("query: %w", context.DeadlineExceeded), "ERROR"},
		{"canceled work of a live request", context.Background(), context.Canceled, "ERROR"},
	} {
		var out bytes.Buffer
		ctx := context.WithValue(tc.ctx, loggerKey, slog.New(slog.NewJSONHandler(&out, nil)))
		LogInfraFailure(ctx, "db.list.failed", "repo", "query", tc.err)
		if !strings.Contains(out.String(), `"level":"`+tc.want+`"`) {
			t.Errorf("%s: %s, want %s", tc.name, strings.TrimSpace(out.String()), tc.want)
		}
	}
}
