package execution

import (
	"github.com/LinearBits/linear-erp/internal/modules/workflow/expressions"
	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func envMapFromRuntime(env any) map[string]any {
	if env == nil {
		return map[string]any{}
	}
	if m, ok := env.(map[string]any); ok {
		return m
	}
	if e, ok := env.(nodes.Env); ok {
		out := make(map[string]any, len(e.Parameters))
		for k, v := range e.Parameters {
			out[k] = v
		}
		return out // Secrets must NOT be included here; they are passed only to NodeContext.Env
	}
	return map[string]any{}
}

// envTimezone is the company's IANA timezone the run's env carries ("" when
// it has none).
func envTimezone(env any) string {
	switch e := env.(type) {
	case nodes.Env:
		return e.Timezone
	case *nodes.Env:
		if e != nil {
			return e.Timezone
		}
	}
	return ""
}

// withRunTenant fills {{tenant.id}} and {{tenant.name}} from the run's env when
// its trigger did not name the workspace (a manual, scheduled or webhook run).
func withRunTenant(ctx expressions.EvalContext, env any) expressions.EvalContext {
	var e nodes.Env
	switch v := env.(type) {
	case nodes.Env:
		e = v
	case *nodes.Env:
		if v == nil {
			return ctx
		}
		e = *v
	default:
		return ctx
	}
	if e.TenantID == "" {
		return ctx
	}
	t := map[string]any{"id": "", "name": ""}
	for k, v := range ctx.Tenant {
		t[k] = v
	}
	if s, _ := t["id"].(string); s == "" {
		t["id"] = e.TenantID
	}
	if s, _ := t["name"].(string); s == "" {
		t["name"] = e.TenantName
	}
	ctx.Tenant = t
	return ctx
}
