package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

func SetLogLevel(level slog.Level) {
	logging.SetLevel(level)
	ctx := logging.RootContext("http", "admin")
	logging.InfraEvent(
		ctx, slog.LevelInfo, "http.admin.log_level_changed",
		slog.String("new_level", level.String()),
	)
}

func GetLogLevel() slog.Level {
	return logging.GetLevel()
}

func HandleSetLogLevel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Level string `json:"level"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		RespondError(w, r, apperr.BadRequest("invalid_json"))
		return
	}

	var level slog.Level
	switch body.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		RespondError(w, r, apperr.BadRequest("invalid_level"))
		return
	}

	SetLogLevel(level)
	RespondJSON(w, http.StatusOK, map[string]any{
		"level":   body.Level,
		"success": true,
		"valid":   []string{"debug", "info", "warn", "error"},
	})
}

func HandleGetLogLevel(w http.ResponseWriter, r *http.Request) {
	level := GetLogLevel()
	RespondJSON(w, http.StatusOK, map[string]any{"level": level.String()})
}
