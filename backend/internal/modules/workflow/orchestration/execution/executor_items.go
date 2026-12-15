package execution

import (
	"context"
	"fmt"
	"maps"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// itemsInput is the input a per-item node iterates over.
const itemsInput = "items"

// maxItemsPerNode bounds per-item fan-out for a single node execution. The
// per-run node cap counts nodes, not items: without this a per-item node fed
// a huge list would send or write once per element.
const maxItemsPerNode = 10_000

// maxReportedItemErrors is how many failing items a node error spells out.
const maxReportedItemErrors = 5

// itemList returns the list a per-item node iterates: the value of its
// "items" input, delivered by an edge or configured on the node (a template
// such as {{ json.orders }} is resolved against the run, not against an item).
// An empty list is valid and runs the node zero times.
func itemList(inputs inputBindings, scope *lazyScope, warnings *nodeWarnings) ([]any, *nodeFailure) {
	value, delivered := inputs.bound[itemsInput]
	if _, configured := inputs.parameters[itemsInput]; configured && !delivered {
		resolved, failure := inputs.resolveConfigured(itemsInput, scope.get, warnings)
		if failure != nil {
			return nil, failure
		}
		value = resolved
	}
	items := nodes.CoerceSlice(value)
	if items == nil {
		return nil, &nodeFailure{
			code:    wftypes.NodeErrItemsNotAList,
			message: fmt.Sprintf("the step runs once per item, so its %q input must be a list; it received %s", itemsInput, describeKind(value)),
			params:  map[string]any{"input": itemsInput, "received": describeKind(value)},
		}
	}
	if len(items) > maxItemsPerNode {
		return nil, &nodeFailure{
			code:    wftypes.NodeErrTooManyItems,
			message: fmt.Sprintf("the step received %d items; at most %d items may run per step", len(items), maxItemsPerNode),
			params:  map[string]any{"items": len(items), "max": maxItemsPerNode},
		}
	}
	return items, nil
}

func describeKind(v any) string {
	switch v.(type) {
	case nil:
		return "nothing"
	case string:
		return "text"
	case bool:
		return "a boolean"
	case map[string]any:
		return "an object"
	case float64, int, int64:
		return "a number"
	default:
		return fmt.Sprintf("a value of type %T", v)
	}
}

func coerceItemMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{"value": v}
}

// perItemRun is one node executed once for every element of a list.
type perItemRun struct {
	instance nodes.ExecutableNode
	node     wftypes.Node
	settings NodeSettings
	inputs   inputBindings
	scope    *lazyScope
	env      any
	// warnings collects what the items' templates could not read.
	warnings *nodeWarnings
	// secrets keeps what the node's secret-typed inputs and outputs carry,
	// item by item, out of the run's records.
	secrets       *runSecrets
	secretInputs  map[string]bool
	secretOutputs map[string]bool
}

// perItemRecord is how a per-item run appears in the node's record. Values on
// the node's secret-typed outputs are masked in it.
type perItemRecord struct {
	// succeeded are the items that worked, as the "items" output shows them,
	// and masked whether that differs from what the node really produced.
	succeeded []any
	masked    bool
	// items has one entry for every item that ran, failed ones included.
	items []wftypes.ExecutionItem
}

// mergeItem lays the outputs a node produced for an item over the item.
func mergeItem(item, outputs map[string]any) map[string]any {
	merged := make(map[string]any, len(item)+len(outputs))
	maps.Copy(merged, item)
	maps.Copy(merged, outputs)
	return merged
}

// execute runs the node for each item in order. Every item gets the node's
// configured inputs resolved against that item (item, itemIndex and the
// item's own fields are in scope), the data inputs unchanged, and the element
// itself as "item". A successful item contributes its outputs, merged over
// the item, to the node's "items" output.
//
// An item that fails does not stop the others unless the node is set to stop
// on the first item error. Either way the node fails, and the items that
// succeeded stay in its outputs for a downstream continueOnError node.
func (r perItemRun) execute(ctx context.Context, items []any) (nodes.NodeResult, *perItemRecord, *nodeFailure) {
	succeeded := make([]any, 0, len(items))
	record := &perItemRecord{
		succeeded: make([]any, 0, len(items)),
		items:     make([]wftypes.ExecutionItem, 0, len(items)),
	}
	usage := 0
	var itemErrors []string
	result := func() nodes.NodeResult {
		return nodes.NodeResult{Outputs: map[string]any{itemsInput: succeeded}, Cost: usage}
	}

	for idx, raw := range items {
		if err := ctx.Err(); err != nil {
			return result(), record, &nodeFailure{code: wftypes.NodeErrFailed, message: err.Error()}
		}
		item := coerceItemMap(raw)
		lineage := lineagePairedItem(idx, raw, r.settings.InputPort)

		outputs, cost, itemErr := r.executeItem(ctx, item, idx)
		usage += cost
		if itemErr != "" {
			itemErrors = append(itemErrors, fmt.Sprintf("item %d: %s", idx, itemErr))
			record.items = append(record.items, wftypes.ExecutionItem{
				JSON:       map[string]any{"error": itemErr, "itemIndex": idx},
				PairedItem: lineage,
			})
			if r.settings.StopOnItemError {
				break
			}
			continue
		}
		merged := mergeItem(item, outputs)
		succeeded = append(succeeded, merged)
		shown, masked := r.secrets.recordItem(item, outputs, merged, r.secretOutputs)
		record.succeeded = append(record.succeeded, shown)
		record.masked = record.masked || masked
		record.items = append(record.items, wftypes.ExecutionItem{JSON: itemJSONPayload(shown), PairedItem: lineage})
	}
	if len(itemErrors) == 0 {
		return result(), record, nil
	}
	return result(), record, itemsFailure(itemErrors, len(items), r.settings.StopOnItemError)
}

// executeItem runs the node for one item and returns its outputs, its usage
// and, when it failed, the error text.
func (r perItemRun) executeItem(ctx context.Context, item map[string]any, idx int) (map[string]any, int, string) {
	inputs, failure := r.inputs.resolveWith(func() expressions.EvalContext {
		return expressions.MergeItemContext(r.scope.get(), item, idx)
	}, r.warnings, itemsInput)
	if failure != nil {
		return nil, 0, failure.message
	}
	// The record shows a per-item node's inputs as configured; what they
	// resolve to for this item is the secret to keep out of later records.
	r.secrets.rememberPorts(inputs, r.secretInputs)
	inputs["item"] = item

	res, err := r.instance.Execute(nodes.NodeContext{
		Inputs:   inputs,
		Env:      r.env,
		Ctx:      ctx,
		Outputs:  ToNodeParams(r.node.Outputs),
		Metadata: r.node.Metadata,
	})
	switch {
	case err != nil:
		return nil, 0, err.Error()
	case res.Error != "":
		return nil, res.Usage(), res.Error
	}
	if failure := waitOutsideProcess(res.Outputs); failure != nil {
		return nil, res.Usage(), failure.message
	}
	return res.Outputs, res.Usage(), ""
}

// itemsFailure summarises the failing items of a per-item node. The message
// spells out the first few and counts the rest, so ten thousand failures do
// not become a ten-thousand-line error.
func itemsFailure(itemErrors []string, total int, stopped bool) *nodeFailure {
	shown := itemErrors
	if len(shown) > maxReportedItemErrors {
		shown = shown[:maxReportedItemErrors]
	}
	message := strings.Join(shown, "; ")
	switch {
	case stopped:
		message += fmt.Sprintf(" (stopped at the first failing item of %d)", total)
	case len(itemErrors) > len(shown):
		message += fmt.Sprintf(" (and %d more of %d items failed)", len(itemErrors)-len(shown), total)
	}
	return &nodeFailure{
		code:    wftypes.NodeErrItemsFailed,
		message: message,
		params:  map[string]any{"failed": len(itemErrors), "total": total},
	}
}
