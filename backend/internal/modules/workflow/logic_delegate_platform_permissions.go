package workflow

import (
	"context"

	workflowplatform "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/platform"
)

const logicResource = workflowplatform.LogicResource

func checkLogicView(ctx context.Context) error {
	return workflowplatform.CheckView(ctx)
}

func checkLogicEdit(ctx context.Context) error {
	return workflowplatform.CheckEdit(ctx)
}

func checkLogicPublish(ctx context.Context) error {
	return workflowplatform.CheckPublish(ctx)
}

func checkLogicApprove(ctx context.Context) error {
	return workflowplatform.CheckApprove(ctx)
}

func checkLogicPlatform(ctx context.Context) error {
	return workflowplatform.CheckPlatform(ctx)
}
