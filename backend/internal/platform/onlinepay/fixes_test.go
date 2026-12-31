package onlinepay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"

	"github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/secretbox"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

type stubTxMgr struct {
	db.TxManager
	withTx func(ctx context.Context, fn db.TxFunc) error
}

func (m *stubTxMgr) WithTx(ctx context.Context, fn db.TxFunc) error {
	return m.withTx(ctx, fn)
}

func (m *stubTxMgr) WithTxOptions(ctx context.Context, _ pgx.TxOptions, fn db.TxFunc) error {
	return m.withTx(ctx, fn)
}

type stubRow struct {
	scanFn func(dest ...any) error
}

func (r stubRow) Scan(dest ...any) error { return r.scanFn(dest...) }

type stubRows struct {
	pgx.Rows
	idx  int
	data [][]any
	err  error
}

func (r *stubRows) Close()                                       {}
func (r *stubRows) Err() error                                   { return r.err }
func (r *stubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *stubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *stubRows) Next() bool {
	if r.idx >= len(r.data) {
		return false
	}
	r.idx++
	return true
}
func (r *stubRows) Scan(dest ...any) error {
	row := r.data[r.idx-1]
	for i := range dest {
		switch d := dest[i].(type) {
		case *string:
			*d = row[i].(string)
		case *int64:
			*d = row[i].(int64)
		case *int:
			*d = row[i].(int)
		case *bool:
			*d = row[i].(bool)
		case *time.Time:
			*d = row[i].(time.Time)
		case **time.Time:
			if row[i] != nil {
				t := row[i].(time.Time)
				*d = &t
			}
		default:
			return fmt.Errorf("unsupported dest type %T", dest[i])
		}
	}
	return nil
}
func (r *stubRows) Values() ([]any, error) { return nil, nil }
func (r *stubRows) RawValues() [][]byte    { return nil }
func (r *stubRows) Conn() *pgx.Conn        { return nil }

type stubPool struct {
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
	execFn     func(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (p *stubPool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.queryFn(ctx, sql, args...)
}
func (p *stubPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.queryRowFn(ctx, sql, args...)
}
func (p *stubPool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.execFn(ctx, sql, args...)
}
func (p *stubPool) Begin(context.Context) (pgx.Tx, error)                   { return nil, errors.New("unused") }
func (p *stubPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)  { return nil, errors.New("unused") }

type stubProvider struct {
	name     string
	refundFn func(ctx context.Context, key string, req RefundRequest) (*Refund, error)
}

func (p *stubProvider) Name() string                                             { return p.name }
func (p *stubProvider) Title() string                                            { return "StubPay" }
func (p *stubProvider) CheckKey(string) (KeyInfo, error)                         { return KeyInfo{}, nil }
func (p *stubProvider) CheckWebhookSecret(string) error                          { return nil }
func (p *stubProvider) Verify(context.Context, string) error                     { return nil }
func (p *stubProvider) WebhookEvents() []string                                  { return nil }
func (p *stubProvider) Minor(d decimal.Decimal, _ string) (int64, error)         { return d.Shift(2).IntPart(), nil }
func (p *stubProvider) Major(m int64, _ string) decimal.Decimal                  { return decimal.New(m, -2) }
func (p *stubProvider) CreateCheckout(context.Context, string, CheckoutRequest) (*Checkout, error) {
	return nil, errors.New("unused")
}
func (p *stubProvider) Checkout(context.Context, string, string) (*Checkout, error) { return nil, errors.New("unused") }
func (p *stubProvider) ExpireCheckout(context.Context, string, string) error        { return nil }
func (p *stubProvider) ParseWebhook([]byte, http.Header, string, time.Time) (*Event, error) {
	return nil, errors.New("unused")
}
func (p *stubProvider) Refund(ctx context.Context, key string, req RefundRequest) (*Refund, error) {
	return p.refundFn(ctx, key, req)
}
func (p *stubProvider) PaymentURL(string, bool) string { return "" }

func attemptStubRow(id, provider, paymentID, currency string, amountMinor, refundedMinor int64, status string, createdAt time.Time) []any {
	return []any{
		id, provider, PurposeOrder, "ord-1",
		decimal.New(amountMinor, -2).String(), amountMinor, currency, status,
		"cs_" + id, paymentID, "", "https://example.com/return", nil, nil,
		refundedMinor, int64(0), "", "", "", "", nil, createdAt, createdAt,
	}
}

func newStubService(pool db.Pool, tx db.TxManager, provider Provider) (*Service, context.Context) {
	encKey := []byte("0123456789abcdef0123456789abcdef")
	s := New(config.Config{EncryptionKey: encKey}, pool, tx, nil, func(context.Context) time.Time {
		return time.Unix(1_800_000_000, 0).UTC()
	}, provider)
	ctx := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1"})
	return s, ctx
}

func sealedKey(t *testing.T, companyID, plain string) string {
	t.Helper()
	box := secretbox.NewWithRotation([]byte("0123456789abcdef0123456789abcdef"), nil, SealPurpose)
	sealed, err := box.Seal(plain, companyID)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func TestClampCheckoutExpiryAndStripeZeroExpiry(t *testing.T) {
	now := time.Unix(1_800_000_000, 500_000_000).UTC()
	if got, want := clampCheckoutExpiry(now, time.Time{}), now.Add(checkoutLife).UTC().Truncate(time.Second); !got.Equal(want) {
		t.Errorf("zero expiry = %v, want %v", got, want)
	}
	short := now.Add(20 * time.Minute)
	if got := clampCheckoutExpiry(now, short); !got.After(now.Add(leastLife)) {
		t.Errorf("short expiry %v must be clamped above leastLife (%v)", got, now.Add(leastLife))
	}
	valid := now.Add(45 * time.Minute)
	if got := clampCheckoutExpiry(now, valid); !got.Equal(valid.UTC().Truncate(time.Second)) {
		t.Errorf("valid expiry = %v, want %v", got, valid.UTC().Truncate(time.Second))
	}
	tooLong := now.Add(48 * time.Hour)
	if got := clampCheckoutExpiry(now, tooLong); !got.Equal(now.Add(maxCheckoutLife).UTC().Truncate(time.Second)) {
		t.Errorf("too-long expiry = %v, want %v", got, now.Add(maxCheckoutLife).UTC().Truncate(time.Second))
	}

	fake := &fakeStripe{answer: func(*http.Request, url.Values) (int, string) { return 200, sessionJSON("open", "unpaid", "") }}
	if _, err := NewStripe(fake, "https://stripe.test").CreateCheckout(context.Background(), testKey, CheckoutRequest{
		Key: "attempt-1", AmountMinor: 11400, Currency: "EGP", Description: "Order 1",
		SuccessURL: "https://shop.example.com/ok", CancelURL: "https://shop.example.com/cancel",
	}); err != nil {
		t.Fatalf("CreateCheckout zero ExpiresAt: %v", err)
	}
	if fake.bodies[0].Has("expires_at") {
		t.Fatalf("expected expires_at to be omitted when zero, got %q", fake.bodies[0].Get("expires_at"))
	}
}

func TestRevolutCreateCheckoutSendsISOPendingExpiry(t *testing.T) {
	fake := &revolutFakeEgress{
		status: http.StatusCreated,
		body: `{
			"id": "` + testRevolutOrderID + `",
			"state": "pending",
			"amount": 11400,
			"currency": "EUR",
			"checkout_url": "https://sandbox-checkout.revolut.com/payment-link/abc"
		}`,
	}
	rev := NewRevolut(fake, "https://merchant.test", "https://sandbox-merchant.test")
	if _, err := rev.CreateCheckout(context.Background(), testRevolutSandboxKey, CheckoutRequest{
		Key:         "att-1",
		AmountMinor: 11400,
		Currency:    "EUR",
		Description: "Order 1",
		SuccessURL:  "https://shop.example.com/ok",
		ExpiresIn:   36 * time.Minute,
	}); err != nil {
		t.Fatalf("CreateCheckout: %v", err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(fake.bodies[0]), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["expire_pending_after"] != "PT36M" {
		t.Fatalf("expire_pending_after = %v, want PT36M", sent["expire_pending_after"])
	}

	for d, want := range map[time.Duration]string{
		20 * time.Minute:        "PT20M",
		60 * time.Minute:        "PT1H",
		26 * time.Hour:          "P1DT2H",
		45 * 24 * time.Hour:    "P30D",
		90 * time.Second:       "PT2M",
	} {
		if got := formatRevolutPendingExpiry(d); got != want {
			t.Errorf("formatRevolutPendingExpiry(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestRefundAcrossAttemptsResetsStateOnRetryAndRejectsEmptyPlan(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	var refundCalls int
	provider := &stubProvider{
		name: "stub",
		refundFn: func(_ context.Context, _ string, req RefundRequest) (*Refund, error) {
			refundCalls++
			return &Refund{ID: fmt.Sprintf("re_%d", refundCalls), AmountMinor: req.AmountMinor, Currency: req.Currency, Status: "succeeded"}, nil
		},
	}

	var txAttempts int
	tx := &stubTxMgr{withTx: func(ctx context.Context, fn db.TxFunc) error {
		txAttempts++
		if err := fn(ctx, nil); err != nil {
			return err
		}
		if txAttempts == 1 {
			// Simulate a transient retry of the planning transaction after
			// remaining reached 0 and currency was populated on attempt 1.
			return fn(ctx, nil)
		}
		return nil
	}}
	keySealed := sealedKey(t, "c1", "sk_test_1234567890")
	pool := &stubPool{
		queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
			switch {
			case strings.Contains(sql, "FROM online_payment_accounts"):
				return stubRow{scanFn: func(dest ...any) error {
					*dest[0].(*string) = "acc-1"
					*dest[1].(*string) = "stub"
					*dest[2].(*string) = keySealed
					*dest[3].(*string) = keySealed
					*dest[4].(*string) = "whk"
					*dest[5].(*string) = "7890"
					*dest[6].(*bool) = false
					*dest[7].(*bool) = true
					*dest[8].(*bool) = true
					return nil
				}}
			case strings.Contains(sql, "FROM online_payment_attempts") && strings.Contains(sql, "id = $3"):
				return stubRow{scanFn: func(dest ...any) error {
					return (&stubRows{data: [][]any{attemptStubRow("a1", "stub", "pi_1", "USD", 1000, 0, StatusPaid, now)}}).NextAndScan(dest)
				}}
			case strings.Contains(sql, "sum(amount_minor)"):
				return stubRow{scanFn: func(dest ...any) error {
					*dest[0].(*int64) = 0
					*dest[1].(*int64) = 0
					return nil
				}}
			case strings.Contains(sql, "SELECT id, attempt_id, status, amount_minor"):
				return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
			case strings.Contains(sql, "INSERT INTO online_payment_refunds"):
				return stubRow{scanFn: func(dest ...any) error {
					*dest[0].(*string) = "r1"
					return nil
				}}
			default:
				return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
			}
		},
		queryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if strings.Contains(sql, "FROM online_payment_attempts") {
				return &stubRows{data: [][]any{attemptStubRow("a1", "stub", "pi_1", "USD", 1000, 0, StatusPaid, now)}}, nil
			}
			return &stubRows{}, nil
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}

	s, ctx := newStubService(pool, tx, provider)
	got, err := s.refundAcrossAttempts(ctx, provider, RefundOrder{
		Purpose: PurposeOrder, ReferenceID: "ord-1", Key: "k1", Amount: decimal.RequireFromString("10.00"),
	})
	if err != nil {
		t.Fatalf("refundAcrossAttempts retry: %v", err)
	}
	if !got.Amount.Equal(decimal.RequireFromString("10.00")) || got.Currency != "USD" || refundCalls != 1 {
		t.Fatalf("got=%+v refundCalls=%d, want $10.00 USD and 1 provider call", got, refundCalls)
	}

	// Empty paid attempts must fail with RefundProblem instead of returning $0 success.
	emptyPool := &stubPool{
		queryRowFn: pool.queryRowFn,
		queryFn:    func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) { return &stubRows{}, nil },
		execFn:     pool.execFn,
	}
	sEmpty, ctxEmpty := newStubService(emptyPool, &stubTxMgr{withTx: func(ctx context.Context, fn db.TxFunc) error { return fn(ctx, nil) }}, provider)
	var rp *RefundProblem
	if _, err := sEmpty.refundAcrossAttempts(ctxEmpty, provider, RefundOrder{
		Purpose: PurposeOrder, ReferenceID: "ord-1", Key: "k2", Amount: decimal.RequireFromString("10.00"),
	}); !errors.As(err, &rp) {
		t.Fatalf("expected RefundProblem for empty paid attempts, got %v", err)
	}
}

func (r *stubRows) NextAndScan(dest []any) error {
	r.Next()
	return r.Scan(dest...)
}

func TestAllPaidAttemptsPaginatesPastFiveAndOneHundred(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	var offsets []int
	pool := &stubPool{
		queryFn: func(_ context.Context, _ string, args ...any) (pgx.Rows, error) {
			limit := args[4].(int)
			offset := args[5].(int)
			offsets = append(offsets, offset)
			total := 105
			if offset >= total {
				return &stubRows{}, nil
			}
			end := min(offset+limit, total)
			data := make([][]any, 0, end-offset)
			for i := offset; i < end; i++ {
				data = append(data, attemptStubRow(fmt.Sprintf("a-%d", i), "stub", fmt.Sprintf("pi_%d", i), "USD", 100, 0, StatusPaid, now))
			}
			return &stubRows{data: data}, nil
		},
	}
	s, ctx := newStubService(pool, nil, &stubProvider{name: "stub"})
	got, err := s.allPaidAttempts(ctx, PurposeOrder, "ord-1")
	if err != nil {
		t.Fatalf("allPaidAttempts: %v", err)
	}
	if len(got) != 105 || len(offsets) != 2 || offsets[0] != 0 || offsets[1] != 100 {
		t.Fatalf("got %d attempts across offsets %v, want 105 across [0 100]", len(got), offsets)
	}
}

func TestAbandonRefundLocksRowsForUpdate(t *testing.T) {
	var sawForUpdate, updated bool
	pool := &stubPool{
		queryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
			if strings.Contains(sql, "FOR UPDATE") && strings.Contains(sql, "ORDER BY id") {
				sawForUpdate = true
			}
			return &stubRows{data: [][]any{{"asked"}, {"done"}}}, nil
		},
		execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
			updated = true
			return pgconn.NewCommandTag("UPDATE 1"), nil
		},
	}
	s, ctx := newStubService(pool, nil, &stubProvider{name: "stub"})
	err := s.AbandonRefund(ctx, "order:1:0:100")
	if !sawForUpdate {
		t.Fatal("expected SELECT ... ORDER BY id FOR UPDATE")
	}
	if !apperr.IsClientStatus(err) || updated {
		t.Fatalf("expected conflict refusing abandonment when done row exists, got err=%v updated=%v", err, updated)
	}
}

func TestRefundEventsOutOfOrderAndPreservesManualRefund(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	tx := &stubTxMgr{withTx: func(ctx context.Context, fn db.TxFunc) error { return fn(ctx, nil) }}

	t.Run("applyRefundFailed retries when checkout payment id missing and pending exists", func(t *testing.T) {
		claimed := false
		pool := &stubPool{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if strings.Contains(sql, "provider_payment_id IS NULL") {
					return stubRow{scanFn: func(dest ...any) error { *dest[0].(*bool) = true; return nil }}
				}
				return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
			},
			execFn: func(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
				if strings.Contains(sql, "online_payment_events") {
					claimed = true
				}
				return pgconn.NewCommandTag("INSERT 1"), nil
			},
		}
		s, ctx := newStubService(pool, tx, &stubProvider{name: "stub"})
		err := s.applyRefundFailed(ctx, "stub", &Event{ID: "evt_1", Type: "refund.failed", Kind: EventRefundFailed, PaymentID: "pi_1", RefundID: "re_1", RefundedMinor: 5000})
		if err == nil || claimed {
			t.Fatalf("expected retryable error without claiming event, got err=%v claimed=%v", err, claimed)
		}
	})

	t.Run("applyRefundFailed retries when inflight refund lacks provider_refund_id", func(t *testing.T) {
		pool := &stubPool{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if strings.Contains(sql, "FROM online_payment_attempts") {
					return stubRow{scanFn: func(dest ...any) error {
						return (&stubRows{data: [][]any{attemptStubRow("a1", "stub", "pi_1", "USD", 10000, 8000, StatusPaid, now)}}).NextAndScan(dest)
					}}
				}
				if strings.Contains(sql, "AND status = 'failed'") {
					return stubRow{scanFn: func(dest ...any) error { *dest[0].(*bool) = false; return nil }}
				}
				if strings.Contains(sql, "COALESCE(provider_refund_id, '') = ''") {
					return stubRow{scanFn: func(dest ...any) error { *dest[0].(*bool) = true; return nil }}
				}
				return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
			},
			queryFn: func(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
				return &stubRows{}, nil
			},
			execFn: func(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
				return pgconn.NewCommandTag("INSERT 1"), nil
			},
		}
		s, ctx := newStubService(pool, tx, &stubProvider{name: "stub"})
		err := s.applyRefundFailed(ctx, "stub", &Event{ID: "evt_2", Type: "refund.failed", Kind: EventRefundFailed, PaymentID: "pi_1", RefundID: "re_missing", RefundedMinor: 5000})
		if err == nil || !strings.Contains(err.Error(), "provider refund id") {
			t.Fatalf("expected retryable error for missing provider_refund_id, got %v", err)
		}
	})

	t.Run("applyRefundFailed subtracts only done row preserving manual refunds", func(t *testing.T) {
		var updateSQL string
		var updateArgs []any
		pool := &stubPool{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				switch {
				case strings.Contains(sql, "FROM online_payment_attempts"):
					return stubRow{scanFn: func(dest ...any) error {
						return (&stubRows{data: [][]any{attemptStubRow("a1", "stub", "pi_1", "USD", 10000, 8000, StatusPaid, now)}}).NextAndScan(dest)
					}}
				case strings.Contains(sql, "sum(amount_minor)"):
					return stubRow{scanFn: func(dest ...any) error {
						*dest[0].(*int64) = 0 // asked
						*dest[1].(*int64) = 0 // done
						return nil
					}}
				default:
					return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
				}
			},
			queryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
				if strings.Contains(sql, "UPDATE online_payment_refunds") {
					return &stubRows{data: [][]any{{"done", int64(5000)}}}, nil
				}
				return &stubRows{}, nil
			},
			execFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
				if strings.Contains(sql, "UPDATE online_payment_attempts") {
					updateSQL = sql
					updateArgs = args
				}
				return pgconn.NewCommandTag("INSERT 1"), nil
			},
		}
		s, ctx := newStubService(pool, tx, &stubProvider{name: "stub"})
		if err := s.applyRefundFailed(ctx, "stub", &Event{
			ID: "evt_3", Type: "refund.failed", Kind: EventRefundFailed,
			PaymentID: "pi_1", RefundID: "re_50", RefundedMinor: 5000,
		}); err != nil {
			t.Fatalf("applyRefundFailed: %v", err)
		}
		if !strings.Contains(updateSQL, "GREATEST($5::bigint, GREATEST(0::bigint, refunded_minor - $6::bigint))") {
			t.Fatalf("expected subtraction SQL preserving manual refunds, got: %s", updateSQL)
		}
		if updateArgs[4].(int64) != 0 || updateArgs[5].(int64) != 5000 {
			t.Fatalf("unexpected args done=%v reversedDoneMinor=%v", updateArgs[4], updateArgs[5])
		}
	})

	t.Run("applyRefundFailed does not subtract asked row from manual dashboard refunds", func(t *testing.T) {
		var updateArgs []any
		pool := &stubPool{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				switch {
				case strings.Contains(sql, "FROM online_payment_attempts"):
					return stubRow{scanFn: func(dest ...any) error {
						return (&stubRows{data: [][]any{attemptStubRow("a1", "stub", "pi_1", "USD", 10000, 5000, StatusPaid, now)}}).NextAndScan(dest)
					}}
				case strings.Contains(sql, "sum(amount_minor)"):
					return stubRow{scanFn: func(dest ...any) error {
						*dest[0].(*int64) = 3000 // asked
						*dest[1].(*int64) = 0    // done
						return nil
					}}
				default:
					return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
				}
			},
			queryFn: func(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
				if strings.Contains(sql, "UPDATE online_payment_refunds") {
					return &stubRows{data: [][]any{{"asked", int64(3000)}}}, nil
				}
				return &stubRows{}, nil
			},
			execFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
				if strings.Contains(sql, "UPDATE online_payment_attempts") {
					updateArgs = args
				}
				return pgconn.NewCommandTag("INSERT 1"), nil
			},
		}
		s, ctx := newStubService(pool, tx, &stubProvider{name: "stub"})
		if err := s.applyRefundFailed(ctx, "stub", &Event{
			ID: "evt_3b", Type: "refund.failed", Kind: EventRefundFailed,
			PaymentID: "pi_1", RefundID: "re_30", RefundedMinor: 3000,
		}); err != nil {
			t.Fatalf("applyRefundFailed: %v", err)
		}
		if updateArgs[5].(int64) != 0 {
			t.Fatalf("expected 0 subtracted for asked row, got %v", updateArgs[5])
		}
	})

	t.Run("applyRefund alerts staff when only unconfirmed asked row covers amount", func(t *testing.T) {
		var reviewReason string
		pool := &stubPool{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				switch {
				case strings.Contains(sql, "FROM online_payment_attempts"):
					return stubRow{scanFn: func(dest ...any) error {
						return (&stubRows{data: [][]any{attemptStubRow("a1", "stub", "pi_1", "USD", 10000, 0, StatusPaid, now)}}).NextAndScan(dest)
					}}
				case strings.Contains(sql, "sum(amount_minor)"):
					return stubRow{scanFn: func(dest ...any) error {
						*dest[0].(*int64) = 5000 // unconfirmed 'asked'
						*dest[1].(*int64) = 0    // confirmed 'done'
						return nil
					}}
				default:
					return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
				}
			},
			execFn: func(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
				if strings.Contains(sql, "UPDATE online_payment_attempts") && strings.Contains(sql, "review_reason") {
					reviewReason = args[5].(string)
				}
				return pgconn.NewCommandTag("INSERT 1"), nil
			},
		}
		s, ctx := newStubService(pool, tx, &stubProvider{name: "stub"})
		if err := s.applyRefund(ctx, "stub", &Event{
			ID: "evt_4", Type: "charge.refunded", Kind: EventRefund,
			PaymentID: "pi_1", RefundedMinor: 5000, Currency: "USD",
		}); err != nil {
			t.Fatalf("applyRefund: %v", err)
		}
		if reviewReason != ReviewRefunded {
			t.Fatalf("expected ReviewRefunded alert when only asked=5000 and done=0, got %q", reviewReason)
		}
	})
}

func TestAutoRefundExhausted(t *testing.T) {
	keySealed := sealedKey(t, "c1", "sk_test_1234567890")
	makePool := func(hasAccount, stopped bool) *stubPool {
		return &stubPool{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if strings.Contains(sql, "FROM online_payment_accounts") {
					if !hasAccount {
						return stubRow{scanFn: func(_ ...any) error { return pgx.ErrNoRows }}
					}
					return stubRow{scanFn: func(dest ...any) error {
						*dest[0].(*string) = "acc-1"
						*dest[1].(*string) = "stub"
						*dest[2].(*string) = keySealed
						*dest[3].(*string) = keySealed
						*dest[4].(*string) = "whk"
						*dest[5].(*string) = "7890"
						*dest[6].(*bool) = false
						*dest[7].(*bool) = true
						*dest[8].(*bool) = true
						return nil
					}}
				}
				return stubRow{scanFn: func(dest ...any) error {
					*dest[0].(*bool) = stopped
					return nil
				}}
			},
		}
	}
	for _, tc := range []struct {
		name               string
		hasAccount, stopDB bool
		want               bool
	}{
		{"no account stops auto refund", false, false, true},
		{"terminal or exhausted stops auto refund", true, true, true},
		{"active retry continues", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, ctx := newStubService(makePool(tc.hasAccount, tc.stopDB), nil, &stubProvider{name: "stub"})
			got, err := s.AutoRefundExhausted(ctx, "order:1:0:500")
			if err != nil || got != tc.want {
				t.Fatalf("got (%v, %v), want (%v, nil)", got, err, tc.want)
			}
		})
	}
}
