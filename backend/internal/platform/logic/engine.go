package logic

// DecisionEngine is the runtime-agnostic interface for evaluating, validating,
// and tracing JDM decision documents. The default implementation is backed by
// zen-go (CGO); a pure-Go wazero evaluator can satisfy this same contract
// without changing callers.
type DecisionEngine interface {
	Evaluate(jdmJSON []byte, input map[string]any) (map[string]any, error)
	ValidateJDM(jdmJSON []byte) error
	Explain(jdmJSON []byte, input map[string]any) (*Explanation, error)
	ExplainPath(jdmJSON []byte, input map[string]any) (*Explanation, error)
}

var _ DecisionEngine = (*Zen)(nil)

// NewDecisionEngine returns the default JDM decision engine implementation.
func NewDecisionEngine() DecisionEngine {
	return NewZen()
}
