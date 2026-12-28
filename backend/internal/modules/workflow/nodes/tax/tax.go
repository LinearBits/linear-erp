package tax

import (
	"errors"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

func envTax(nc nodes.NodeContext) (nodes.TaxService, error) {
	if e, ok := nc.Env.(nodes.Env); ok && e.Tax != nil {
		return e.Tax, nil
	}
	return nil, errors.New("tax service is not configured")
}

// --- tax-evaluate-lines ---

type EvaluateLinesNode struct{}

var evaluateLinesType = nodes.NodeType{
	ID:          "tax-evaluate-lines",
	Name:        "Evaluate document line taxes",
	Type:        "tax-evaluate-lines",
	Category:    nodes.CategoryLogic,
	Description: "Tax each document line with the company's tax rules.",
	Icon:        "receipt",
	Tags:        []string{"Logic", "Tax", "Finance"},
	Inputs: []nodes.Parameter{
		{Name: "input", Type: "json", Description: "Document with items", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Document context with line taxes"},
	},
}

func (EvaluateLinesNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	taxSvc, err := envTax(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	input := nodes.ContextFromInputs(nc)
	ctx, err := taxSvc.EvaluateDocumentLines(nodes.ExecutionContext(nc.Ctx, evaluateLinesType.ID), input)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"context": ctx}}, nil
}

// --- tax-finalize-document ---

type FinalizeDocumentNode struct{}

var finalizeDocumentType = nodes.NodeType{
	ID:          "tax-finalize-document",
	Name:        "Finalize document tax",
	Type:        "tax-finalize-document",
	Category:    nodes.CategoryLogic,
	Description: "Apply document policy and aggregate tax totals.",
	Icon:        "check-circle",
	Tags:        []string{"Logic", "Tax", "Finance"},
	Inputs: []nodes.Parameter{
		{Name: "context", Type: "json", Description: "Context with lines and policy fields", Required: true},
	},
	Outputs: []nodes.Parameter{
		{Name: "result", Type: "json", Description: "Subtotal, line, shipping and total tax, and grand total"},
	},
}

func (FinalizeDocumentNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	taxSvc, err := envTax(nc)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	ctx := nodes.ContextFromInputs(nc)
	result, err := taxSvc.FinalizeDocumentTax(nodes.ExecutionContext(nc.Ctx, finalizeDocumentType.ID), ctx)
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	return nodes.NodeResult{Outputs: map[string]any{"result": result}}, nil
}

func init() {
	nodes.Register[EvaluateLinesNode](evaluateLinesType)
	nodes.Register[FinalizeDocumentNode](finalizeDocumentType)
}
