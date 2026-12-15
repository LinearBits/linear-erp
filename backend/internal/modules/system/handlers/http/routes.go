package systemhttp

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// Bounds on what a browser may write into the server log.
const (
	maxLogBatchSize     = 50
	logMessageMaxLen    = 500
	logCategoryMaxLen   = 64
	logStackMaxLen      = 4000
	logContextValMaxLen = 256
	logDataMaxBytes     = 2048
	webVitalURLMaxLen   = 512
	webVitalIDMaxLen    = 64
)

// clientText strips control characters and caps the length of browser-supplied text.
func clientText(s string, maxLen int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 && r != '\t' && r != '\n' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if len(s) > maxLen {
		return s[:maxLen] + "…"
	}
	return s
}

// Routes mounts the browser log sink and the anonymous web-vitals beacon.
type Routes struct {
	authz plugincaps.AuthorizationPort
}

// NewRoutes returns the system routes gated by authz.
func NewRoutes(authz plugincaps.AuthorizationPort) *Routes {
	return &Routes{authz: authz}
}

func (h *Routes) Mount(r chi.Router) {
	r.Post("/logs", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "auditlog", Action: plugincaps.ActionCreate,
		LogModule: "system", LogAction: "logs",
		Auth: h.authz,
	}, handleLogs))
}

func (h *Routes) MountPublic(r chi.Router) {
	// Anonymous: the beacon is sent with fetch keepalive during page unload and
	// carries no credentials. Only known metrics with bounded fields are accepted.
	r.Post("/system/web-vitals", handleWebVitals)
}

func (h *Routes) Routes() http.Handler {
	r := chi.NewRouter()
	h.Mount(r)
	return r
}

// frontendLogContext is the subset of the browser log context that is logged;
// other keys are dropped. Identity comes from the authenticated scope, not from here.
type frontendLogContext struct {
	URL           string `json:"url"`
	Version       string `json:"version"`
	SessionID     string `json:"sessionId"`
	CorrelationID string `json:"correlationId"`
	RequestID     string `json:"requestId"`
	OperationID   string `json:"operationId"`
	ShellScope    string `json:"shellScope"`
	PageName      string `json:"pageName"`
}

type frontendLog struct {
	Level    int                `json:"level"`
	Category string             `json:"category"`
	Message  string             `json:"message"`
	Data     json.RawMessage    `json:"data"`
	Stack    string             `json:"stack"`
	Context  frontendLogContext `json:"context"`
}

type logRequest struct {
	Logs []frontendLog `json:"logs"`
}

var frontendLogLevels = map[int]slog.Level{
	0: slog.LevelDebug,
	1: slog.LevelInfo,
	2: slog.LevelWarn,
	3: slog.LevelError,
	4: slog.LevelError,
}

func handleLogs(ctx context.Context, req logRequest) (any, error) {
	if len(req.Logs) > maxLogBatchSize {
		return nil, apperr.BadRequest("a batch holds at most 50 log entries")
	}
	for _, l := range req.Logs {
		level, ok := frontendLogLevels[l.Level]
		if !ok {
			return nil, apperr.Validation("log level must be 0-4")
		}
		c := l.Context
		attrs := []slog.Attr{
			slog.String("source", "frontend"),
			slog.String("category", clientText(l.Category, logCategoryMaxLen)),
			slog.String("session_id", clientText(c.SessionID, logContextValMaxLen)),
			slog.String("page_url", clientText(c.URL, logContextValMaxLen)),
			slog.String("page_name", clientText(c.PageName, logContextValMaxLen)),
			slog.String("app_version", clientText(c.Version, logContextValMaxLen)),
			slog.String("shell_scope", clientText(c.ShellScope, logContextValMaxLen)),
			slog.String("client_correlation_id", clientText(c.CorrelationID, logContextValMaxLen)),
			slog.String("client_request_id", clientText(c.RequestID, logContextValMaxLen)),
			slog.String("client_operation_id", clientText(c.OperationID, logContextValMaxLen)),
		}
		if l.Stack != "" {
			attrs = append(attrs, slog.String("stack", clientText(l.Stack, logStackMaxLen)))
		}
		if len(l.Data) > 0 && string(l.Data) != "null" {
			if len(l.Data) > logDataMaxBytes {
				attrs = append(attrs, slog.Int("data_bytes_dropped", len(l.Data)))
			} else {
				attrs = append(attrs, slog.String("data", string(l.Data)))
			}
		}
		logging.L(ctx).LogAttrs(ctx, level, "[FE] "+clientText(l.Message, logMessageMaxLen), attrs...)
	}
	return map[string]any{"status": "ok", "count": len(req.Logs)}, nil
}

type webVitalRequest struct {
	Metric         string  `json:"metric"`
	Value          float64 `json:"value"`
	Rating         string  `json:"rating"`
	Delta          float64 `json:"delta"`
	ID             string  `json:"id"`
	NavigationType string  `json:"navigationType"`
	Scope          string  `json:"scope"`
	URL            string  `json:"url"`
	Ts             int64   `json:"ts"`
}

var (
	webVitalMetrics  = map[string]bool{"CLS": true, "FCP": true, "INP": true, "LCP": true, "TTFB": true}
	webVitalRatings  = map[string]bool{"good": true, "needs-improvement": true, "poor": true}
	webVitalScopes   = map[string]bool{"admin": true, "pos": true}
	webVitalNavTypes = map[string]bool{
		"navigate": true, "reload": true, "back-forward": true, "back-forward-cache": true,
		"prerender": true, "restore": true,
	}
)

func (req webVitalRequest) validate() error {
	switch {
	case !webVitalMetrics[req.Metric]:
		return apperr.Validation("unknown web-vitals metric")
	case !webVitalRatings[req.Rating]:
		return apperr.Validation("unknown web-vitals rating")
	case !webVitalScopes[req.Scope]:
		return apperr.Validation("unknown web-vitals scope")
	case req.NavigationType != "" && !webVitalNavTypes[req.NavigationType]:
		return apperr.Validation("unknown web-vitals navigation type")
	case math.IsNaN(req.Value) || math.IsInf(req.Value, 0) || req.Value < 0:
		return apperr.Validation("web-vitals value must be a non-negative number")
	case math.IsNaN(req.Delta) || math.IsInf(req.Delta, 0):
		return apperr.Validation("web-vitals delta must be a number")
	}
	return nil
}

func handleWebVitals(w http.ResponseWriter, r *http.Request) {
	logging.SetRequestLogTarget(r.Context(), "system", "web_vitals")

	var req webVitalRequest
	if err := platformhttp.DecodeJSONStrict(r, &req); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	if err := req.validate(); err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}

	ctx := logging.WithOperation(r.Context(), "system", "web_vitals")
	logging.L(ctx).LogAttrs(
		ctx, slog.LevelDebug, "[FE] web_vitals",
		slog.String("metric", req.Metric),
		slog.Float64("value", req.Value),
		slog.String("rating", req.Rating),
		slog.Float64("delta", req.Delta),
		slog.String("sample_id", clientText(req.ID, webVitalIDMaxLen)),
		slog.String("navigation_type", req.NavigationType),
		slog.String("pwa_scope", req.Scope),
		slog.String("page_path", clientText(req.URL, webVitalURLMaxLen)),
		slog.Int64("client_ts", req.Ts),
	)

	platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}
