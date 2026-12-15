package logic

import "github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"

func metadataValue(nc nodes.NodeContext, key string) string {
	if nc.Metadata == nil {
		return ""
	}
	return nc.Metadata[key]
}

func resolveLogicValidator(env any) nodes.LogicValidator {
	if env == nil {
		return nil
	}
	if e, ok := env.(nodes.Env); ok && e.Logic != nil {
		return e.Logic
	}
	if v, ok := env.(nodes.LogicValidator); ok {
		return v
	}
	return nil
}
