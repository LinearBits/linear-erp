package workflow

import (
	"encoding/json"

	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	workflowsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/workflow"
)

func cloneViaJSON[T any, U any](in T) (U, error) {
	b, err := json.Marshal(in)
	if err != nil {
		var zero U
		return zero, err
	}
	var out U
	return out, json.Unmarshal(b, &out)
}

func cloneSliceViaJSON[T any, U any](in []T) ([]U, error) {
	if len(in) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	var out []U
	return out, json.Unmarshal(b, &out)
}

func clonePtrViaJSON[T any, U any](in *T) (*U, error) {
	if in == nil {
		return nil, nil
	}
	out, err := cloneViaJSON[T, U](*in)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func cloneSliceResult[T any, U any](items []T, err error) ([]U, error) {
	if err != nil {
		return nil, err
	}
	return cloneSliceViaJSON[T, U](items)
}

func clonePtrResult[T any, U any](item *T, err error) (*U, error) {
	if err != nil {
		return nil, err
	}
	return clonePtrViaJSON[T, U](item)
}

func normalizeWorkflowTags(tags []string) []string {
	return wftypes.NormalizeTags(tags)
}

func orEmptyNodes(n []wftypes.Node) []wftypes.Node {
	return workflowsvc.OrEmptyNodes(n)
}

func orEmptyEdges(e []wftypes.Edge) []wftypes.Edge {
	return workflowsvc.OrEmptyEdges(e)
}

func (s *Service) BaseEnv() nodes.Env {
	return s.workflowSvc().BaseEnv()
}
