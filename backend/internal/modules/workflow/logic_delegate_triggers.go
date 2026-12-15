package workflow

import (
	"github.com/LinearBits/linear-erp/internal/domain/events"
	workflowtriggers "github.com/LinearBits/linear-erp/internal/modules/workflow/service/triggers"
)

func NewEventListener(svc workflowtriggers.EventTriggerService, eventBus *events.Bus) *workflowtriggers.EventListener {
	return workflowtriggers.NewEventListener(svc, eventBus)
}

func normalizeTriggerKey(workflowID, trigger string) string {
	return workflowtriggers.NormalizeTriggerKey(workflowID, trigger)
}

func isTriggerKeyRequest(workflowID, trigger string) bool {
	return workflowtriggers.IsTriggerKeyRequest(workflowID, trigger)
}
