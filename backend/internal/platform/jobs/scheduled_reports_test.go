package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

type stubRunner struct{ err error }

func (s stubRunner) Run(context.Context, ScheduledReportsConfig) error { return s.err }

func TestStartScheduledReportsJob_Disabled(t *testing.T) {
	ctx, cancel := context.WithCancel(logging.RootContext("test", "jobs"))
	cancel()
	StartScheduledReportsJob(ctx, nil, ScheduledReportsConfig{Enabled: false}, nil, nil)
}

func TestStartScheduledReportsJob_RunnerError(t *testing.T) {
	ctx, cancel := context.WithCancel(logging.RootContext("test", "jobs"))
	cancel()
	StartScheduledReportsJob(ctx, nil, ScheduledReportsConfig{
		Enabled:    true,
		Recipients: []string{"a@b.com"},
		TenantID:   "t1",
	}, stubRunner{err: errors.New("boom")}, nil)
}
