package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/LinearBits/linear-erp/internal/modules/workflow/nodes"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
)

// pinProcessRun snapshots what a new run executes: the published graph and
// the decision tables its nodes evaluate. The run keeps both for its whole
// life, so republishing the rule, or replacing the template it inherits,
// while the run is queued or waiting changes neither the steps it resumes
// into nor the tables those steps read.
//
// A rule with nothing published gives an empty snapshot; the first advance
// then fails the run and records why.
func (s *Service) pinProcessRun(ctx context.Context, logicKey string) (wftypes.ProcessRunCheckpoint, error) {
	src, err := s.ResolveSource(ctx, logicKey, true)
	if apperr.IsConflict(err) {
		return wftypes.ProcessRunCheckpoint{}, nil
	}
	if err != nil {
		return wftypes.ProcessRunCheckpoint{}, fmt.Errorf("resolve the published graph of %q: %w", logicKey, err)
	}
	pinned := wftypes.ProcessRunCheckpoint{
		Nodes:          src.Graph.Nodes,
		Edges:          src.Graph.Edges,
		WorkflowID:     src.WorkflowID,
		Tier:           src.Tier,
		RevisionID:     src.RevisionID,
		RevisionNumber: src.RevisionNumber,
	}
	if err := s.pinTables(ctx, src, &pinned); err != nil {
		return wftypes.ProcessRunCheckpoint{}, err
	}
	return pinned, nil
}

// pinTables reads the decision tables of a source that the run has to keep a
// copy of, and puts them on the run's snapshot. A table inside a revision
// needs none: the node names the revision and revisions never change. Every
// other reference (the inherited template table, a stored table named by its
// id) is resolved when it is read, so it is read once, now.
//
// A table the rule cannot give the run (it does not exist, it was never
// published, it is not a JSON document) is pinned as unavailable with that
// reason: the start is not refused, because the step that names the table may
// never be reached, and a step that does reach it fails with the reason, also
// when the table has been published in the meantime. Any other failure of the
// read fails the start.
func (s *Service) pinTables(ctx context.Context, src *Source, pinned *wftypes.ProcessRunCheckpoint) error {
	for _, node := range src.Graph.Nodes {
		ref := strings.TrimSpace(node.Metadata["tableId"])
		if node.Type != decisionTableNodeType || ref == "" || strings.HasPrefix(ref, publishedTableRef) {
			continue
		}
		if _, read := pinned.Tables[ref]; read {
			continue
		}
		if _, read := pinned.UnavailableTables[ref]; read {
			continue
		}
		jdm, unavailable, err := s.readTableToPin(ctx, ref)
		switch {
		case err != nil:
			return fmt.Errorf("load decision table %q of node %q: %w", ref, node.ID, err)
		case unavailable != "":
			if pinned.UnavailableTables == nil {
				pinned.UnavailableTables = map[string]string{}
			}
			pinned.UnavailableTables[ref] = unavailable
		default:
			if pinned.Tables == nil {
				pinned.Tables = map[string]json.RawMessage{}
			}
			pinned.Tables[ref] = jdm
		}
	}
	return nil
}

// readTableToPin reads the table a reference names at this moment.
// unavailable is why the rule cannot give the run that table ("" when it
// can), worded as a failed evaluation words it.
func (s *Service) readTableToPin(ctx context.Context, ref string) (jdm json.RawMessage, unavailable string, err error) {
	jdm, err = s.GraphTableJDM(ctx, ref)
	switch {
	case apperr.IsClientStatus(err) || errors.Is(err, s.hooks.ErrNotFound()):
		return nil, EvaluationError(err), nil
	case err != nil:
		return nil, "", err
	case !json.Valid(jdm):
		return nil, fmt.Sprintf("decision table %q is not a JSON document", ref), nil
	}
	return jdm, "", nil
}

// pinnedTableLoader serves a run the decision tables it started on, and no
// other. The tables pinned on the run come from its snapshot, as does the
// failure of a table that was unavailable then. The tables of the revision the
// run started on never change, so they are left to the loader of logic-graph
// runs. Every other reference is refused: nothing resolved it for the run when
// it started, so whatever hands it to a step, the step must not read a draft
// row, another revision or a template that was replaced since.
type pinnedTableLoader struct {
	pinned wftypes.ProcessRunCheckpoint
	next   nodes.DecisionTableLoader
}

func (l pinnedTableLoader) DecisionTableJDM(ctx context.Context, ref string) ([]byte, error) {
	ref = strings.TrimSpace(ref)
	if jdm, ok := l.pinned.Tables[ref]; ok {
		return jdm, nil
	}
	if reason, ok := l.pinned.UnavailableTables[ref]; ok {
		return nil, errors.New(reason)
	}
	if l.next == nil || !l.inRunRevision(ref) {
		return nil, fmt.Errorf("decision table %q is not available to this run", ref)
	}
	return l.next.DecisionTableJDM(ctx, ref)
}

// inRunRevision reports whether ref names a table inside the revision the run
// started on.
func (l pinnedTableLoader) inRunRevision(ref string) bool {
	return l.pinned.RevisionID != "" && strings.HasPrefix(ref, publishedTableRef+l.pinned.RevisionID+"/")
}

// withPinnedTables returns env reading decision tables through the run's
// snapshot, whatever the run pinned.
func withPinnedTables(env nodes.Env, pinned wftypes.ProcessRunCheckpoint) nodes.Env {
	env.DecisionTables = pinnedTableLoader{pinned: pinned, next: env.DecisionTables}
	return env
}
