package workflow_test

import (
	"testing"

	"github.com/LinearBits/linear-erp/internal/modules/workflow"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

func TestNewWorkflowExecutePortImplementsWorkflowExecutePort(t *testing.T) {
	var port plugincaps.WorkflowExecutePort = workflow.NewWorkflowExecutePort(nil)
	if port == nil {
		t.Fatal("NewWorkflowExecutePort returned nil")
	}
}
