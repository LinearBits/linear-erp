package entityplugin

import (
	"encoding/json"
	"net/http"
)

// StatusHandler serves GET /status for promoted entity plugins.
type StatusHandler struct {
	ID    string
	Title string
}

// NewStatusHandler constructs a shared plugin status handler.
func NewStatusHandler(id, title string) *StatusHandler {
	return &StatusHandler{ID: id, Title: title}
}

func (h *StatusHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status": "ok",
		"plugin": h.ID,
		"title":  h.Title,
	})
}
