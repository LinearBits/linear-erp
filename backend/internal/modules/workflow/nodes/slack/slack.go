// Package slack holds the Slack send node: it posts one message to a channel
// as the bot through the shared outbound helper (nodes/httpbreaker). The bot
// token comes from the node's botToken input or, when that is empty, from the
// company's SLACK_BOT_TOKEN workflow secret. A send Slack rejects fails the node.
package slack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes/httpbreaker"
)

const (
	integration = "workflow-slack"
	sendTimeout = 15 * time.Second
	// sendCost is the usage one delivered message adds to a run.
	sendCost = 10
	//nolint:gosec // G101: env var key name, not credentials.
	tokenKey = "SLACK_BOT_TOKEN"
)

type BotSendMessageSlackNode struct{}

var botSendMessageSlackType = nodes.NodeType{
	ID: "bot-send-message-slack", Name: "Bot Send Message (Slack)", Type: "bot-send-message-slack",
	Category: nodes.CategoryIntegration, SideEffects: true,
	Description: "Send a message to a Slack channel as the bot", Icon: "message-circle",
	Tags: []string{"Social", "Slack", "Message", "Send"},
	Inputs: []nodes.Parameter{
		{Name: "channelId", Type: "string", Description: "Slack channel ID", Required: true},
		{Name: "text", Type: "string", Description: "Message text", Required: true},
		{Name: "threadTs", Type: "string", Description: "Thread timestamp to reply in a thread"},
		{Name: "botToken", Type: "string", Description: "Slack bot token (falls back to the SLACK_BOT_TOKEN workflow secret)", Hidden: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "channelId", Type: "string", Description: "Channel where message was sent", Hidden: true},
		{Name: "messageTs", Type: "string", Description: "Message timestamp", Hidden: true},
		{Name: "timestamp", Type: "string", Description: "Message timestamp (same value as messageTs)", Hidden: true},
	},
}

// botToken returns the botToken input, or the company's workflow secret.
func botToken(nc nodes.NodeContext) string {
	if token := nodes.CoerceString(nc.Inputs["botToken"]); token != "" {
		return token
	}
	if env, ok := nc.Env.(nodes.Env); ok {
		return env.IntegrationSecret(tokenKey)
	}
	return ""
}

func (BotSendMessageSlackNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	channelID := nodes.CoerceString(nc.Inputs["channelId"])
	text := nodes.CoerceString(nc.Inputs["text"])
	switch {
	case channelID == "":
		return nodes.NodeResult{Error: "Channel ID is required"}, nil
	case text == "":
		return nodes.NodeResult{Error: "Message text is required"}, nil
	}
	token := botToken(nc)
	if token == "" {
		return nodes.NodeResult{Error: "Slack bot token is required: add a SLACK_BOT_TOKEN workflow secret or set the botToken input"}, nil
	}
	payload := map[string]any{"channel": channelID, "text": text}
	if threadTS := nodes.CoerceString(nc.Inputs["threadTs"]); threadTS != "" {
		payload["thread_ts"] = threadTS
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nodes.NodeResult{Error: fmt.Sprintf("encode Slack API request: %v", err)}, nil
	}
	resp, err := httpbreaker.Send(nc.Ctx, nodes.HTTPClientFrom(nc), httpbreaker.Request{
		Integration: integration,
		Method:      http.MethodPost,
		URL:         "https://slack.com/api/chat.postMessage",
		Header:      http.Header{"Content-Type": {"application/json"}, "Authorization": {"Bearer " + token}},
		Body:        body,
		Timeout:     sendTimeout,
		Secrets:     []string{token},
	})
	if err != nil {
		// Only a request that never left the process may be retried.
		return nodes.NodeResult{Error: err.Error(), NotDelivered: httpbreaker.NotSent(err)}, nil
	}
	if !resp.OK() {
		err := resp.StatusError("Slack API")
		return nodes.NodeResult{Error: err.Error(), NotDelivered: httpbreaker.NotSent(err)}, nil
	}
	reply := map[string]any{}
	if len(bytes.TrimSpace(resp.Body)) > 0 {
		if err := json.Unmarshal(resp.Body, &reply); err != nil {
			return nodes.NodeResult{Error: fmt.Sprintf("decode Slack API response: %v", err)}, nil
		}
	}
	// Slack answers 200 for a rejected message and reports the reason in the body.
	if !nodes.CoerceBool(reply["ok"]) {
		reason := httpbreaker.Excerpt([]byte(nodes.CoerceString(reply["error"])), token)
		return nodes.NodeResult{Error: "Slack API error: " + reason, NotDelivered: true}, nil
	}
	ts := nodes.CoerceString(reply["ts"])
	return nodes.NodeResult{Outputs: map[string]any{
		"channelId": nodes.CoerceString(reply["channel"]), "messageTs": ts, "timestamp": ts,
	}, Cost: sendCost}, nil
}

func init() {
	nodes.Register[BotSendMessageSlackNode](botSendMessageSlackType)
}
