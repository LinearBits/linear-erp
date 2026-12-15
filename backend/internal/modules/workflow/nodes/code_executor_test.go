package nodes

import (
	"context"
	"testing"
)

type stubCodeExecutor struct{}

func (stubCodeExecutor) RunWithTimeoutMs(context.Context, string, any, int) (any, error) {
	return nil, nil
}

func TestCodeExecutorFrom(t *testing.T) {
	exec := stubCodeExecutor{}
	if CodeExecutorFrom(nil) != nil {
		t.Fatal("nil env")
	}
	if CodeExecutorFrom(Env{JS: "not-an-executor"}) != nil {
		t.Fatal("wrong JS type")
	}
	if got := CodeExecutorFrom(Env{JS: exec}); got != exec {
		t.Fatalf("env JS = %v", got)
	}
	if got := CodeExecutorFrom(exec); got != exec {
		t.Fatalf("bare executor = %v", got)
	}
}
