package logic

import (
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
)

// BusinessRuleNode decides a business rule (a logic key such as
// sales.credit_check) exactly as the ERP does when it saves a record: the
// company's published revision, else the template it inherits. A workflow
// branches on the decision in its next steps.
type BusinessRuleNode struct{}

var businessRuleType = nodes.NodeType{
	ID:          "business-rule",
	Name:        "Business Rule",
	Type:        "business-rule",
	Category:    nodes.CategoryLogic,
	Description: "Decides a published business rule and returns its decision.",
	Icon:        "scale",
	Tags:        []string{"Logic", "Rules", "Decision"},
	Inputs: []nodes.Parameter{
		{Name: "ruleKey", Type: "string", Description: "Business rule key (e.g. sales.credit_check)", Required: true},
		{Name: "input", Type: "json", Description: "Facts the rule decides on; the record that started the run when empty"},
	},
	Outputs: []nodes.Parameter{
		{Name: "output", Type: "json", Description: "The rule's decision"},
		{Name: "source", Type: "string", Description: "Where the rule came from: company, tenant or platform"},
		{Name: "revision", Type: "number", Description: "The company revision decided with, 0 for an inherited template"},
		{Name: "trace", Type: "json", Description: "The steps the decision went through", Hidden: true},
	},
}

func (BusinessRuleNode) Execute(nc nodes.NodeContext) (nodes.NodeResult, error) {
	ruleKey := strings.TrimSpace(nodes.CoerceString(nc.Inputs["ruleKey"]))
	if ruleKey == "" {
		return nodes.NodeResult{Error: "ruleKey is required"}, nil
	}
	input, err := nodes.ObjectInput(nc.Inputs["input"], "input")
	if err != nil {
		//nolint:nilerr // workflow node contract reports failure in NodeResult.Error
		return nodes.NodeResult{Error: err.Error()}, nil
	}
	if len(input) == 0 {
		input = nodes.EventPayload(nc.Env)
	}
	if input == nil {
		input = map[string]any{}
	}
	env, _ := nc.Env.(nodes.Env)
	if env.Rules == nil {
		return nodes.NodeResult{Error: "business rules are not available here"}, nil
	}
	if nc.Ctx == nil {
		return nodes.NodeResult{Error: "execution context is required"}, nil
	}
	execCtx := nodes.ExecutionContext(nc.Ctx, businessRuleType.ID)
	var decision nodes.BusinessRuleDecision
	if env.TestRun {
		if testRunner, ok := env.Rules.(nodes.TestBusinessRuleRunner); ok {
			decision, err = testRunner.RunBusinessRuleForTest(execCtx, ruleKey, input)
		} else {
			decision, err = env.Rules.RunBusinessRule(execCtx, ruleKey, input)
		}
	} else {
		decision, err = env.Rules.RunBusinessRule(execCtx, ruleKey, input)
	}
	if err != nil {
		return nodes.NodeResult{Error: nodes.ErrorText(err)}, nil
	}
	if decision.Error != "" {
		return nodes.NodeResult{Error: decision.Error}, nil
	}
	trace := map[string]any{"ruleKey": ruleKey, "source": decision.Source, "revision": decision.Revision}
	if decision.RevisionID != "" {
		trace["revisionId"] = decision.RevisionID
	}
	if decision.Path != nil {
		trace["steps"] = decision.Path
	}
	return nodes.NodeResult{Outputs: map[string]any{
		"output":   decision.Output,
		"source":   decision.Source,
		"revision": decision.Revision,
		"trace":    trace,
	}}, nil
}

func init() {
	nodes.Register[BusinessRuleNode](businessRuleType)
}
