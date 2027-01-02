package aihttp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	aitypes "github.com/LinearBits/linear-erp/internal/modules/ai/types"
	platformauth "github.com/LinearBits/linear-erp/internal/platform/authcore"
)

type chatProbeService struct {
	aitypes.Service
	called bool
}

func (s *chatProbeService) Chat(context.Context, aitypes.ChatRequest) (*aitypes.GenerateResponse, error) {
	s.called = true
	return &aitypes.GenerateResponse{Text: "ok"}, nil
}

func TestChatRoute_ValidatesCountRolesAndContent(t *testing.T) {
	cases := []struct {
		name string
		msgs []aitypes.ChatMessage
	}{
		{
			name: "too many messages",
			msgs: make([]aitypes.ChatMessage, maxChatMessages+1),
		},
		{
			name: "unsupported role",
			msgs: []aitypes.ChatMessage{{Role: "tool", Content: "hi"}},
		},
		{
			name: "whitespace only",
			msgs: []aitypes.ChatMessage{{Role: "user", Content: "   \n\t  "}},
		},
		{
			name: "system only",
			msgs: []aitypes.ChatMessage{{Role: "system", Content: "be helpful"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &chatProbeService{}
			r := chi.NewRouter()
			r.Route("/ai", func(r chi.Router) {
				NewRoutes(svc, nil, allowOnlyAI{}).Mount(r)
			})
			body, err := json.Marshal(aitypes.ChatRequest{Messages: tc.msgs})
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/ai/chat", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req = req.WithContext(context.WithValue(req.Context(), platformauth.ClaimsContextKey, &platformauth.Claims{
				UserID: "u1", TenantID: "t1", Role: "staff",
			}))
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d (%s), want 400 (body: %s)", rec.Code, strings.TrimSpace(rec.Body.String()), rec.Body.String())
			}
			if svc.called {
				t.Fatal("svc.Chat must not be called for invalid chat payload")
			}
		})
	}
}
