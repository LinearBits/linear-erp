package approval

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

var voidSale = Binding{Action: ActionVoidSale, ResourceID: "sale-1"}

func TestIssueVerifyRoundTrip(t *testing.T) {
	SetSigningSecret("test-secret-material-at-least-32-chars")
	t.Cleanup(func() { SetSigningSecret("") })
	now := time.Unix(1_800_000_000, 0)

	tok, err := Issue("mgr-1", "t1", "c1", voidSale, now)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Verify(tok, "t1", "c1", now.Add(time.Minute))
	if err != nil || c.ApproverUserID != "mgr-1" {
		t.Fatalf("verify: %v %+v", err, c)
	}
	if _, err := Verify(tok, "t1", "c2", now); !errors.Is(err, ErrScope) {
		t.Fatalf("other company: want ErrScope, got %v", err)
	}
	if _, err := Verify(tok, "t1", "c1", now.Add(TTL+time.Second)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired: want ErrExpired, got %v", err)
	}
	tamperedSuffix := "xx"
	if strings.HasSuffix(tok, tamperedSuffix) {
		tamperedSuffix = "yy"
	}
	if _, err := Verify(tok[:len(tok)-2]+tamperedSuffix, "t1", "c1", now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tampered: want ErrInvalid, got %v", err)
	}
	if _, err := Verify("mgr-1", "t1", "c1", now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bare approver id: want ErrInvalid, got %v", err)
	}
}

func TestNoKeyFailsClosed(t *testing.T) {
	SetSigningSecret("")
	if _, err := Issue("mgr-1", "t1", "c1", voidSale, time.Now()); !errors.Is(err, ErrNoKey) {
		t.Fatalf("issue without key: %v", err)
	}
	if _, err := Verify("a.b", "t1", "c1", time.Now()); !errors.Is(err, ErrNoKey) {
		t.Fatalf("verify without key: %v", err)
	}
}

func TestConsumeIsSingleUse(t *testing.T) {
	SetSigningSecret("test-secret")
	SetNonceStore(nil)
	t.Cleanup(func() { SetSigningSecret(""); SetNonceStore(nil) })
	now := time.Now()
	tok, err := Issue("mgr-1", "t1", "c1", voidSale, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Consume(context.Background(), tok, "t1", "c1", voidSale, now); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if _, err := Consume(context.Background(), tok, "t1", "c1", voidSale, now); !errors.Is(err, ErrUsed) {
		t.Fatalf("second consume = %v, want ErrUsed", err)
	}
	other, _ := Issue("mgr-1", "t1", "c1", voidSale, now)
	if other == tok {
		t.Fatal("two tokens for the same approver are identical")
	}
}

func TestConsumeEnforcesBinding(t *testing.T) {
	SetSigningSecret("test-secret")
	SetNonceStore(nil)
	t.Cleanup(func() { SetSigningSecret(""); SetNonceStore(nil) })
	now := time.Now()
	amount := func(v float64) *float64 { return &v }
	open := Binding{Action: ActionOpenSession, ResourceID: "reg-1", Amount: amount(100)}

	cases := []struct {
		name   string
		issued Binding
		want   Binding
		err    error
	}{
		{"same action and resource", voidSale, voidSale, nil},
		{"action is case-insensitive", Binding{Action: " VOID_SALE ", ResourceID: "sale-1"}, voidSale, nil},
		{"other action", voidSale, Binding{Action: ActionOpenSession, ResourceID: "sale-1"}, ErrBinding},
		{"other resource", voidSale, Binding{Action: ActionVoidSale, ResourceID: "sale-2"}, ErrBinding},
		{"unbound token on a resource consumer", Binding{Action: ActionVoidSale}, voidSale, ErrBinding},
		{"consumer with no action", voidSale, Binding{ResourceID: "sale-1"}, ErrBinding},
		{"same amount", open, Binding{Action: ActionOpenSession, ResourceID: "reg-1", Amount: amount(100.001)}, nil},
		{"other amount", open, Binding{Action: ActionOpenSession, ResourceID: "reg-1", Amount: amount(1000)}, ErrBinding},
		{"token without amount", Binding{Action: ActionOpenSession, ResourceID: "reg-1"}, open, nil},
		{"token without amount, amount required", Binding{Action: ActionOpenSession, ResourceID: "reg-1"},
			Binding{Action: ActionOpenSession, ResourceID: "reg-1", Amount: amount(100), AmountRequired: true}, ErrBinding},
		{"one minor unit apart within tolerance", Binding{Action: ActionCloseSession, ResourceID: "s-1", Amount: amount(12.34)},
			Binding{Action: ActionCloseSession, ResourceID: "s-1", Amount: amount(12.35), AmountTolerance: 0.01}, nil},
		{"one minor unit apart without tolerance", Binding{Action: ActionCloseSession, ResourceID: "s-1", Amount: amount(12.34)},
			Binding{Action: ActionCloseSession, ResourceID: "s-1", Amount: amount(12.35)}, ErrBinding},
		{"two minor units apart", Binding{Action: ActionCloseSession, ResourceID: "s-1", Amount: amount(12.34)},
			Binding{Action: ActionCloseSession, ResourceID: "s-1", Amount: amount(12.36), AmountTolerance: 0.01}, ErrBinding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok, err := Issue("mgr-1", "t1", "c1", tc.issued, now)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Consume(context.Background(), tok, "t1", "c1", tc.want, now)
			if !errors.Is(err, tc.err) {
				t.Fatalf("Consume = %v, want %v", err, tc.err)
			}
		})
	}
}

func TestBindingMismatchDoesNotBurnToken(t *testing.T) {
	SetSigningSecret("test-secret")
	SetNonceStore(nil)
	t.Cleanup(func() { SetSigningSecret(""); SetNonceStore(nil) })
	now := time.Now()
	tok, _ := Issue("mgr-1", "t1", "c1", voidSale, now)
	if _, err := Consume(context.Background(), tok, "t1", "c1", Binding{Action: ActionOpenSession}, now); !errors.Is(err, ErrBinding) {
		t.Fatalf("mismatch = %v", err)
	}
	if _, err := Consume(context.Background(), tok, "t1", "c1", voidSale, now); err != nil {
		t.Fatalf("matching consume after mismatch: %v", err)
	}
}

func TestConsumeEnforcesRequester(t *testing.T) {
	SetSigningSecret("test-secret")
	SetNonceStore(nil)
	t.Cleanup(func() { SetSigningSecret(""); SetNonceStore(nil) })
	now := time.Now()
	issued := Binding{Action: ActionVoidSale, ResourceID: "sale-1", RequesterUserID: "cashier-1"}
	tok, err := Issue("mgr-1", "t1", "c1", issued, now)
	if err != nil {
		t.Fatal(err)
	}
	other := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-2"})
	if _, err := Consume(other, tok, "t1", "c1", voidSale, now); !errors.Is(err, ErrBinding) {
		t.Fatalf("other user = %v, want ErrBinding", err)
	}
	if _, err := Consume(context.Background(), tok, "t1", "c1", voidSale, now); !errors.Is(err, ErrBinding) {
		t.Fatalf("no caller = %v, want ErrBinding", err)
	}
	requester := tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: "c1", UserID: "cashier-1"})
	if _, err := Consume(requester, tok, "t1", "c1", voidSale, now); err != nil {
		t.Fatalf("requester consume: %v", err)
	}
}

// Every approval names the action it approves: an unbound token is never
// minted, so no consumer can be handed one.
func TestIssueRefusesUnboundToken(t *testing.T) {
	SetSigningSecret("test-secret")
	t.Cleanup(func() { SetSigningSecret("") })
	for _, b := range []Binding{{}, {Action: "  "}, {ResourceID: "sale-1"}} {
		if tok, err := Issue("mgr-1", "t1", "c1", b, time.Now()); !errors.Is(err, ErrInvalid) || tok != "" {
			t.Fatalf("Issue(%+v) = %q, %v; want ErrInvalid", b, tok, err)
		}
	}
}

func TestConsumeSecondPerson(t *testing.T) {
	SetSigningSecret("test-secret-material-at-least-32-chars")
	t.Cleanup(func() { SetSigningSecret("") })
	now := time.Now()
	ctx := tenant.WithScope(context.Background(), tenant.Scope{UserID: "cashier", TenantID: "t1", CompanyID: "c1"})
	for _, actor := range []string{"cashier", "manager"} {
		token, err := Issue(actor, "t1", "c1", voidSale, now)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ConsumeSecondPerson(ctx, token, "t1", "c1", Binding{Action: ActionVoidSale, ResourceID: "other"}, now)
		if !errors.Is(err, ErrBinding) {
			t.Fatalf("wrong resource returned %v", err)
		}
		result, err := ConsumeSecondPerson(ctx, token, "t1", "c1", voidSale, now)
		if actor == "cashier" {
			if !errors.Is(err, ErrSelfApproval) {
				t.Fatalf("own request returned %v", err)
			}
		} else if err != nil || result.ApproverUserID != actor {
			t.Fatalf("second person failed %v", err)
		}
		if _, err := ConsumeSecondPerson(ctx, token, "t1", "c1", voidSale, now); !errors.Is(err, ErrUsed) {
			t.Fatalf("replay returned %v", err)
		}
	}
}

// Two servers of one deployment run different keys for a moment while the key
// is replaced: an approval given at one must hold at the other.
func TestApprovalSignedUnderAPreviousSecret(t *testing.T) {
	t.Cleanup(func() { SetSigningSecret("test-secret") })
	now := time.Now()
	SetSigningSecret("old")
	token, err := Issue("mgr", "t1", "c1", Binding{Action: ActionVoidSale}, now)
	if err != nil {
		t.Fatal(err)
	}
	SetSigningSecret("new")
	if _, err := Verify(token, "t1", "c1", now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a secret the server does not have: err = %v, want ErrInvalid", err)
	}
	SetSigningSecret("new", "old")
	if _, err := Verify(token, "t1", "c1", now); err != nil {
		t.Fatalf("a token under the previous secret: %v", err)
	}
	fresh, err := Issue("mgr", "t1", "c1", Binding{Action: ActionVoidSale}, now)
	if err != nil {
		t.Fatal(err)
	}
	SetSigningSecret("new")
	if _, err := Verify(fresh, "t1", "c1", now); err != nil {
		t.Fatalf("new tokens are signed with the current secret: %v", err)
	}
}
