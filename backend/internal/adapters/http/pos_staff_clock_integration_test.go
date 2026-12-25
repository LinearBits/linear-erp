//go:build integration

package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/LinearBits/linear-erp/internal/adapters/repository"
	typedrepo "github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	authcapabilities "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	"github.com/LinearBits/linear-erp/internal/modules/hr"
	hridentity "github.com/LinearBits/linear-erp/internal/modules/hr/identity"
	hrservice "github.com/LinearBits/linear-erp/internal/modules/hr/service"
	possessionhttp "github.com/LinearBits/linear-erp/internal/modules/pos_session/handlers/http"
	possessionservice "github.com/LinearBits/linear-erp/internal/modules/pos_session/service"
	possessiontypes "github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore"
	"github.com/LinearBits/linear-erp/internal/platform/crud"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

type movingClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *movingClock) Now(context.Context) time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *movingClock) forward(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// TestPOSStaffClockIntegration clocks staff in and out at a paired till over
// HTTP: the PIN proves them, the record names the till, a second tap records
// nothing, and wrong PINs count against the sign-in limit.
func TestPOSStaffClockIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	db := testutil.OpenIntegrationPool(t, ctx)
	tenantID, companyID, otherCompany, registerID := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, companyID, "Till clock", "Till clock")
	testutil.SeedIntegrationTenantAndCompany(ctx, t, db, tenantID, otherCompany, "Till clock", "Till clock branch")
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := db.Exec(ctx, sql, args...)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"attendance", "pos_audit_log", "pos_devices", "employees", "workspace_members", "registers", "tax_zones", "companies"} {
			_, _ = db.Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id = $1", tenantID)
		}
		_, _ = db.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	exec(`INSERT INTO registers (id, tenant_id, company_id, name) VALUES ($1, $2, $3, 'Front')`, registerID, tenantID, companyID)
	pinHash, err := bcrypt.GenerateFromPassword([]byte("1234"), bcrypt.MinCost)
	require.NoError(t, err)
	person := func(company, badge string) (userID, employeeID string) {
		t.Helper()
		userID, employeeID = uuid.NewString(), uuid.NewString()
		exec(`INSERT INTO workspace_members (id, tenant_id, email, password_hash, status) VALUES ($1, $2, $3, 'x', 'active')`, userID, tenantID, userID+"@example.test")
		exec(`INSERT INTO employees (id, tenant_id, company_id, user_id, full_name, employment_status, pos_role, pos_pin_hash, badge_id)
			VALUES ($1, $2, $3, $4, 'Till Clocker', 'active', 'cashier', $5, NULLIF($6, ''))`, employeeID, tenantID, company, userID, string(pinHash), badge)
		return userID, employeeID
	}

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	clock := &movingClock{at: time.Now().UTC().Truncate(24 * time.Hour).Add(-15 * time.Hour)}
	deps := depstest.Complete(pluginkit.ServiceDeps{
		Config: testutil.Config(), DB: db, Redis: rdb, TxMgr: typedrepo.NewTxManager(db), Clock: clock,
		CRUD: crud.NewCRUDPort(repository.NewPostgresEntityRepository(db)),
		JWT:  authcore.NewJWTManager("pos-staff-clock-integration-secret", time.Hour),
	})
	authorizer := authcapabilities.NewAuthorizationPort(nil, authcapabilities.NewAuthcorePermissionEngine())
	deps.Registry.Register(plugincaps.CapAuthorization, authorizer)
	pluginkit.RegisterCapability(deps.Registry, pluginkit.HRTillStaffCapability, hridentity.New(db))
	svc := possessionservice.NewService(deps)
	router := chi.NewRouter()
	possessionhttp.NewRoutes(svc, authorizer).MountPublic(router)
	admin := tenant.WithScope(ctx, tenant.Scope{TenantID: tenantID, CompanyID: companyID, UserID: "it-hr", Role: "company_admin"})
	bound, err := svc.BindDevice(admin, tenantID, "till-clock-admin", possessiontypes.BindDeviceRequest{RegisterID: registerID}, "")
	require.NoError(t, err)

	post := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "lb_pos_device", Value: bound.DeviceToken})
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	clockBody := func(action, who, value, pin string) string {
		return `{"action":"` + action + `","` + who + `":"` + value + `","pin":"` + pin + `"}`
	}
	shifts := func(employeeID string) (n int, inSource, inRegister, outSource, outRegister string) {
		t.Helper()
		require.NoError(t, db.QueryRow(ctx, `SELECT count(*), COALESCE(max(clock_in_source), ''), COALESCE(max(clock_in_register_id), ''),
			COALESCE(max(clock_out_source), ''), COALESCE(max(clock_out_register_id), '') FROM attendance WHERE employee_id = $1`, employeeID).
			Scan(&n, &inSource, &inRegister, &outSource, &outRegister))
		return
	}

	userID, employeeID := person(companyID, "BADGE-7")
	require.Equal(t, http.StatusForbidden, post("/pos/sessions/clock", clockBody("in", "user_id", userID, "1234")).Code, "clocking in with HR off")
	hrSvc := hrservice.NewService(deps)
	tillClock, ok := hrSvc.(plugincaps.HRTillClockPort)
	require.True(t, ok)
	pluginkit.RegisterCapability(deps.Registry, pluginkit.HRTillClockCapability, tillClock)

	unpaired := httptest.NewRecorder()
	noDevice := httptest.NewRequest(http.MethodPost, "/pos/sessions/clock", strings.NewReader(clockBody("in", "user_id", userID, "1234")))
	noDevice.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(unpaired, noDevice)
	require.Equal(t, http.StatusUnauthorized, unpaired.Code, "clocking in away from a paired till")
	require.Equal(t, http.StatusUnauthorized, post("/pos/sessions/clock", clockBody("in", "user_id", userID, "9999")).Code)
	require.NotEqual(t, http.StatusOK, post("/pos/sessions/clock", clockBody("out", "user_id", userID, "1234")).Code, "clocked out before clocking in")
	n, _, _, _, _ := shifts(employeeID)
	require.Zero(t, n)

	res := post("/pos/sessions/clock", clockBody("in", "user_id", userID, "1234"))
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	require.NotContains(t, res.Body.String(), "token", "clocking in signs nobody in")
	require.Equal(t, http.StatusConflict, post("/pos/sessions/clock", clockBody("in", "user_id", userID, "1234")).Code)
	n, inSource, inRegister, outSource, _ := shifts(employeeID)
	require.Equal(t, []any{1, "till", registerID, ""}, []any{n, inSource, inRegister, outSource})

	clock.forward(4 * time.Hour)
	res = post("/pos/sessions/clock", clockBody("out", "badge_id", "BADGE-7", "1234"))
	require.Equal(t, http.StatusOK, res.Code, res.Body.String())
	var out struct {
		Data possessiontypes.StaffClockResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(res.Body.Bytes(), &out))
	require.Equal(t, employeeID, out.Data.EmployeeID)
	require.NotNil(t, out.Data.ClockOut)
	require.Equal(t, 4*time.Hour, out.Data.ClockOut.Sub(out.Data.ClockIn))
	n, inSource, inRegister, outSource, outRegister := shifts(employeeID)
	require.Equal(t, []any{1, "till", registerID, "till", registerID}, []any{n, inSource, inRegister, outSource, outRegister})
	var audited int
	require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM pos_audit_log WHERE tenant_id = $1 AND event_type = 'staff.clock' AND actor = $2 AND register_id = $3`,
		tenantID, userID, registerID).Scan(&audited))
	require.Equal(t, 2, audited)

	// HR correcting one time marks that one only.
	var id string
	var clockedIn time.Time
	require.NoError(t, db.QueryRow(ctx, `SELECT id, clock_in FROM attendance WHERE employee_id = $1`, employeeID).Scan(&id, &clockedIn))
	_, err = hrSvc.Attendance().Update(admin, id, map[string]any{
		"clock_in": clockedIn.Format(time.RFC3339), "clock_out": clockedIn.Add(3 * time.Hour).Format(time.RFC3339),
	})
	require.NoError(t, err)
	_, inSource, inRegister, outSource, outRegister = shifts(employeeID)
	require.Equal(t, []any{"till", registerID, "manual", ""}, []any{inSource, inRegister, outSource, outRegister})
	for _, e := range (&hr.HRModule{}).Manifest().Entities {
		if e.Name == "attendance" {
			require.Subset(t, e.RestrictedFields, []string{"clock_in_source", "clock_in_register_id", "clock_out_source", "clock_out_register_id"})
		}
	}

	t.Run("two taps at once open one shift", func(t *testing.T) {
		userID, employeeID := person(companyID, "")
		codes := make(chan int, 2)
		tap := func() error {
			codes <- post("/pos/sessions/clock", clockBody("in", "user_id", userID, "1234")).Code
			return nil
		}
		testutil.RunWhileLocked(ctx, t, db, "attendance:"+employeeID, tap, tap)
		require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, []int{<-codes, <-codes})
		n, _, _, _, _ := shifts(employeeID)
		require.Equal(t, 1, n)
	})

	t.Run("staff of another company are not known at this till", func(t *testing.T) {
		userID, employeeID := person(otherCompany, "")
		require.NotEqual(t, http.StatusOK, post("/pos/sessions/clock", clockBody("in", "user_id", userID, "1234")).Code)
		n, _, _, _, _ := shifts(employeeID)
		require.Zero(t, n)
	})

	t.Run("wrong PINs count against the sign-in limit", func(t *testing.T) {
		userID, employeeID := person(companyID, "")
		for range 6 {
			require.NotEqual(t, http.StatusOK, post("/pos/sessions/clock", clockBody("in", "user_id", userID, "9999")).Code)
		}
		require.NotEqual(t, http.StatusOK, post("/pos/sessions/clock", clockBody("in", "user_id", userID, "1234")).Code, "clocked in while locked out")
		login := post("/pos/sessions/cashier-login", `{"user_id":"`+userID+`","pin":"1234"}`)
		require.NotEqual(t, http.StatusOK, login.Code, "signed in while locked out")
		require.Contains(t, login.Body.String(), "locked")
		n, _, _, _, _ := shifts(employeeID)
		require.Zero(t, n)
	})
}
