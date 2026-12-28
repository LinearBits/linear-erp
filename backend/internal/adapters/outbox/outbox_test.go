package outbox

import (
	"context"
	"errors"
	"testing"

	dto "github.com/prometheus/client_model/go"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// simulatePollDeliverIteration mirrors PollAndDeliver's per-event panic guard in postgres.go:
// panicked defaults true; a successful publish clears it; recover keeps it true on panic
// so markDelivered is skipped when the handler panics.
func simulatePollDeliverIteration(publish func(), markDelivered func()) {
	panicked := true
	func() {
		defer func() {
			_ = recover()
		}()
		publish()
		panicked = false
	}()
	if panicked {
		return
	}
	markDelivered()
}

func TestSimulatePollDeliverIteration_HandlerPanics_SkipsMarkDelivered(t *testing.T) {
	t.Parallel()

	var marks int
	simulatePollDeliverIteration(func() {
		panic("handler boom")
	}, func() {
		marks++
	})
	if marks != 0 {
		t.Fatalf("expected no mark when handler panics, got %d", marks)
	}
}

func TestSimulatePollDeliverIteration_HandlerSucceeds_MarksDelivered(t *testing.T) {
	t.Parallel()

	var marks int
	simulatePollDeliverIteration(func() {
		// success: no panic
	}, func() {
		marks++
	})
	if marks != 1 {
		t.Fatalf("expected exactly one mark on success, got %d", marks)
	}
}

func TestOutboxDedupKeyParam(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value string
		isNil bool
	}{
		{name: "empty", value: "", isNil: true},
		{name: "whitespace", value: "   ", isNil: true},
		{name: "set", value: "sale:123", isNil: false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := outboxDedupKeyParam(tc.value)
			if tc.isNil && got != nil {
				t.Fatalf("outboxDedupKeyParam(%q)=%v want nil", tc.value, got)
			}
			if !tc.isNil {
				if s, ok := got.(string); !ok || s != tc.value {
					t.Fatalf("outboxDedupKeyParam(%q)=%v want %q", tc.value, got, tc.value)
				}
			}
		})
	}
}

func TestNormalizeOutboxTenantID(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "preserves real id", value: "tenant-1", want: "tenant-1"},
		{name: "empty", value: "", want: outboxUnknownTenantID},
		{name: "whitespace", value: "   ", want: outboxUnknownTenantID},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := normalizeOutboxTenantID(tc.value); got != tc.want {
				t.Fatalf("normalizeOutboxTenantID(%q)=%q want %q", tc.value, got, tc.want)
			}
		})
	}
}

func TestNormalizeOutboxCompanyID(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "preserves real id", value: "company-1", want: "company-1"},
		{name: "empty", value: "", want: outboxUnknownCompanyID},
		{name: "whitespace", value: "   ", want: outboxUnknownCompanyID},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := normalizeOutboxCompanyID(tc.value); got != tc.want {
				t.Fatalf("normalizeOutboxCompanyID(%q)=%q want %q", tc.value, got, tc.want)
			}
		})
	}
}

func TestIsValidTenantContextValue(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "valid", value: "tenant-1", want: true},
		{name: "empty", value: "", want: false},
		{name: "whitespace", value: "   ", want: false},
		{name: "undefined", value: "undefined", want: false},
		{name: "null", value: "null", want: false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isValidTenantContextValue(tc.value); got != tc.want {
				t.Fatalf("isValidTenantContextValue(%q)=%v want %v", tc.value, got, tc.want)
			}
		})
	}
}

func TestPollAndDeliver_RespectsContextCancellation(t *testing.T) {
	// Verify that PollAndDeliver exits early when context is cancelled,
	// without attempting to deliver more events.
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // context already cancelled

	o := NewPostgresOutbox(&stubPool{})
	delivered, err := o.PollAndDeliver(ctx, nil, 10)

	if delivered != 0 {
		t.Fatalf("expected 0 delivered on cancelled context, got %d", delivered)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled error, got %v", err)
	}
}

// stubDBTX is a minimal DBTX stub for testing.
type stubDBTX struct{}

func (s *stubDBTX) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return nil, nil
}

func (s *stubDBTX) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return nil
}

func (s *stubDBTX) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

// stubPool is a minimal Pool stub for testing.
type stubPool struct {
	stubDBTX
}

func (p *stubPool) Begin(ctx context.Context) (pgx.Tx, error) {
	return nil, context.Canceled
}

func (p *stubPool) BeginTx(ctx context.Context, _ pgx.TxOptions) (pgx.Tx, error) {
	return p.Begin(ctx)
}

// Test D3: dead-lettering emits the inline dead-letter counter (replaces the former
// escalation-callback abstraction, which has been removed in favor of a single metric path).
func TestD3_DeadLetter_IncrementsCounter(t *testing.T) {
	// Not parallel: asserts on a process-global prometheus counter.
	counter := outboxDeadLetteredTotal.WithLabelValues("ProductCreated")
	before := counterValue(t, counter)
	recordDeadLettered("ProductCreated")
	after := counterValue(t, counter)
	if after-before != 1 {
		t.Fatalf("expected dead-letter counter to increment by 1, got delta %v", after-before)
	}
}

// counterValue reads the current value of a prometheus counter via its dto.Metric,
// avoiding the testutil package (which pulls an extra test-only module dependency).
func counterValue(t *testing.T, c interface{ Write(*dto.Metric) error }) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatalf("failed to read counter: %v", err)
	}
	return m.GetCounter().GetValue()
}
