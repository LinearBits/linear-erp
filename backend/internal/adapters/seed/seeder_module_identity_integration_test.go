//go:build integration

package seed_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/adapters/seed"
	_ "github.com/LinearBits/linear-erp/internal/modules/allimports"
	"github.com/LinearBits/linear-erp/internal/platform/app"
	"github.com/LinearBits/linear-erp/internal/testutil"
)

// seedFileHRModuleID is the HR module's id in db/seed/data/*/modules.json. A
// database bootstrapped before its first seed gives the module another one.
const seedFileHRModuleID = "5b11b03a-1474-5b90-ba05-f1e926593ff4"

func TestSeeder_BootstrapPreservesModuleIdentities(t *testing.T) {
	t.Setenv("SEED_DEV_USER_PASSWORD", "LocalTestPassword123!")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	_, _, err := app.BootstrapPluginHostForTest(db)
	require.NoError(t, err)

	rows, err := db.Query(ctx, `SELECT id, code FROM modules WHERE deleted_at IS NULL AND code IS NOT NULL AND code <> ''`)
	require.NoError(t, err)
	identities := make(map[string]string)
	for rows.Next() {
		var id, code string
		require.NoError(t, rows.Scan(&id, &code))
		identities[code] = id
	}
	require.NoError(t, rows.Err())
	rows.Close()
	require.NotEmpty(t, identities["hr"])

	tenantID, seededTenantID := uuid.NewString(), uuid.NewString()
	referenceID, seededID := "module-identity-reference-"+tenantID, "module-identity-seeded-"+seededTenantID
	_, err = db.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, 'Module identity regression'), ($2, 'Module identity bundle')`, tenantID, seededTenantID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM tenant_modules WHERE id IN ($1, $2)`, referenceID, seededID)
		_, _ = db.Exec(context.Background(), `DELETE FROM tenants WHERE id IN ($1, $2)`, tenantID, seededTenantID)
	})
	// The public seed data enables no modules for any tenant, so a bundle of the
	// test's own stands in for the private development one.
	bundle := t.TempDir()
	t.Setenv("SEED_PRIVATE_DATA_DIR", bundle)
	require.NoError(t, os.MkdirAll(filepath.Join(bundle, "tenants", "identity", "tenant"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bundle, "tenants", "identity", "tenant", "tenant_modules.json"),
		fmt.Appendf(nil, `[{"id":%q,"tenant_id":%q,"module_id":%q,"module_code":"hr"}]`, seededID, seededTenantID, seedFileHRModuleID), 0o644))
	_, err = db.Exec(ctx, `INSERT INTO tenant_modules (id, tenant_id, module_id, module_code) VALUES ($1, $2, $3, 'hr')`, referenceID, tenantID, identities["hr"])
	require.NoError(t, err)

	for range 2 {
		require.NoError(t, seed.NewSeeder(db, "development").Run(ctx))
		for code, beforeID := range identities {
			var afterID string
			require.NoError(t, db.QueryRow(ctx, `SELECT id FROM modules WHERE code = $1 AND deleted_at IS NULL`, code).Scan(&afterID))
			require.Equal(t, beforeID, afterID, code)
		}
		for _, id := range []string{referenceID, seededID} {
			var moduleID string
			require.NoError(t, db.QueryRow(ctx, `SELECT module_id FROM tenant_modules WHERE id = $1`, id).Scan(&moduleID))
			require.Equal(t, identities["hr"], moduleID, id)
		}
	}
}
