// Package service holds the tips plugin service layer: paying out the tips
// sales booked to employees.
package service

import (
	"time"

	"github.com/LinearBits/linear-erp/internal/pkg/companyday"
	"github.com/LinearBits/linear-erp/internal/platform/db"
	"github.com/LinearBits/linear-erp/internal/platform/functions"
	"github.com/LinearBits/linear-erp/internal/platform/journalpost"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// Service pays out tip entries.
type Service struct {
	store   payoutStore
	finance plugincaps.FinancePostPort
	posOps  plugincaps.POSSessionOpsPort
	txMgr   db.TxManager
	now     func() time.Time
	// companies reads the company's time zone, which dates the payout journal.
	companies companyday.CompanyReader
	// crud reads the sales the tips were left on and the employee they are paid to.
	crud  plugincaps.CRUDPort
	authz plugincaps.AuthorizationPort
}

// New constructs the tips service.
func New(deps pluginkit.ServiceDeps) *Service {
	return &Service{
		store: pgPayoutStore{},
		// While finance resolves this is finance.post, so a refused journal
		// still fails the payout. When finance is not built or is off for
		// the tenant the journal waits on the outbox and the tips are paid
		// without it; RecordPayoutJournal links it once finance posts it.
		finance:   journalpost.DeferringPost(deps.Registry, deps.Outbox),
		posOps:    pluginkit.POSSessionOpsFromRegistry(deps.Registry),
		txMgr:     deps.TxMgr,
		now:       time.Now,
		companies: deps.CRUD,
		crud:      deps.CRUD,
		authz:     pluginkit.AuthorizationFromRegistry(deps.Registry),
	}
}

// RegisterFunctions wires the tips functions into the platform function
// registry. A payout is about the employee it pays.
func RegisterFunctions(registry *functions.Registry, svc *Service) {
	functions.RegisterTyped(registry, "payoutTips", svc.PayoutTips,
		functions.WithPermission("tipentry", plugincaps.ActionEdit), functions.WithRecord("Employee", "employee_id"))
}
