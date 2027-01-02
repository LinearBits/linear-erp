package service

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
)

type grantsAuthz struct {
	authztest.DenyAll
	g grants
}

func (a grantsAuthz) CheckPermission(ctx context.Context, resource, action string) error {
	return a.g.CheckPermission(ctx, resource, action)
}

type stubPredictionPool struct{}

func (stubPredictionPool) Query(context.Context, string, ...any) (pgx.Rows, error) { return nil, nil }
func (stubPredictionPool) QueryRow(context.Context, string, ...any) pgx.Row        { return nil }
func (stubPredictionPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}
func (stubPredictionPool) Begin(context.Context) (pgx.Tx, error)                         { return nil, nil }
func (stubPredictionPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) { return nil, nil }

var _ db.Pool = stubPredictionPool{}

func TestAssistantStatusAndRunAssistant_GateMLPredictionsOnCompanyScopeAndRBAC(t *testing.T) {
	erp := newERPFixture()
	// journalentry:view grants getProfitLoss (assistant topic) without granting any prediction task resource.
	journalOnly := grants{"journalentry:view": true}
	readerNoPreds := NewPredictionReader(stubPredictionPool{}).WithAuthz(grantsAuthz{g: journalOnly})

	svc, _, calls := assistant(t, erp, journalOnly, turn(`{
		"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-4-6",
		"content":[{"type":"text","text":"Profit is up."}],
		"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5}
	}`))
	svc.predictions = readerNoPreds

	withCo := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "u1"})
	st := svc.AssistantStatus(withCo)
	if !st.Available {
		t.Fatalf("expected assistant available via profit_loss, got %+v", st)
	}
	for _, topic := range st.Topics {
		if topic.Name == mlPredictionsToolName {
			t.Fatalf("ml_predictions exposed without task permission: %+v", st.Topics)
		}
	}

	if _, err := svc.Assist(withCo, question("profit?")); err != nil {
		t.Fatalf("Assist: %v", err)
	}
	if len(*calls) != 1 || slices.Contains(toolNames((*calls)[0].body), mlPredictionsToolName) {
		t.Fatalf("ml_predictions tool sent to Claude without permission: %v", toolNames((*calls)[0].body))
	}

	// Prediction task allowed, but CompanyID missing from scope -> gated off.
	withPredPerms := grants{"journalentry:view": true, "sale:view": true}
	svc.predictions = NewPredictionReader(stubPredictionPool{}).WithAuthz(grantsAuthz{g: withPredPerms})
	noCo := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", UserID: "u1"})
	for _, topic := range svc.AssistantStatus(noCo).Topics {
		if topic.Name == mlPredictionsToolName {
			t.Fatalf("ml_predictions exposed without company_id: %+v", topic)
		}
	}

	// CompanyID + prediction task permission -> exposed cleanly.
	found := false
	for _, topic := range svc.AssistantStatus(withCo).Topics {
		if topic.Name == mlPredictionsToolName {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected ml_predictions topic when company scoped and permitted, got %+v", svc.AssistantStatus(withCo).Topics)
	}
}

func TestChatValidation_RejectsBadRolesBlankAndOverlongAcrossProviders(t *testing.T) {
	calls := 0
	quota := &fakeQuota{}
	svc := NewService(config.Config{
		OpenAIAPIKey:    "sk-test",
		OpenAIModel:     "gpt-4o-mini",
		GeminiAPIKey:    "g-test",
		GeminiModel:     "gemini-1.5-flash",
		AnthropicAPIKey: "ak-test",
	}, quota).(*defaultService)
	svc.client.Transport = mockRoundTripper(func(*http.Request) (*http.Response, error) {
		calls++
		return nil, apperr.Internal("provider transport must not be called for invalid input", nil)
	})

	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	invalid := [][]types.ChatMessage{
		{},
		make([]types.ChatMessage, assistantMaxMessages+1),
		{{Role: "tool", Content: "hi"}},
		{{Role: "developer", Content: "hi"}},
		{{Role: "user", Content: "   \n  "}},
		{{Role: "system", Content: "only system"}},
	}
	for _, provider := range []string{types.ProviderOpenAI, types.ProviderGemini} {
		for _, msgs := range invalid {
			if _, err := svc.Chat(ctx, types.ChatRequest{Provider: provider, Messages: msgs}); apperr.HTTPStatus(err) != 400 {
				t.Fatalf("provider %s msgs %+v: err = %v (status %d), want 400", provider, msgs, err, apperr.HTTPStatus(err))
			}
		}
	}
	if _, err := (openAIClient{service: svc}).Chat(ctx, types.ChatRequest{Messages: []types.ChatMessage{{Role: "developer", Content: "x"}}}); apperr.HTTPStatus(err) != 400 {
		t.Fatalf("direct openAIClient invalid role err = %v, want 400", err)
	}
	if _, err := (geminiClient{service: svc}).Chat(ctx, types.ChatRequest{Messages: []types.ChatMessage{{Role: "tool", Content: "x"}}}); apperr.HTTPStatus(err) != 400 {
		t.Fatalf("direct geminiClient invalid role err = %v, want 400", err)
	}
	if calls != 0 || quota.calls != 0 {
		t.Fatalf("provider calls=%d quota=%d, want 0/0", calls, quota.calls)
	}
	if got := strings.TrimSpace(" ok "); got != "ok" {
		t.Fatal(got)
	}
}
