package service

import (
	"context"

	"github.com/LinearBits/linear-erp/internal/platform/functions"
)

type importRequest struct {
	ID string `json:"id"`
}

type addImportRowsRequest struct {
	ID   string           `json:"id"`
	Rows []ImportRowInput `json:"rows"`
}

// RegisterImportFunctions registers the steps of an import. They have no
// permission of their own: an import may do what the caller may do with the
// kind of record it brings in, which each step checks, and an import belongs to
// the person who opened it.
func RegisterImportFunctions(registry *functions.Registry, imports *ImportService) {
	byID := func(name string, fn func(context.Context, string) (ImportRun, error), options ...functions.RegistryOption) {
		functions.RegisterTyped(registry, name, func(ctx context.Context, req importRequest) (ImportRun, error) {
			return fn(ctx, req.ID)
		}, append(options, functions.WithAllowAll())...)
	}
	functions.RegisterTyped(registry, "createImport", imports.Create, functions.WithAllowAll())
	functions.RegisterTyped(registry, "addImportRows", func(ctx context.Context, req addImportRowsRequest) (ImportRun, error) {
		return imports.AddRows(ctx, req.ID, req.Rows)
	}, functions.WithAllowAll())
	byID("checkImport", imports.Check)
	step := func(verb string) functions.RegistryOption {
		return functions.WithLifecycle(functions.Lifecycle{Entity: "importHistory", Verb: verb})
	}
	byID("startImport", imports.Start, step("start"))
	byID("cancelImport", imports.Cancel, step("cancel"))
	byID("undoImport", imports.Undo, step("undo"))
	byID("getImport", imports.Get, functions.WithReadOnly())
}
