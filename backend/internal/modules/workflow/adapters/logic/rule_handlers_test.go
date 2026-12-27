package logic

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	platformhttp "github.com/LinearBits/linear-erp/internal/platform/http"
)

var errNoSuchRule = errors.New("workflow: not found")

// ruleCalls is a service that keeps what it was asked and answers with err.
type ruleCalls struct {
	stubLogicService
	err   error
	calls []string
	tried TryRuleRequest
	reset ResetLogicStepsRequest
	limit int
}

func (s *ruleCalls) called(name string) (any, error) {
	s.calls = append(s.calls, name)
	return map[string]any{"called": name}, s.err
}

func (s *ruleCalls) ListRulePlaces(context.Context) (any, error) { return s.called("places") }

func (s *ruleCalls) RuleGuide(_ context.Context, logicKey string) (any, error) {
	return s.called("guide " + logicKey)
}

func (s *ruleCalls) TryRule(_ context.Context, logicKey string, req TryRuleRequest) (any, error) {
	s.tried = req
	return s.called("try " + logicKey)
}

func (s *ruleCalls) ExecuteLogic(_ context.Context, logicKey string, _ ExecuteLogicRequest) (any, error) {
	return s.called("run " + logicKey)
}

func (s *ruleCalls) UnpublishLogic(_ context.Context, logicKey string) (any, error) {
	return s.called("unpublish " + logicKey)
}

func (s *ruleCalls) ResetLogicSteps(_ context.Context, logicKey string, req ResetLogicStepsRequest) (any, error) {
	s.reset = req
	return s.called("reset " + logicKey)
}

func (s *ruleCalls) ListRecordDecisions(_ context.Context, entityType, entityID string, limit int) (any, error) {
	s.limit = limit
	_, err := s.called("decisions " + entityType + "/" + entityID)
	return []string(nil), err
}

// ruleRoutes serves the rule routes to a person who may do what may allows:
// "view", "edit" or "publish".
func ruleRoutes(svc LogicService, may ...string) http.Handler {
	allowed := func(what string) func(context.Context) error {
		return func(context.Context) error {
			for _, held := range may {
				if held == what {
					return nil
				}
			}
			return apperr.Forbidden("you may not " + what + " rules")
		}
	}
	h := NewLogicHTTP(LogicHTTPDeps{
		Svc: svc, VerifyTenant: func(*http.Request) error { return nil },
		CheckLogicView: allowed("view"), CheckLogicEdit: allowed("edit"), CheckLogicPublish: allowed("publish"),
		OnlyATable: func(logicKey string) bool { return logicKey != "pricing.resolve" },
		RespondErr: platformhttp.RespondError, DecodeJSON: platformhttp.DecodeJSON, ErrNotFound: errNoSuchRule,
	})
	r := chi.NewRouter()
	r.Get("/logic/places", h.ListRulePlaces)
	r.Get("/logic/{logicKey}/guide", h.GetRuleGuide)
	r.Post("/logic/{logicKey}/try", h.TryRule)
	r.Post("/logic/{logicKey}/simulate", h.SimulateLogic)
	r.Post("/logic/{logicKey}/execute", h.ExecuteLogic)
	r.Post("/logic/{logicKey}/unpublish", h.UnpublishLogic)
	r.Post("/logic/{logicKey}/steps/reset", h.ResetLogicSteps)
	r.Get("/logic-executions", h.ListRecordDecisions)
	return r
}

func askRules(routes http.Handler, method, target, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	return rec
}

// Reading what rules can do and trying one needs the permission to see rules,
// changing their steps, or trying one that runs steps, the permission to change
// them, and turning one off the permission to publish.
func TestRuleRoutesNeedTheirPermission(t *testing.T) {
	for _, route := range []struct{ method, target, needs, call string }{
		{http.MethodGet, "/logic/places", "view", "places"},
		{http.MethodGet, "/logic/record.salesorder.create/guide", "view", "guide record.salesorder.create"},
		{http.MethodPost, "/logic/record.salesorder.create/try", "view", "try record.salesorder.create"},
		{http.MethodPost, "/logic/sales.credit_check/simulate", "view", "run sales.credit_check"},
		{http.MethodPost, "/logic/pricing.resolve/simulate", "edit", "run pricing.resolve"},
		{http.MethodPost, "/logic/sales.credit_check/execute", "edit", "run sales.credit_check"},
		{http.MethodPost, "/logic/record.salesorder.create/unpublish", "publish", "unpublish record.salesorder.create"},
		{http.MethodPost, "/logic/pricing.resolve/steps/reset", "edit", "reset pricing.resolve"},
		{http.MethodGet, "/logic-executions?entityType=SalesOrder&entityId=so-1", "view", "decisions SalesOrder/so-1"},
	} {
		for _, held := range []string{"view", "edit", "publish"} {
			svc := &ruleCalls{}
			rec := askRules(ruleRoutes(svc, held), route.method, route.target, `{}`)
			if held == route.needs {
				if rec.Code != http.StatusOK || len(svc.calls) != 1 || svc.calls[0] != route.call {
					t.Errorf("%s with %q: status %d, calls %v, want %q", route.target, held, rec.Code, svc.calls, route.call)
				}
				continue
			}
			if rec.Code != http.StatusForbidden || len(svc.calls) != 0 {
				t.Errorf("%s with %q alone: status %d, calls %v, want it refused before the rule is read", route.target, held, rec.Code, svc.calls)
			}
		}
	}
}

func TestRuleRoutesNameWhatIsMissing(t *testing.T) {
	routes := ruleRoutes(&ruleCalls{err: errNoSuchRule}, "view", "edit", "publish")
	for _, route := range []struct{ method, target, says string }{
		{http.MethodGet, "/logic/action.launchRocket/guide", resourceRule},
		{http.MethodPost, "/logic/action.launchRocket/try", resourceRule},
		{http.MethodPost, "/logic/action.launchRocket/unpublish", resourceRule},
	} {
		rec := askRules(routes, route.method, route.target, `{}`)
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), route.says+" not found") {
			t.Errorf("%s: status %d, body %s, want a 404 that names the %s", route.target, rec.Code, rec.Body, route.says)
		}
	}
	refused := askRules(ruleRoutes(&ruleCalls{err: apperr.Validation("choose a record to try the rule on")}, "view"),
		http.MethodPost, "/logic/record.invoice.update/try", `{}`)
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), "choose a record") {
		t.Errorf("a trial without a record: status %d, body %s, want the service's own words", refused.Code, refused.Body)
	}
}

func TestTryRulePassesOnWhatIsTried(t *testing.T) {
	svc := &ruleCalls{}
	routes := ruleRoutes(svc, "view", "edit")
	rec := askRules(routes, http.MethodPost, "/logic/record.invoice.update/try",
		`{"recordId":"inv-1","changes":{"status":"sent"},"request":{"reason":"late"},"content":{"nodes":[]}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body)
	}
	if svc.tried.RecordID != "inv-1" || svc.tried.Changes["status"] != "sent" || svc.tried.Request["reason"] != "late" || string(svc.tried.Content) != `{"nodes":[]}` {
		t.Fatalf("tried %+v, want the record, the change and the rule on the screen", svc.tried)
	}
	if bad := askRules(routes, http.MethodPost, "/logic/record.invoice.update/try", `{"changes":`); bad.Code != http.StatusBadRequest || len(svc.calls) != 1 {
		t.Fatalf("half a request: status %d, calls %v, want it refused unread", bad.Code, svc.calls)
	}
}

func TestResettingTheStepsNeedsNoBody(t *testing.T) {
	version := "v-1"
	for body, want := range map[string]ResetLogicStepsRequest{
		"": {},
		`{"leaveOut":["pricing-apply-price-list"],"version":"v-1"}`: {LeaveOut: []string{"pricing-apply-price-list"}, Version: &version},
	} {
		svc := &ruleCalls{}
		rec := askRules(ruleRoutes(svc, "edit"), http.MethodPost, "/logic/pricing.resolve/steps/reset", body)
		if rec.Code != http.StatusOK || !reflect.DeepEqual(svc.reset, want) {
			t.Errorf("body %q: status %d, asked for %+v, want %+v", body, rec.Code, svc.reset, want)
		}
	}
}

// Whoever may only see rules tries the saved one. A rule that is still being
// written is run for people who may change it.
func TestTryingAnUnsavedRuleNeedsTheRightToChangeIt(t *testing.T) {
	for content, saved := range map[string]bool{`null`: true, `{"nodes":[]}`: false, `""`: false} {
		svc := &ruleCalls{}
		rec := askRules(ruleRoutes(svc, "view"), http.MethodPost, "/logic/record.invoice.update/try", `{"recordId":"inv-1","content":`+content+`}`)
		if saved && (rec.Code != http.StatusOK || len(svc.calls) != 1) {
			t.Errorf("content %s: status %d, calls %v, want the saved rule tried", content, rec.Code, svc.calls)
		}
		if !saved && (rec.Code != http.StatusForbidden || len(svc.calls) != 0) {
			t.Errorf("content %s: status %d, calls %v, want it refused before anything runs", content, rec.Code, svc.calls)
		}
	}
}

// A record nobody decided about has an empty list: a screen that gets null
// there breaks.
func TestRecordDecisionsAreAListWithALimit(t *testing.T) {
	for query, want := range map[string]int{"": 50, "&limit=5": 5, "&limit=100000": 200, "&limit=-1": 20, "&limit=many": 50} {
		svc := &ruleCalls{}
		rec := askRules(ruleRoutes(svc, "view"), http.MethodGet, "/logic-executions?entityType=Invoice&entityId=inv-1"+query, "")
		var body struct {
			Data struct {
				Decisions []any `json:"decisions"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%q: status %d, %v", query, rec.Code, err)
		}
		if body.Data.Decisions == nil || svc.limit != want {
			t.Errorf("%q: decisions %v with a limit of %d, want an empty list and %d", query, body.Data.Decisions, svc.limit, want)
		}
	}
}
