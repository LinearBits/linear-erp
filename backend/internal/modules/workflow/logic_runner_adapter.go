package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	logicsvc "github.com/LinearBits/linear-erp/internal/modules/workflow/service/logic"
	"github.com/LinearBits/linear-erp/internal/platform/features"
	plogic "github.com/LinearBits/linear-erp/internal/platform/logic"
	"github.com/LinearBits/linear-erp/internal/platform/logicengine/runner"
	"github.com/LinearBits/linear-erp/internal/platform/logicinvoke"
)

// logicRunnerAdapter serves other modules through platform/logicengine/runner.
// It always evaluates what is published.
type logicRunnerAdapter struct {
	svc *Service
}

func (a *logicRunnerAdapter) Execute(ctx context.Context, logicKey string, input map[string]any, tableID string) (*runner.Result, error) {
	res, err := a.svc.ExecuteLogic(ctx, logicKey, ExecuteLogicRequest{
		Input:            input,
		TableID:          tableID,
		RequirePublished: true,
	})
	if err != nil {
		return nil, err
	}
	return &runner.Result{
		Output:       res.Output,
		Trace:        res.Trace,
		FallbackUsed: res.FallbackUsed,
		Error:        res.Error,
	}, nil
}

func (a *logicRunnerAdapter) HasTables(ctx context.Context, logicKey string) (bool, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil {
		return false, nil
	}
	return a.svc.hasLogicTables(ctx, logicKey)
}

func (a *logicRunnerAdapter) IsPublished(ctx context.Context, logicKey string) (bool, error) {
	if LogicCatalogOrCustomEntry(logicKey) == nil {
		return false, nil
	}
	return a.svc.isLogicPublished(ctx, logicKey)
}

func registerLogicRunner(svc *Service) {
	adapter := &logicRunnerAdapter{svc: svc}
	runner.Register(adapter)
	features.RegisterOwnRule(func(ctx context.Context, logicKey string) (bool, error) {
		written, err := adapter.writtenSource(ctx, logicKey)
		return written != nil, err
	})
}

// ownSource is the live rule under logicKey when the company or the workspace
// wrote it, and nil when it did not or when the rule is switched off.
func (a *logicRunnerAdapter) ownSource(ctx context.Context, logicKey string) (*logicsvc.Source, error) {
	if !features.LogicKeyEnabled(ctx, logicKey) {
		return nil, nil
	}
	return a.writtenSource(ctx, logicKey)
}

func (a *logicRunnerAdapter) writtenSource(ctx context.Context, logicKey string) (*logicsvc.Source, error) {
	live, err := a.svc.logic.ResolveSource(ctx, logicKey, true)
	if errors.Is(err, logicsvc.ErrNotPublished) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !logicinvoke.Source(live.Tier).Own() {
		return nil, nil
	}
	return live, nil
}

// Own reports whether the company or the workspace wrote the rule that runs.
func (a *logicRunnerAdapter) Own(ctx context.Context, logicKey string) (bool, error) {
	live, err := a.ownSource(ctx, logicKey)
	return live != nil, err
}

// OwnTexts lists the texts of a rule the company or the workspace wrote.
func (a *logicRunnerAdapter) OwnTexts(ctx context.Context, logicKey string) ([]string, error) {
	live, err := a.ownSource(ctx, logicKey)
	if live == nil {
		return nil, err
	}
	return textsOf(live)
}

// Title is the rule's name in the catalogue.
func (a *logicRunnerAdapter) Title(logicKey string) string {
	entry := LogicCatalogOrCustomEntry(logicKey)
	if entry == nil {
		return ""
	}
	return entry.Title
}

// textsOf are the texts written out in a rule's tables and in the settings of
// its steps.
func textsOf(live *logicsvc.Source) ([]string, error) {
	var out []string
	for _, table := range live.Tables {
		texts, err := plogic.DocumentTexts(table.Content)
		if err != nil {
			return nil, fmt.Errorf("read the table %q: %w", table.Name, err)
		}
		out = append(out, texts...)
	}
	var walk func(value any)
	walk = func(value any) {
		switch v := value.(type) {
		case string:
			out = append(out, v)
			out = append(out, plogic.TextsIn(v)...)
		case map[string]any:
			for _, inside := range v {
				walk(inside)
			}
		case []any:
			for _, inside := range v {
				walk(inside)
			}
		}
	}
	encoded, err := json.Marshal(live.Graph)
	if err != nil {
		return nil, fmt.Errorf("read the steps of the rule: %w", err)
	}
	var graph any
	if err := json.Unmarshal(encoded, &graph); err != nil {
		return nil, fmt.Errorf("read the steps of the rule: %w", err)
	}
	walk(graph)
	return out, nil
}
