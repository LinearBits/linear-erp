package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	corehandlers "github.com/LinearBits/linear-erp/internal/modules/workflow/adapters/core"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
)

// triggerStorePool is an in-memory stand-in for the table the trigger
// credentials read: workflow_secrets (keyed by company and name).
type triggerStorePool struct {
	emptyPool
	secrets map[string]string
	queries []string
}

func newTriggerStorePool() *triggerStorePool {
	return &triggerStorePool{secrets: map[string]string{}}
}

func (p *triggerStorePool) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.queries = append(p.queries, sql)
	if strings.Contains(sql, "INSERT INTO workflow_secrets") {
		p.secrets[args[2].(string)+"/"+args[3].(string)] = args[4].(string)
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (p *triggerStorePool) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	p.queries = append(p.queries, sql)
	switch {
	case strings.Contains(sql, "SELECT encrypted_value FROM workflow_secrets"):
		encrypted, ok := p.secrets[args[1].(string)+"/"+args[2].(string)]
		return mockRow{scanFunc: func(dest ...any) error {
			if !ok {
				return pgx.ErrNoRows
			}
			*(dest[0].(*string)) = encrypted
			return nil
		}}
	}
	return mockRow{scanFunc: func(...any) error { return pgx.ErrNoRows }}
}

func (p *triggerStorePool) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	p.queries = append(p.queries, sql)
	return &sliceRows{done: true}, nil
}

func newTriggerCredentialService(pool *triggerStorePool) *Service {
	return &Service{repo: NewRepository(pool), crypto: NewSecretCrypto(testAppKey)}
}

func companyCtx(companyID string) context.Context {
	return tenant.WithScope(context.Background(), tenant.Scope{TenantID: "t1", CompanyID: companyID})
}

func TestWebhookSecret_IsPerWorkflowAndPerCompany(t *testing.T) {
	pool := newTriggerStorePool()
	svc := newTriggerCredentialService(pool)
	ctx := companyCtx("company-1")

	if _, err := svc.WebhookSecret(ctx, "wf-a"); !errors.Is(err, corehandlers.ErrTriggerSecretMissing) {
		t.Fatalf("no secret issued: err = %v, want ErrTriggerSecretMissing", err)
	}

	secretA, err := svc.RotateWebhookSecret(ctx, "wf-a")
	if err != nil {
		t.Fatalf("RotateWebhookSecret: %v", err)
	}
	if !strings.HasPrefix(secretA, "whsec_") || len(secretA) != len("whsec_")+64 {
		t.Fatalf("issued secret %q is not whsec_ + 32 random bytes in hex", secretA)
	}
	for name, stored := range pool.secrets {
		if strings.Contains(stored, secretA) {
			t.Fatalf("secret stored in plaintext under %s", name)
		}
	}
	if got, err := svc.WebhookSecret(ctx, "wf-a"); err != nil || got != secretA {
		t.Fatalf("WebhookSecret(wf-a) = %q, %v; want the issued secret", got, err)
	}

	// Another workflow of the same company has its own secret (here: none).
	if _, err := svc.WebhookSecret(ctx, "wf-b"); !errors.Is(err, corehandlers.ErrTriggerSecretMissing) {
		t.Fatalf("wf-b answered with wf-a's secret: err = %v", err)
	}
	secretB, err := svc.RotateWebhookSecret(ctx, "wf-b")
	if err != nil || secretB == secretA {
		t.Fatalf("wf-b secret = %q, %v; want a different secret", secretB, err)
	}
	// Another company never sees it.
	if _, err := svc.WebhookSecret(companyCtx("company-2"), "wf-a"); !errors.Is(err, corehandlers.ErrTriggerSecretMissing) {
		t.Fatalf("company-2 read company-1's secret: err = %v", err)
	}

	// Rotating replaces the secret: the old one is gone.
	rotated, err := svc.RotateWebhookSecret(ctx, "wf-a")
	if err != nil || rotated == secretA {
		t.Fatalf("rotated secret = %q, %v; want a new value", rotated, err)
	}
	if got, _ := svc.WebhookSecret(ctx, "wf-a"); got != rotated {
		t.Fatalf("WebhookSecret after rotation = %q, want %q", got, rotated)
	}
}

// Trigger secrets guard public entry points: the company secret API must not
// be able to write them, and neither it nor a running workflow may read them.
func TestTriggerSecrets_AreOutOfReachOfTheCompanySecretAPI(t *testing.T) {
	pool := newTriggerStorePool()
	repo := NewRepository(pool)
	ctx := companyCtx("company-1")
	reserved := webhookSecretName("wf-a")

	err := repo.CreateSecret(ctx, &Secret{ID: "s1", Name: reserved, TenantID: "t1", CompanyID: "company-1"}, "ciphertext")
	if !apperr.IsBadRequest(err) || len(pool.secrets) != 0 {
		t.Fatalf("CreateSecret(%q) err = %v, stored = %v; want a validation error and nothing stored", reserved, err, pool.secrets)
	}
	if err := repo.UpdateSecret(ctx, "s1", reserved, ""); !apperr.IsBadRequest(err) {
		t.Fatalf("renaming a secret to %q: err = %v, want a validation error", reserved, err)
	}
	if err := repo.PutTriggerSecret(ctx, "webhook_secret", "ciphertext"); err == nil {
		t.Fatal("PutTriggerSecret accepted a name outside the reserved prefix")
	}

	pool.queries = nil
	if _, err := repo.ListSecrets(ctx); err != nil {
		t.Fatalf("ListSecrets: %v", err)
	}
	if _, err := repo.SecretMap(ctx, NewSecretCrypto(testAppKey)); err != nil {
		t.Fatalf("SecretMap: %v", err)
	}
	_, _ = repo.GetSecret(ctx, "s1")
	_ = repo.DeleteSecret(ctx, "s1")
	if len(pool.queries) < 4 {
		t.Fatalf("expected 4 secret queries, saw %d", len(pool.queries))
	}
	for _, q := range pool.queries {
		if !strings.Contains(q, "NOT starts_with(name, 'trigger:')") {
			t.Fatalf("a company secret query can reach trigger secrets:\n%s", q)
		}
	}
}
