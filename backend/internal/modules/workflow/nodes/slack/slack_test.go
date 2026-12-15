package slack

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func jsonHTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func run(t *testing.T, client *http.Client, secrets map[string]string, in map[string]any) nodes.NodeResult {
	t.Helper()
	res, err := BotSendMessageSlackNode{}.Execute(nodes.NodeContext{
		Ctx:    tenant.WithScope(context.Background(), tenant.Scope{TenantID: "slack-" + t.Name()}),
		Env:    nodes.Env{HTTP: client, Secrets: secrets},
		Inputs: in,
	})
	if err != nil {
		t.Fatalf("go error: %v", err)
	}
	return res
}

func TestSlackSendsAndReportsTheTimestamp(t *testing.T) {
	var auth string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		auth = r.Header.Get("Authorization")
		return jsonHTTPResponse(http.StatusOK, `{"ok":true,"channel":"C1","ts":"1.2"}`), nil
	})}
	res := run(t, client, map[string]string{"SLACK_BOT_TOKEN": "slack-token"}, map[string]any{"channelId": "C1", "text": "hi"})
	if res.Error != "" || res.Outputs["channelId"] != "C1" || res.Outputs["messageTs"] != "1.2" || auth != "Bearer slack-token" {
		t.Fatalf("outputs=%v error=%q auth=%q", res.Outputs, res.Error, auth)
	}
}

func TestSlackNeedsATokenAndInputs(t *testing.T) {
	res := run(t, nil, nil, map[string]any{"channelId": "C1", "text": "hi"})
	if !strings.Contains(res.Error, "SLACK_BOT_TOKEN") {
		t.Fatalf("error = %q", res.Error)
	}
	if res := run(t, nil, nil, map[string]any{"text": "hi"}); res.Error != "Channel ID is required" {
		t.Fatalf("error = %q", res.Error)
	}
}

// Slack answers 200 for a rejected message; the reason in the body is upstream
// text like any error body and gets the same short, credential-free excerpt.
func TestSlackRejectionQuotesAShortReasonWithoutTheToken(t *testing.T) {
	reason := "invalid_auth for slack-token " + strings.Repeat("x", 1<<20)
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonHTTPResponse(http.StatusOK, `{"ok":false,"error":"`+reason+`"}`), nil
	})}
	res := run(t, client, map[string]string{"SLACK_BOT_TOKEN": "slack-token"}, map[string]any{"channelId": "C1", "text": "hi"})
	if !strings.HasPrefix(res.Error, "Slack API error: invalid_auth") || !res.NotDelivered {
		t.Fatalf("error = %.120q notDelivered=%v", res.Error, res.NotDelivered)
	}
	if len(res.Error) > 700 || strings.Contains(res.Error, "slack-token") {
		t.Fatalf("error carries %d bytes of the upstream reason or the token: %.200q", len(res.Error), res.Error)
	}
}

func TestSlackMetadata(t *testing.T) {
	if _, ok := nodes.Default.Create(botSendMessageSlackType.ID); !ok {
		t.Fatal("not registered")
	}
	if problems := botSendMessageSlackType.Lint(); len(problems) > 0 {
		t.Fatalf("metadata: %v", problems)
	}
}
