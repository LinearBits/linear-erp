//go:build integration

package erp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/LinearBits/linear-erp/internal/domain/events"
)

// Members of LinearBits join a company here, never through the ERP's own page:
// its workflows hear of them the same way.
func TestAcceptInvitationTellsTheCompanysWorkflows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	rt, pool := openIntegrationRuntime(ctx, t)
	tenantID, companyID := newWorkspace(ctx, t, pool, "Willow Works")
	email := uniqueEmail("joins")
	invitation := seedInvitation(ctx, t, pool, email, tenantID, companyID, "cashier", time.Now().Add(time.Hour))
	joined, err := rt.AcceptInvitationForEmail(ctx, AcceptInvitationRequest{Email: email, InvitationID: invitation})
	require.NoError(t, err)

	var status, who, company string
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT payload_json->>'status', payload_json->>'user_id', company_id::text FROM event_outbox
		 WHERE tenant_id = $1 AND entity_id = $2 AND payload_json ? $3`,
		tenantID, invitation, events.PayloadRecordChange).Scan(&status, &who, &company), "the acceptance is told to nobody")
	require.Equal(t, []string{"accepted", joined.ERPUserID, companyID}, []string{status, who, company})
}
