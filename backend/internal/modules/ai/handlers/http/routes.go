package aihttp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	aitypes "github.com/LinearBits/linear-erp/internal/modules/ai/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// maxAIBodyBytes bounds the request body for AI endpoints. They proxy to paid
// LLM APIs on the platform key, so the body is capped to limit per-request
// token cost and prompt-injection surface.
const maxAIBodyBytes = 256 * 1024 // 256 KB

// maxChatMessageBytes is the maximum length of a single chat message.
const maxChatMessageBytes = 4096

// maxChatMessages bounds the conversation length on POST /ai/chat.
const maxChatMessages = 40

// maxAssistantAnswerBytes is the most of one of its own earlier answers the
// assistant takes back with a follow-up question. An answer can be longer
// than a typed message.
const maxAssistantAnswerBytes = 16 * 1024

// PredictionProvider reads ML predictions stored in erp.ml_predictions.
type PredictionProvider interface {
	List(ctx context.Context, task, entityType, entityID string, limit int) ([]aitypes.PredictionRecord, error)
	Summary(ctx context.Context) ([]aitypes.PredictionTaskSummary, error)
}

// Routes mounts the AI HTTP handlers.
type Routes struct {
	svc         aitypes.Service
	assistant   aitypes.Assistant
	reports     aitypes.ReportPlanner
	bills       aitypes.BillReader
	predictions PredictionProvider
	authz       plugincaps.AuthorizationPort
}

// WithPredictions attaches read-only ML prediction endpoints (/ai/predictions).
func (h *Routes) WithPredictions(predictions PredictionProvider) *Routes {
	h.predictions = predictions
	return h
}

// WithBills adds the route that reads a supplier bill off an uploaded file.
func (h *Routes) WithBills(bills aitypes.BillReader) *Routes {
	h.bills = bills
	return h
}

// maxBillUploadBytes is the largest document sent to be read; the reader
// refuses what a bill cannot be read from.
const maxBillUploadBytes = 11 << 20

// handleBillFile reads a bill off the multipart field "file". The document is
// not stored: whoever saves the bill keeps the file with it.
func (h *Routes) handleBillFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.SetRequestLogTarget(ctx, "ai", "bill")
	resp, err := func() (*aitypes.BillExtractResponse, error) {
		if platformhttp.UserFromContext(ctx) == nil {
			return nil, apperr.Unauthorized("not authenticated")
		}
		if err := h.authz.CheckPermission(ctx, "ai", plugincaps.ActionView); err != nil {
			return nil, err
		}
		if err := h.authz.CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
			return nil, err
		}
		up, err := platformhttp.ReadUpload(w, r, maxBillUploadBytes)
		if err != nil {
			return nil, err
		}
		defer up.Close()
		document, err := io.ReadAll(up.File)
		if err != nil {
			return nil, apperr.Internal("read upload", err)
		}
		return h.bills.ExtractBill(ctx, aitypes.BillExtractRequest{FileName: up.Name, Document: document})
	}()
	if err != nil {
		platformhttp.RespondError(w, r, err)
		return
	}
	platformhttp.RespondJSON(w, http.StatusOK, resp)
}

// maxReportQuestionBytes is the longest question a report is made from.
const maxReportQuestionBytes = 2000

// WithReports adds the route that makes a report from a question.
func (h *Routes) WithReports(reports aitypes.ReportPlanner) *Routes {
	h.reports = reports
	return h
}

// NewRoutes returns the AI routes, gated by authz. assistant may be nil: the
// assistant routes are then not mounted.
func NewRoutes(svc aitypes.Service, assistant aitypes.Assistant, authz plugincaps.AuthorizationPort) *Routes {
	return &Routes{svc: svc, assistant: assistant, authz: authz}
}

// Mount registers POST /chat, the plain conversation, and the assistant that
// answers from the workspace's data: GET /assistant (whether it can answer
// the caller, and about what) and POST /assistant (a question). With a report
// planner it also registers POST /report: a report made from a question. With
// a bill reader it registers POST /bill: a supplier bill read off an upload,
// and POST /bill/files: one read off the document sent with the request.
func (h *Routes) Mount(r interface {
	Get(string, http.HandlerFunc)
	Post(string, http.HandlerFunc)
}) {
	if h.assistant != nil {
		r.Get("/assistant", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
			Resource: "ai", Action: plugincaps.ActionView,
			LogModule: "ai", LogAction: "assistant_status",
			Auth: h.authz,
		}, func(ctx context.Context, _ *http.Request) (any, error) {
			return h.assistant.AssistantStatus(ctx), nil
		}))
		r.Post("/assistant", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
			Resource: "ai", Action: plugincaps.ActionView,
			LogModule: "ai", LogAction: "assistant",
			Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxAIBodyBytes,
		}, func(ctx context.Context, req aitypes.AssistRequest) (any, error) {
			if len(req.Messages) == 0 {
				return nil, apperr.BadRequest("a question is required")
			}
			for _, msg := range req.Messages {
				limit := maxChatMessageBytes
				if strings.EqualFold(strings.TrimSpace(msg.Role), "assistant") {
					limit = maxAssistantAnswerBytes
				}
				if len(msg.Content) > limit {
					return nil, apperr.Validation(fmt.Sprintf("A message is longer than %d bytes", limit))
				}
			}
			return h.assistant.Assist(ctx, req)
		}))
	}
	if h.reports != nil {
		r.Post("/report", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
			Resource: "ai", Action: plugincaps.ActionView,
			LogModule: "ai", LogAction: "report",
			Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxAIBodyBytes,
		}, func(ctx context.Context, req aitypes.ReportRequest) (any, error) {
			if strings.TrimSpace(req.Question) == "" {
				return nil, apperr.BadRequest("say what the report should show")
			}
			if len(req.Question) > maxReportQuestionBytes {
				return nil, apperr.Validation(fmt.Sprintf("The question is longer than %d bytes", maxReportQuestionBytes))
			}
			return h.reports.PlanReport(ctx, req)
		}))
	}
	if h.bills != nil {
		r.Post("/bill", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
			Resource: "ai", Action: plugincaps.ActionView,
			LogModule: "ai", LogAction: "bill",
			Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxAIBodyBytes,
		}, func(ctx context.Context, req aitypes.BillExtractRequest) (any, error) {
			// A bill is read to be entered: whoever may not enter one has no
			// use for the reading, and it costs the workspace's AI budget.
			if err := h.authz.CheckPermission(ctx, "invoice", plugincaps.ActionCreate); err != nil {
				return nil, err
			}
			if strings.TrimSpace(req.FileKey) == "" {
				return nil, apperr.BadRequest("file_key is required")
			}
			return h.bills.ExtractBill(ctx, req)
		}))
		r.Post("/bill/files", h.handleBillFile)
	}
	r.Post("/chat", platformhttp.HandleJSON(platformhttp.HandleJSONOptions{
		Resource: "ai", Action: plugincaps.ActionView,
		LogModule: "ai", LogAction: "chat",
		Auth: h.authz, StrictDecode: true, MaxBodyBytes: maxAIBodyBytes,
	}, func(ctx context.Context, req aitypes.ChatRequest) (any, error) {
		if len(req.Messages) == 0 {
			return nil, apperr.BadRequest("chat messages are required")
		}
		if len(req.Messages) > maxChatMessages {
			return nil, apperr.BadRequest(fmt.Sprintf("a conversation holds at most %d messages; start a new one", maxChatMessages))
		}
		nonEmpty := 0
		for _, msg := range req.Messages {
			if utf8.RuneCountInString(msg.Content) > maxChatMessageBytes {
				return nil, apperr.Validation("Message exceeds maximum length of 4096 characters")
			}
			switch strings.ToLower(strings.TrimSpace(msg.Role)) {
			case "system", "user", "assistant", "model":
			default:
				return nil, apperr.BadRequest("a chat message's role must be system, user, assistant or model")
			}
			if strings.TrimSpace(msg.Content) != "" {
				if !strings.EqualFold(strings.TrimSpace(msg.Role), "system") {
					nonEmpty++
				}
			}
		}
		if nonEmpty == 0 {
			return nil, apperr.BadRequest("chat messages require at least one user or assistant message")
		}
		return h.svc.Chat(ctx, req)
	}))
	if h.predictions != nil {
		r.Get("/predictions", func(w http.ResponseWriter, req *http.Request) {
			ctx := req.Context()
			logging.SetRequestLogTarget(ctx, "ai", "predictions")
			if platformhttp.UserFromContext(ctx) == nil {
				platformhttp.RespondError(w, req, apperr.Unauthorized("not authenticated"))
				return
			}
			if err := h.authz.CheckPermission(ctx, "ai", plugincaps.ActionView); err != nil {
				platformhttp.RespondError(w, req, err)
				return
			}
			q := req.URL.Query()
			task := strings.TrimSpace(q.Get("task"))
			entityType := strings.TrimSpace(q.Get("entity_type"))
			if task != "" {
				res, ok := aitypes.PredictionTaskResource(task)
				if !ok {
					platformhttp.RespondError(w, req, apperr.Forbidden("unknown or disallowed prediction task"))
					return
				}
				if err := h.authz.CheckPermission(ctx, res, plugincaps.ActionView); err != nil {
					platformhttp.RespondError(w, req, err)
					return
				}
			}
			if entityType != "" {
				res, ok := aitypes.PredictionEntityResource(entityType)
				if !ok {
					platformhttp.RespondError(w, req, apperr.Forbidden("unknown or disallowed prediction entity type"))
					return
				}
				if err := h.authz.CheckPermission(ctx, res, plugincaps.ActionView); err != nil {
					platformhttp.RespondError(w, req, err)
					return
				}
			}
			limit := 50
			if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
				if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
					limit = n
				}
			}
			rows, err := h.predictions.List(ctx, task, entityType, q.Get("entity_id"), limit)
			if err != nil {
				platformhttp.RespondError(w, req, err)
				return
			}
			platformhttp.RespondJSON(w, http.StatusOK, map[string]any{"predictions": rows, "count": len(rows)})
		})
		r.Get("/predictions/summary", platformhttp.HandleJSONNoBody(platformhttp.HandleJSONOptions{
			Resource: "ai", Action: plugincaps.ActionView,
			LogModule: "ai", LogAction: "predictions_summary",
			Auth: h.authz,
		}, func(ctx context.Context, _ *http.Request) (any, error) {
			rows, err := h.predictions.Summary(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"tasks": rows, "count": len(rows)}, nil
		}))
	}
}
