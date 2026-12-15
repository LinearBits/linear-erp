package execution

import wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

func buildExecutionItems(outputs map[string]any, paired []*wftypes.PairedItem) []wftypes.ExecutionItem {
	if raw, ok := outputs["items"].([]any); ok && len(raw) > 0 {
		items := make([]wftypes.ExecutionItem, 0, len(raw))
		for i, r := range raw {
			rawMap := coerceItemMap(r)
			jsonPayload := itemJSONPayload(r)
			ei := wftypes.ExecutionItem{JSON: jsonPayload}
			if i < len(paired) && paired[i] != nil {
				ei.PairedItem = paired[i]
			} else if pi := pairedItemFromMap(rawMap); pi != nil {
				ei.PairedItem = pi
			} else {
				ei.PairedItem = &wftypes.PairedItem{Item: i}
			}
			items = append(items, ei)
		}
		return items
	}
	if len(outputs) == 0 {
		return nil
	}
	json := make(map[string]any, len(outputs))
	for k, v := range outputs {
		if k == "items" {
			continue
		}
		json[k] = v
	}
	if len(json) == 0 {
		return nil
	}
	return []wftypes.ExecutionItem{{JSON: json, PairedItem: &wftypes.PairedItem{Item: 0}}}
}

func itemJSONPayload(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		out := make(map[string]any, len(m))
		for k, val := range m {
			if k == "pairedItem" {
				continue
			}
			out[k] = val
		}
		return out
	}
	return map[string]any{"value": v}
}

func pairedItemFromMap(m map[string]any) *wftypes.PairedItem {
	if m == nil {
		return nil
	}
	raw, ok := m["pairedItem"]
	if !ok {
		return nil
	}
	pm, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	pi := &wftypes.PairedItem{}
	if v, ok := pm["item"].(float64); ok {
		pi.Item = int(v)
	} else if v, ok := pm["item"].(int); ok {
		pi.Item = v
	}
	if v, ok := pm["input"].(float64); ok {
		pi.Input = int(v)
	} else if v, ok := pm["input"].(int); ok {
		pi.Input = v
	}
	return pi
}

func lineagePairedItem(sourceIndex int, source any, inputPort int) *wftypes.PairedItem {
	if pi := pairedItemFromMap(coerceItemMap(source)); pi != nil {
		return &wftypes.PairedItem{Item: pi.Item, Input: inputPort}
	}
	return &wftypes.PairedItem{Item: sourceIndex, Input: inputPort}
}
