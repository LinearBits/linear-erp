package suiteschema

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestUnqualifyDropsPublicOnlyForMovableTables(t *testing.T) {
	movable := map[string]bool{"users": true, "companies": true, "journals": true}
	cases := map[string]string{
		"SELECT 1 FROM public.users u JOIN public.companies c ON true":   "SELECT 1 FROM users u JOIN companies c ON true",
		`SELECT * FROM public."journals"`:                                `SELECT * FROM "journals"`,
		"SELECT * FROM public.schema_migrations, public.users_archive":   "SELECT * FROM public.schema_migrations, public.users_archive",
		"PERFORM public.company_base_currency(NEW.company_id)":           "PERFORM public.company_base_currency(NEW.company_id)",
		"validate_tenant_parent_reference('public.users', 'created_by')": "validate_tenant_parent_reference('users', 'created_by')",
		`SELECT * FROM public."users`:                                    `SELECT * FROM public."users`,
		"nopublic.users and xpublic.users":                               "nopublic.users and xpublic.users",
	}
	for in, want := range cases {
		if got := unqualify(in, movable); got != want {
			t.Errorf("unqualify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTriggerModeRestoresNonDefaultStates(t *testing.T) {
	for enabled, want := range map[string]string{"O": "", "D": "DISABLE", "R": "ENABLE REPLICA", "A": "ENABLE ALWAYS"} {
		if got := triggerMode(enabled); got != want {
			t.Errorf("triggerMode(%q) = %q, want %q", enabled, got, want)
		}
	}
}

func TestRewriteTriggerReplacesPlainTriggersInPlace(t *testing.T) {
	movable := map[string]bool{"users": true, "code_revisions": true}
	cases := []struct {
		name, def  string
		constraint bool
		want       string
		changed    bool
	}{
		{
			name:    "plain trigger is replaced, not dropped",
			def:     "CREATE TRIGGER t BEFORE INSERT ON public.code_revisions FOR EACH ROW EXECUTE FUNCTION validate_tenant_parent_reference('public.users', 'approved_by_id')",
			want:    "CREATE OR REPLACE TRIGGER t BEFORE INSERT ON public.code_revisions FOR EACH ROW EXECUTE FUNCTION validate_tenant_parent_reference('users', 'approved_by_id')",
			changed: true,
		},
		{
			name:       "constraint trigger keeps CREATE (CREATE OR REPLACE is refused)",
			def:        "CREATE CONSTRAINT TRIGGER t AFTER INSERT ON public.code_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION f('public.users')",
			constraint: true,
			want:       "CREATE CONSTRAINT TRIGGER t AFTER INSERT ON public.code_revisions DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION f('users')",
			changed:    true,
		},
		{
			name:    "legacy EXECUTE PROCEDURE spelling",
			def:     "CREATE TRIGGER t BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE PROCEDURE f('public.users')",
			want:    "CREATE OR REPLACE TRIGGER t BEFORE UPDATE ON public.users FOR EACH ROW EXECUTE PROCEDURE f('users')",
			changed: true,
		},
		{
			name: "pinned argument is left alone",
			def:  "CREATE TRIGGER t BEFORE INSERT ON public.users FOR EACH ROW EXECUTE FUNCTION f('public.schema_migrations')",
			want: "CREATE TRIGGER t BEFORE INSERT ON public.users FOR EACH ROW EXECUTE FUNCTION f('public.schema_migrations')",
		},
	}
	for _, c := range cases {
		got, changed, err := rewriteTrigger(c.def, c.constraint, movable)
		if err != nil || got != c.want || changed != c.changed {
			t.Errorf("%s:\n got  %q %v %v\n want %q %v", c.name, got, changed, err, c.want, c.changed)
		}
	}
	if _, _, err := rewriteTrigger("CREATE OR REPLACE TRIGGER t BEFORE INSERT ON x FOR EACH ROW EXECUTE FUNCTION f('public.users')", false, movable); err == nil {
		t.Error("an unexpected definition prefix must be refused, not spliced")
	}
}

func TestLockConflictIsRetryable(t *testing.T) {
	for code, want := range map[string]bool{"55P03": true, "40P01": true, "40001": false, "42P01": false} {
		err := fmt.Errorf("suiteschema: move x: %w", &pgconn.PgError{Code: code})
		if got := lockConflict(err); got != want {
			t.Errorf("lockConflict(%s) = %v, want %v", code, got, want)
		}
	}
	if lockConflict(errors.New("plain")) {
		t.Error("a non-Postgres error is not a lock conflict")
	}
}

func TestLockTimeoutMirrorsMigrateLockTimeout(t *testing.T) {
	for raw, want := range map[string]time.Duration{"": 10 * time.Second, "250ms": 250 * time.Millisecond, "0": 0, "junk": 10 * time.Second, "-1s": 10 * time.Second} {
		t.Setenv("MIGRATE_LOCK_TIMEOUT", raw)
		if got := lockTimeout(); got != want {
			t.Errorf("MIGRATE_LOCK_TIMEOUT=%q: lockTimeout() = %v, want %v", raw, got, want)
		}
	}
}
