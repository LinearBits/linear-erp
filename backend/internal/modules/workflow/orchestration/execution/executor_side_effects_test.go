package execution

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// sendNode fails every call; notDelivered says whether the failure happened
// before anything was sent.
type sendNode struct {
	calls        *atomic.Int32
	notDelivered bool
}

func (s sendNode) Execute(nodes.NodeContext) (nodes.NodeResult, error) {
	s.calls.Add(1)
	return nodes.NodeResult{Error: "send failed", NotDelivered: s.notDelivered}, nil
}

func sideEffectRegistry(node nodes.ExecutableNode) *nodes.Registry {
	reg := nodes.NewRegistry()
	reg.MustRegister(nodes.NodeType{ID: "send", SideEffects: true}, func() nodes.ExecutableNode { return node })
	reg.MustRegister(nodes.NodeType{ID: "echo"}, func() nodes.ExecutableNode { return echoNode{} })
	return reg
}

// A message that may have reached its destination used to be sent again by
// the step's retry setting: a timeout after the mail server took the message
// meant the customer got it twice.
func TestRetriesNeverRepeatADeliveryThatMayHaveHappened(t *testing.T) {
	for _, tc := range []struct {
		name         string
		notDelivered bool
		wantCalls    int32
	}{
		{"maybe delivered: one attempt", false, 1},
		{"refused before sending: retried", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := &atomic.Int32{}
			wf := &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{
				{ID: "send", Type: "send", Metadata: map[string]string{"retries": "2", "retryWaitMs": "1"}},
			}}
			exec, byID := mustExecute(t, NewExecutor(sideEffectRegistry(sendNode{calls: calls, notDelivered: tc.notDelivered}), nil), context.Background(), wf)
			if exec.Status != wftypes.StatusError || calls.Load() != tc.wantCalls || byID["send"].Attempt != int(tc.wantCalls) {
				t.Fatalf("status=%s calls=%d attempt=%d", exec.Status, calls.Load(), byID["send"].Attempt)
			}
		})
	}
}

// itemSender fails the item named "bad" and counts what it sent.
type itemSender struct{ sent *atomic.Int32 }

func (s itemSender) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	item, _ := nc.Inputs["item"].(map[string]any)
	if item["name"] == "bad" {
		return nodes.NodeResult{Error: "refused", NotDelivered: true}, nil
	}
	s.sent.Add(1)
	return nodes.NodeResult{Outputs: map[string]any{"sent": true}}, nil
}

// A once-per-item send whose other items went through is never re-run: the
// retry would send them all again.
func TestRetriesNeverRerunAPerItemSendWithDeliveredItems(t *testing.T) {
	sent := &atomic.Int32{}
	wf := &wftypes.Workflow{ID: "wf", Nodes: []wftypes.Node{{
		ID: "send", Type: "send",
		Inputs:   []wftypes.Parameter{{Name: "items", Value: []any{map[string]any{"name": "a"}, map[string]any{"name": "bad"}, map[string]any{"name": "c"}}}},
		Metadata: map[string]string{"executePerItem": "true", "retries": "3", "retryWaitMs": "1"},
	}}}
	exec, _ := mustExecute(t, NewExecutor(sideEffectRegistry(itemSender{sent: sent}), nil), context.Background(), wf)
	if exec.Status != wftypes.StatusError || sent.Load() != 2 {
		t.Fatalf("status=%s sent=%d, want 2 sends", exec.Status, sent.Load())
	}
}
