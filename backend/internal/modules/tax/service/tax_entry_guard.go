package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
)

// taxEntry is the posted tax on a document. Persist and void write it
// through the repository. A generic save cannot.
type taxEntry struct {
	ID     string  `json:"id"`
	Amount float64 `json:"amount"`
	Status string  `json:"status"`
}

func newTaxEntryService(deps pluginkit.ServiceDeps) *crud.BaseService[taxEntry] {
	cfg := crud.EntityConfigFor("TaxEntry", "tax")
	cfg.NoArchivable = true
	cfg.NoVoidable = true
	cfg.NormalizeCreate = rejectTaxEntryCreate
	cfg.NormalizeUpdate = rejectTaxEntryUpdate
	cfg.BeforeDelete = rejectTaxEntryDelete
	return crud.NewBaseServiceFromDeps[taxEntry](cfg, deps)
}

func rejectTaxEntryCreate(context.Context, map[string]any) error {
	return taxEntryWriteForbidden()
}

func rejectTaxEntryUpdate(context.Context, string, map[string]any) error {
	return taxEntryWriteForbidden()
}

func rejectTaxEntryDelete(context.Context, string) error {
	return taxEntryWriteForbidden()
}

func taxEntryWriteForbidden() error {
	return apperr.Conflict("a posted tax amount is recorded by the tax service and cannot be edited")
}
