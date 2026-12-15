package nodes

// ContextFromInputs returns the first map among context, input, and payload.
// A missing map is an empty map so callers can read fields without a nil check.
func ContextFromInputs(nc NodeContext) map[string]any {
	if ctx := CoerceMap(nc.Inputs["context"]); ctx != nil {
		return ctx
	}
	if input := CoerceMap(nc.Inputs["input"]); input != nil {
		return input
	}
	if payload := CoerceMap(nc.Inputs["payload"]); payload != nil {
		return payload
	}
	return map[string]any{}
}
