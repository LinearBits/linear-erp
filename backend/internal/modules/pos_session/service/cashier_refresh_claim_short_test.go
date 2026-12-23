package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LinearBits/linear-erp/internal/modules/pos_session/types"
	"github.com/LinearBits/linear-erp/internal/platform/authcore/claims"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// tillPool answers every device lookup with one active till and every other
// read with zero values. It keeps no state, so concurrent requests share it.
type tillPool struct{ device deviceRowFor }

func (p tillPool) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "FROM pos_devices") {
		return p.device
	}
	return zeroScanRow{}
}

func (tillPool) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, pgx.ErrNoRows
}

func (tillPool) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (tillPool) Begin(context.Context) (pgx.Tx, error) { return nil, errors.New("no transactions") }

func (tillPool) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return nil, errors.New("no transactions")
}

// Refreshes of one token that all passed validation each came back with a
// live token: the exchanged token was revoked only after the new one was
// issued. The stub validator does not read revocations, so every refresh here
// passes validation as racing requests do.
func TestCashierRefresh_ConcurrentRefreshesLeaveOneLiveToken(t *testing.T) {
	svc, mr := newServiceOnPool(t, tillPool{device: deviceRowFor{
		id: "device-1", tenantID: testTenantID, companyID: testCompanyID, registerID: "reg-1",
	}}, nil)
	ctx := context.Background()
	withPIN(t, svc, "user-1", "1234", "cashier")
	deviceToken, err := svc.issueDeviceToken(ctx, "device-1", testTenantID, testCompanyID, svc.deviceTTL)
	if err != nil {
		t.Fatal(err)
	}
	login, err := svc.CashierLogin(ctx, types.CashierLoginRequest{DeviceToken: deviceToken, UserID: "user-1", PIN: "1234"}, "")
	if err != nil {
		t.Fatalf("cashier login: %v", err)
	}
	req := types.CashierRefreshRequest{DeviceToken: deviceToken, SessionToken: login.SessionToken}

	const racers = 8
	var (
		wg   sync.WaitGroup
		errs [racers]error
		next [racers]string
	)
	start := make(chan struct{})
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			resp, err := svc.CashierRefresh(ctx, req, "")
			errs[i] = err
			if resp != nil {
				next[i] = resp.SessionToken
			}
		}(i)
	}
	close(start)
	wg.Wait()

	var winner string
	for i, err := range errs {
		switch {
		case err == nil && winner == "":
			winner = next[i]
		case err == nil:
			t.Fatal("two refreshes of one token succeeded")
		case apperr.HTTPStatus(err) != http.StatusUnauthorized:
			t.Fatalf("losing refresh: %v, want 401", err)
		}
	}
	if winner == "" {
		t.Fatal("no refresh succeeded")
	}

	winnerClaims, err := svc.deps.JWT.ValidateToken(ctx, winner)
	if err != nil {
		t.Fatal(err)
	}
	var live []string
	for _, tokenID := range func() []string { ids, _ := mr.ZMembers("pos:device_sessions:device-1"); return ids }() {
		if !mr.Exists("jwt:revoked:" + tokenID) {
			live = append(live, tokenID)
		}
	}
	if len(live) != 1 || live[0] != winnerClaims.ID {
		t.Fatalf("live session tokens at the till = %v, want only the winner's %s", live, winnerClaims.ID)
	}
	if _, err := svc.CashierRefresh(ctx, req, ""); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("the exchanged token was refreshed again: %v", err)
	}
	if _, err := svc.CashierRefresh(ctx, types.CashierRefreshRequest{DeviceToken: deviceToken, SessionToken: winner}, ""); err != nil {
		t.Fatalf("the new token does not refresh: %v", err)
	}
}

// A store that does not answer when the exchanged token is claimed is an
// outage (503), not a spent session (401) that sends the cashier to the PIN pad.
func TestClaimCashierRefresh_StoreOutageIsUnavailable(t *testing.T) {
	svc, mr := newServiceOnPool(t, &scopeCapturingPOSPool{}, nil)
	cl := &claims.Claims{RegisteredClaims: jwt.RegisteredClaims{
		ID: "jti-1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}}
	mr.Close()
	if _, err := svc.claimCashierRefresh(context.Background(), cl, "token"); apperr.HTTPStatus(err) != http.StatusServiceUnavailable {
		t.Fatalf("claim during a Redis outage: %v, want 503", err)
	}
}

// twoTillPool answers a device lookup with the till its id names.
type twoTillPool struct{ tillPool }

func (p twoTillPool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FROM pos_devices") && len(args) > 0 {
		if id, _ := args[0].(string); id != "" {
			return deviceRowFor{id: id, tenantID: testTenantID, companyID: testCompanyID, registerID: "reg-" + id}
		}
	}
	return p.tillPool.QueryRow(ctx, sql, args...)
}

// A cashier token names the till it was issued on; another till cannot
// refresh it, and a token without a device claim is refused.
func TestCashierRefresh_RequiresIssuingDevice(t *testing.T) {
	svc, _ := newServiceOnPool(t, twoTillPool{}, nil)
	ctx := context.Background()
	withPIN(t, svc, "user-1", "1234", "cashier")
	deviceToken := func(id string) string {
		t.Helper()
		token, err := svc.issueDeviceToken(ctx, id, testTenantID, testCompanyID, svc.deviceTTL)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	till1, till2 := deviceToken("device-1"), deviceToken("device-2")
	refresh := func(device, session string) (*types.CashierRefreshResponse, error) {
		return svc.CashierRefresh(ctx, types.CashierRefreshRequest{DeviceToken: device, SessionToken: session}, "")
	}
	stub := svc.deps.JWT.(*stubJWTManager)
	sign := func(issuedOn string, issuedAt *jwt.NumericDate) string {
		t.Helper()
		token, err := svc.signSessionToken(&claims.Claims{UserID: "user-1", TenantID: testTenantID, CompanyID: testCompanyID, Role: types.RoleCashier, DeviceID: issuedOn})
		if err != nil {
			t.Fatal(err)
		}
		stub.mu.Lock()
		stub.tokens[token].IssuedAt = issuedAt
		stub.mu.Unlock()
		return token
	}
	claimOf := func(token string) string {
		t.Helper()
		cl, err := svc.deps.JWT.ValidateToken(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return cl.DeviceID
	}

	login, err := svc.CashierLogin(ctx, types.CashierLoginRequest{DeviceToken: till1, UserID: "user-1", PIN: "1234"}, "")
	if err != nil {
		t.Fatalf("cashier login: %v", err)
	}
	if got := claimOf(login.SessionToken); got != "device-1" {
		t.Fatalf("login token device claim = %q, want device-1", got)
	}
	if _, err := refresh(till2, login.SessionToken); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Fatalf("claimed token on another till: err = %v, want 401", err)
	}
	resp, err := refresh(till1, login.SessionToken)
	if err != nil {
		t.Fatalf("refresh on the issuing till: %v", err)
	}
	if got := claimOf(resp.SessionToken); got != "device-1" {
		t.Fatalf("refreshed token device claim = %q, want device-1", got)
	}

	if _, err := refresh(till1, sign("", jwt.NewNumericDate(time.Now()))); apperr.HTTPStatus(err) != http.StatusUnauthorized {
		t.Errorf("token without a device claim: err = %v, want 401", err)
	}
}
