package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/scripting"

	"github.com/stretchr/testify/assert"
)

func TestInvokeFunction(t *testing.T) {
	// Simple mock or direct test of the executor if full deps aren't available easily
	exec := scripting.NewJSExecutor()
	exec.Timeout = 100 * time.Millisecond

	script := `
		var p = json;
		p.modified = true;
		return p;
	`

	payload := map[string]any{"hello": "world"}

	out, err := exec.Run(context.Background(), script, payload)
	assert.NoError(t, err)

	b, _ := json.Marshal(out)
	var outMap map[string]any
	_ = json.Unmarshal(b, &outMap)

	assert.Equal(t, "world", outMap["hello"])
	assert.Equal(t, true, outMap["modified"])
}

func TestInvokeFunction_Timeout(t *testing.T) {
	exec := scripting.NewJSExecutor()
	exec.Timeout = 50 * time.Millisecond

	script := `
		while(true) {}
	`

	_, err := exec.Run(context.Background(), script, nil)
	assert.Error(t, err)
	assert.Equal(t, scripting.ErrTimeout, err)
}
