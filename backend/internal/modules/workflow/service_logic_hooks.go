package workflow

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/LinearBits/linear-erp/internal/adapters/repository/postgres"
	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/db"
)

func newLogicHooks(s *Service) logicsvc.Hooks {
	return logicHooksProvider{svc: s}.Build()
}

type logicHooksProvider struct {
	svc *Service
}

func (p logicHooksProvider) Build() logicsvc.Hooks {
	return logicsvc.Hooks{
		CatalogEntryByKey:          p.catalogEntryByKey,
		ErrNotFound:                func() error { return errNotFound },
		ValidateLogicInput:         p.svc.ValidateLogicInput,
		ValidateLogicOutput:        p.svc.ValidateLogicOutput,
		CatalogUsesGraph:           catalogUsesGraph,
		DraftBundle:                p.svc.draftLogicBundle,
		InheritedBundle:            p.svc.inheritedLogicBundle,
		Describe:                   describeRule,
		ExecuteGraph:               p.svc.executeLogicGraph,
		EnsureCompanyOverride:      p.svc.EnsureCompanyLogicOverride,
		ValidateForPublish:         p.svc.validateLogicBundleForPublish,
		ApprovalGateEnabled:        p.svc.logicApprovalGateEnabled,
		Revisions:                  p.svc.revs,
		Drafts:                     p.svc.repo,
		PrepareLogicGraphExecution: prepareLogicGraphExecution,
		EnqueueAsyncProcessRun:     p.svc.enqueueAsyncProcessRun,
		EnvForContext:              p.svc.logicGraphEnv,
		WithTx:                     p.withTx,
	}
}

func (p logicHooksProvider) catalogEntryByKey(key string) *logicsvc.CatalogEntry {
	entry := LogicCatalogOrCustomEntry(key)
	if entry == nil {
		return nil
	}
	return &logicsvc.CatalogEntry{
		Title: entry.Title, Kind: entry.Kind, Representation: entry.Representation,
		MayBeSilent: entry.StandsBeforeAChange(), Example: entry.Example, RecordOf: entry.RecordOf,
	}
}

func (p logicHooksProvider) withTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return postgres.WithTx(ctx, p.svc.repo.Pool(), func(tx pgx.Tx) error {
		return fn(db.ContextWithTx(ctx, tx))
	})
}
