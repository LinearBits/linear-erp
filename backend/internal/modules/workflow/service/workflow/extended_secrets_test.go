package workflowsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// uniqueSecretsRepo keeps secrets the way the store does: one live secret per
// name, enforced by a unique index whose violation comes back wrapped, exactly
// as the secret statements return it. It also keeps the stored ciphertexts.
type uniqueSecretsRepo struct {
	*memoryRepo
	ciphertexts map[string]string
	failWith    error
}

func (r *uniqueSecretsRepo) nameTaken(id, name string) bool {
	for otherID, other := range r.secrets {
		if otherID != id && other.Name == name {
			return true
		}
	}
	return false
}

func uniqueIndexViolation(op string) error {
	return fmt.Errorf("%s: %w", op, &pgconn.PgError{Code: "23505", ConstraintName: "idx_workflow_secrets_name"})
}

func (r *uniqueSecretsRepo) CreateSecret(ctx context.Context, sec *Secret, encrypted string) error {
	if r.failWith != nil {
		return r.failWith
	}
	if r.nameTaken(sec.ID, sec.Name) {
		return uniqueIndexViolation("create secret")
	}
	r.ciphertexts[sec.ID] = encrypted
	return r.memoryRepo.CreateSecret(ctx, sec, encrypted)
}

func (r *uniqueSecretsRepo) UpdateSecret(_ context.Context, id, name, encrypted string) error {
	stored, ok := r.secrets[id]
	if !ok {
		return errMemoryNotFound
	}
	if name != "" && r.nameTaken(id, name) {
		return uniqueIndexViolation("update secret")
	}
	if name != "" {
		stored.Name = name
	}
	if encrypted != "" {
		r.ciphertexts[id] = encrypted
	}
	return nil
}

func newSecretService() (*Service, *uniqueSecretsRepo) {
	repo := &uniqueSecretsRepo{memoryRepo: newMemoryRepo(), ciphertexts: map[string]string{}}
	return New(Config{Repo: repo, Crypto: stubCrypto{}, NotFound: errMemoryNotFound}), repo
}

func requireConflict(t *testing.T, err error, contains string) {
	t.Helper()
	if !apperr.IsConflict(err) || !strings.Contains(err.Error(), contains) {
		t.Fatalf("expected a conflict mentioning %q, got %v", contains, err)
	}
}

// Creating a secret under a name already in use used to replace the stored
// value and answer with an id that did not exist.
func TestCreateSecret_NeverReplacesTheSecretThatHasTheName(t *testing.T) {
	svc, repo := newSecretService()
	ctx := extendedCtx()
	first, err := svc.CreateSecret(ctx, "api_key", "first-value")
	if err != nil {
		t.Fatal(err)
	}

	second, err := svc.CreateSecret(ctx, "  api_key ", "second-value")

	requireConflict(t, err, `a secret named "api_key" already exists`)
	if second != nil || len(repo.secrets) != 1 || repo.ciphertexts[first.ID] != "enc:first-value" {
		t.Fatalf("the stored secret must be untouched: returned=%+v secrets=%d value=%q", second, len(repo.secrets), repo.ciphertexts[first.ID])
	}
	if other, err := svc.CreateSecret(ctx, "API_KEY", "other-value"); err != nil || other.Name != "API_KEY" {
		t.Fatalf("workflows read a secret by its exact name, so another case is another secret: %+v %v", other, err)
	}
}

// Renaming a secret onto the name of another one used to be an internal error.
func TestUpdateSecret_RenamingOntoATakenNameIsAConflict(t *testing.T) {
	svc, repo := newSecretService()
	ctx := extendedCtx()
	taken, err := svc.CreateSecret(ctx, "api_key", "value-a")
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := svc.CreateSecret(ctx, "webhook_key", "value-b")
	if err != nil {
		t.Fatal(err)
	}

	_, err = svc.UpdateSecret(ctx, renamed.ID, "api_key", "")

	requireConflict(t, err, `a secret named "api_key" already exists`)
	if repo.secrets[renamed.ID].Name != "webhook_key" || repo.secrets[taken.ID].Name != "api_key" {
		t.Fatalf("a refused rename changed a secret: %+v %+v", repo.secrets[renamed.ID], repo.secrets[taken.ID])
	}
	if got, err := svc.UpdateSecret(ctx, renamed.ID, "webhook_key", "value-c"); err != nil || got.Name != "webhook_key" || repo.ciphertexts[renamed.ID] != "enc:value-c" {
		t.Fatalf("a secret may keep its own name while its value changes: %+v %v", got, err)
	}
}

func TestSecretWrites_OtherStoreFailuresAreNotReportedAsNameConflicts(t *testing.T) {
	svc, repo := newSecretService()
	repo.failWith = errors.New("connection reset")
	if _, err := svc.CreateSecret(extendedCtx(), "api_key", "value"); err == nil || apperr.IsClientStatus(err) {
		t.Fatalf("a store failure must stay a server error, got %v", err)
	}
}

func TestSecretNames_AreTrimmedAndBounded(t *testing.T) {
	svc, repo := newSecretService()
	ctx := extendedCtx()
	tooLong := strings.Repeat("n", maxResourceNameLen+1)
	longest := strings.Repeat("ن", maxResourceNameLen)

	secret, err := svc.CreateSecret(ctx, " "+longest+" ", "value")
	if err != nil || secret.Name != longest {
		t.Fatalf("a name of %d characters is stored trimmed: %+v %v", maxResourceNameLen, secret, err)
	}
	oversize := map[string]func() error{
		"create secret": func() error { _, err := svc.CreateSecret(ctx, tooLong, "value"); return err },
		"rename secret": func() error { _, err := svc.UpdateSecret(ctx, secret.ID, tooLong, ""); return err },
	}
	for name, write := range oversize {
		t.Run(name, func(t *testing.T) {
			requireValidation(t, write(), "name must not exceed 120 characters")
		})
	}
	if len(repo.secrets) != 1 || repo.secrets[secret.ID].Name != longest {
		t.Fatalf("a refused write changed the secrets: %+v", repo.secrets)
	}
}

func requireValidation(t *testing.T, err error, contains string) {
	t.Helper()
	if apperr.ToCode(err) != apperr.CodeValidation {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if !strings.Contains(err.Error(), contains) {
		t.Fatalf("error %q does not mention %q", err, contains)
	}
}
