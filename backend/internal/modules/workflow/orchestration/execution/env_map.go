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

// runtimeEnv is the env of a run, false for any other value a caller hands in.
func runtimeEnv(env any) (nodes.Env, bool) {
	switch e := env.(type) {
	case nodes.Env:
		return e, true
	case *nodes.Env:
		if e != nil {
			return *e, true
		}
	}
	return nodes.Env{}, false
}

// envTimezone is the company's IANA timezone the run's env carries ("" when
// it has none).
func envTimezone(env any) string {
	e, _ := runtimeEnv(env)
	return e.Timezone
}

// withRunRecord fills {{entity.…}} of a run somebody started for a record. An
// event tells its record itself.
func withRunRecord(ctx expressions.EvalContext, env any) expressions.EvalContext {
	e, _ := runtimeEnv(env)
	id := nodes.CoerceString(e.Parameters["entityId"])
	if e.ERPTrigger != nil || id == "" {
		return ctx
	}
	return ctx.WithRecord(id, e.Record)
}

// withRunTenant fills {{tenant.id}} and {{tenant.name}} from the run's env when
// its trigger did not name the workspace (a manual, scheduled or webhook run).
func withRunTenant(ctx expressions.EvalContext, env any) expressions.EvalContext {
	e, _ := runtimeEnv(env)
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
