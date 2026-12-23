//go:build integration

package http_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	authcap "github.com/LinearBits/linear-erp/internal/modules/auth/capabilities"
	systemservice "github.com/LinearBits/linear-erp/internal/modules/system/service"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/personaldata"
)

// A person's copy holds every field of their record, so a role that hides one of
// them does not take it. A field the company added is one of them.
func TestAPersonsCopyIsNotTakenByARoleThatHidesAField(t *testing.T) {
	w := newCommsWorld(t)
	customer := "copied-" + w.tenantID
	w.exec(`INSERT INTO custom_field_definitions (tenant_id, entity_type, field_key, label, field_type) VALUES ($1::uuid, 'Customer', 'risk', 'Risk', 'text')`, w.tenantID)
	w.exec(`INSERT INTO customers (id, tenant_id, company_id, full_name, custom_fields) VALUES ($1, $2::uuid, $3, 'Mona', '{"risk":"late payer"}')`, customer, w.tenantID, w.companyID)

	config := w.deps.Config
	config.JWTSecret = "integration-privacy-copy-signing-key"
	registry := functions.NewRegistry()
	systemservice.RegisterPrivacyFunctions(registry, personaldata.New(config, w.app, w.deps.TxMgr, w.deps.CRUD),
		authcap.NewAuthorizationPort(w.deps.CRUD, authcap.NewAuthcorePermissionEngine()))
	for fields, allowed := range map[string]bool{
		`{}`:                           true,
		`{"customer":{"email":false}}`: false,
		`{"customer":{"custom_fields.risk":false}}`:     false,
		`{"employee":{"custom_fields.contract":false}}`: true,
	} {
		ctx := w.asRole(seedCustomRole(w.ctx, t, w.db, w.tenantID, fields, "privacyrequest:view", "privacyrequest:create", "privacyrequest:export", "customer:view"))
		raw, err := registry.Dispatch(ctx, "createPrivacyRequest", json.RawMessage(`{"person_kind":"customer","person_id":"`+customer+`","kind":"export"}`))
		require.NoError(t, err)
		request, ok := raw.(personaldata.Request)
		require.True(t, ok)
		_, err = registry.Dispatch(ctx, "getPrivacyCopyLink", json.RawMessage(`{"id":"`+request.ID+`"}`))
		if (err == nil) != allowed || (err != nil && !apperr.IsForbidden(err)) {
			t.Errorf("a role with %s took the copy: %v", fields, err)
		}
	}
}
