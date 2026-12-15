package templates

import (
	"encoding/json"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/types"
)

// UnmarshalGraph unmarshals workflow graph JSON into g when data is non-empty.
func UnmarshalGraph(data []byte, g *types.WorkflowGraph) error {
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, g)
}
