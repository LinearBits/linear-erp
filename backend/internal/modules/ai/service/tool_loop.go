package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"github.com/LinearBits/linear-erp/internal/modules/ai/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// toolParams is the request of a tool loop on the platform's Claude model:
// the server's own instructions, the conversation, and the settings every
// loop shares.
func (s *defaultService) toolParams(messages []anthropic.BetaMessageParam, instructions string, maxTokens int64) anthropic.BetaMessageNewParams {
	model := anthropicClient{service: s}.resolveModel("")
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: maxTokens,
		Messages:  messages,
		System:    []anthropic.BetaTextBlockParam{{Text: instructions}},
		// Each turn re-reads the turns and tool results before it.
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
	}
	if supportsEffort(model) {
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium}
	}
	if supportsFallback(model) {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	return params
}

// toolRun is how a tool loop went: the model's last message, every tool call
// it asked for in order, and the tokens of all its turns.
type toolRun struct {
	last  *anthropic.BetaMessage
	asked []anthropic.BetaToolUseBlock
	usage types.Usage
}

// toolLoop lets Claude call tools until it answers, within maxTurns Messages
// calls and the AI deadline. The last allowed turn, and any turn started with
// too little of the deadline left, is made with the tools switched off, so it
// is an answer. On an error the run still carries the tokens spent.
func (s *defaultService) toolLoop(ctx context.Context, location string, params anthropic.BetaMessageNewParams, tools []anthropic.BetaTool, maxTurns int) (toolRun, error) {
	timeout := defaultAIRequestTimeout
	if s.client != nil && s.client.Timeout > 0 {
		timeout = s.client.Timeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	deadline := time.Now().Add(timeout)
	// The share of the deadline kept for writing the answer.
	reserve := timeout * 2 / 5

	// DisableThread: the whole conversation is sent with every turn, so
	// nothing of it is kept on Anthropic's side between turns.
	runner := s.claude.Beta.Messages.NewToolRunner(tools, anthropic.BetaToolRunnerParams{
		BetaMessageNewParams: params,
		MaxIterations:        maxTurns,
		DisableThread:        true,
	})

	var run toolRun
	for {
		if runner.IterationCount() >= maxTurns-1 || time.Until(deadline) < reserve {
			runner.Params.ToolChoice = anthropic.BetaToolChoiceUnionParam{OfNone: &anthropic.BetaToolChoiceNoneParam{}}
		}
		message, err := s.assistantTurn(reqCtx, location, runner)
		if err != nil {
			return run, err
		}
		if message == nil {
			break
		}
		run.last = message
		prompted := int(message.Usage.InputTokens + message.Usage.CacheCreationInputTokens + message.Usage.CacheReadInputTokens)
		run.usage.PromptTokens += prompted
		run.usage.CompletionTokens += int(message.Usage.OutputTokens)
		run.usage.TotalTokens += prompted + int(message.Usage.OutputTokens)
		if message.StopReason != anthropic.BetaStopReasonToolUse {
			break
		}
		for _, block := range message.Content {
			if call, ok := block.AsAny().(anthropic.BetaToolUseBlock); ok {
				run.asked = append(run.asked, call)
			}
		}
	}
	if run.last == nil {
		return run, logging.LogInfraErrorAndReturn(ctx, "ai.anthropic.empty_response", location, "empty", fmt.Errorf("empty response from Anthropic"))
	}
	return run, nil
}

// lookupBudget bounds the tool calls of one question: how many in all, and
// how many at once. The SDK starts every call of a turn at the same time.
type lookupBudget struct {
	mu    sync.Mutex
	left  int
	slots chan struct{}
}

func newLookupBudget(total, atOnce int) *lookupBudget {
	return &lookupBudget{left: total, slots: make(chan struct{}, atOnce)}
}

// take reserves one call and waits for a free slot. The error is what the
// model is told when the question has used its calls.
func (b *lookupBudget) take(ctx context.Context) (release func(), err error) {
	if b == nil {
		return func() {}, nil
	}
	b.mu.Lock()
	if b.left <= 0 {
		b.mu.Unlock()
		return nil, errors.New("this question has used all its lookups; answer from what you have, and say what you could not look up")
	}
	b.left--
	b.mu.Unlock()
	select {
	case b.slots <- struct{}{}:
		return func() { <-b.slots }, nil
	case <-ctx.Done():
		return nil, errors.New("the lookup ran out of time")
	}
}

// answerOf is the text of the model's last message. A declined request is a
// normal response, so the stop reason is read before the content.
func answerOf(ctx context.Context, location string, last *anthropic.BetaMessage) (string, error) {
	if last.StopReason == anthropic.BetaStopReasonRefusal {
		return "", apperr.BadRequest("the AI model declined this request").WithDetails(map[string]any{
			"reason":   "refused",
			"feature":  "ai",
			"category": string(last.StopDetails.Category),
		})
	}
	var text strings.Builder
	for _, block := range last.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	answer := strings.TrimSpace(text.String())
	if answer == "" {
		return "", logging.LogInfraErrorAndReturn(ctx, "ai.anthropic.empty_response", location, "empty",
			fmt.Errorf("no answer in the Anthropic response (stop reason %q)", last.StopReason))
	}
	return answer, nil
}
