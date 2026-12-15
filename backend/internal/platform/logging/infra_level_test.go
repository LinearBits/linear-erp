package logging

import (
	"context"
	"errors"
	"log/slog"
	"testing"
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
