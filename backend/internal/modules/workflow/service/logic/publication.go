package logic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

const (
	bundleStatusDraft     = "draft"
	bundleStatusPublished = "published"
)

// EditorBundle returns what the editor works on for a logic key, the company
// draft or the inherited template, with its publication state.
func (s *Service) EditorBundle(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
	bundle, err := s.hooks.DraftBundle(ctx, logicKey)
	draftMissing := err != nil && errors.Is(err, s.hooks.ErrNotFound())
	if err != nil && !draftMissing {
		return nil, err
	}
	ref, live, refErr := s.hooks.Revisions.PublishedRef(ctx, coderevision.ResourceLogic, logicKey)
	if refErr != nil {
		return nil, refErr
	}
	if draftMissing {
		if !live {
			return nil, err
		}
		entry := s.hooks.CatalogEntryByKey(logicKey)
		title := logicKey
		rep := "table"
		if entry != nil {
			if entry.Title != "" {
				title = entry.Title
			}
			if entry.Representation != "" {
				rep = entry.Representation
			}
		}
		bundle = &workflowbundle.Bundle{
			Key:            logicKey,
			Title:          title,
			Representation: rep,
			Source:         wftypes.LogicSourceCompany,
			Provenance:     wftypes.TemplateProvenance{Source: wftypes.TemplateScopeCompany, Customized: true},
		}
	}
	if err := s.describePublication(ctx, bundle, ref, live); err != nil {
		return nil, err
	}
	bundle.PendingRevisionID, err = s.hooks.Revisions.PendingRevisionID(ctx, coderevision.ResourceLogic, logicKey)
	if err != nil {
		return nil, err
	}
	if s.hooks.Describe != nil {
		s.hooks.Describe(ctx, bundle)
	}
	return bundle, nil
}

// describePublication fills the publication fields of a bundle: the company
// revision production executes (ref, when live) and whether, and where, the
// bundle differs from it.
//
// The live revision counts whatever the bundle is. A company that deleted its
// draft rows after a publish edits the inherited template again, but
// production still runs its revision: the bundle then names that revision and
// lists what the revision has and the editor no longer shows. An inherited
// bundle with no company revision is left as resolved.
func (s *Service) describePublication(ctx context.Context, bundle *workflowbundle.Bundle, ref coderevision.PublishedRef, live bool) error {
	if !live {
		if bundle.Provenance.Source == wftypes.TemplateScopeCompany {
			bundle.Status = bundleStatusDraft
			bundle.HasUnpublishedChanges = true
		}
		return nil
	}
	snap, err := s.snapshot(ctx, ref.ID)
	if err != nil {
		return err
	}
	changes, err := diffContent(workflowbundle.Snapshot(bundle), snap.content)
	if err != nil {
		return err
	}
	bundle.PublishedRevisionID = ref.ID
	bundle.DraftChanges = changes
	bundle.HasUnpublishedChanges = changes != nil
	bundle.Status = bundleStatusDraft
	if changes == nil {
		bundle.Status = bundleStatusPublished
	}
	return nil
}

// RuleState is the publication state of a rule the company overrides, as the
// logic catalog lists it.
type RuleState struct {
	// Published reports a live company revision.
	Published bool
	// Status and HasUnpublishedChanges are the fields of the same name on the
	// rule's editor bundle.
	Status                string
	HasUnpublishedChanges bool
}

// CompanyRuleStates returns the publication state of every rule the company
// overrides: the rules it has draft rows for (drafted) and the rules it has a
// live revision for. Each state comes from describePublication, like the
// editor bundle's, so the catalog and the editor cannot disagree.
func (s *Service) CompanyRuleStates(ctx context.Context, drafted []string) (map[string]RuleState, error) {
	refs, err := s.hooks.Revisions.ListPublishedRefs(ctx, coderevision.ResourceLogic)
	if err != nil {
		return nil, err
	}
	states := make(map[string]RuleState, len(drafted)+len(refs))
	for _, logicKey := range drafted {
		if _, live := refs[logicKey]; live {
			continue
		}
		// With no revision to compare against, the state does not depend on
		// the draft's content.
		draft := &workflowbundle.Bundle{Key: logicKey, Provenance: wftypes.TemplateProvenance{Source: wftypes.TemplateScopeCompany}}
		if err := s.describePublication(ctx, draft, coderevision.PublishedRef{}, false); err != nil {
			return nil, err
		}
		states[logicKey] = ruleStateOf(draft)
	}
	for logicKey, ref := range refs {
		if s.hooks.CatalogEntryByKey(logicKey) == nil {
			continue
		}
		bundle, err := s.hooks.DraftBundle(ctx, logicKey)
		switch {
		case errors.Is(err, s.hooks.ErrNotFound()):
			// No draft rows and no stored template: the editor has nothing,
			// production has the revision.
			bundle = &workflowbundle.Bundle{Key: logicKey}
		case err != nil:
			return nil, err
		}
		if err := s.describePublication(ctx, bundle, ref, true); err != nil {
			return nil, err
		}
		states[logicKey] = ruleStateOf(bundle)
	}
	return states, nil
}

// PublishedTableIDs returns a map from decision table ID to its live published
// revision ID for every table included in an active published company logic
// revision. Snapshots are served from the service's immutable LRU cache.
func (s *Service) PublishedTableIDs(ctx context.Context) (map[string]string, error) {
	refs, err := s.hooks.Revisions.ListPublishedRefs(ctx, coderevision.ResourceLogic)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(refs))
	for _, ref := range refs {
		snap, err := s.snapshot(ctx, ref.ID)
		if err != nil {
			return nil, err
		}
		for _, table := range snap.content.Tables {
			if table.ID != "" {
				out[table.ID] = ref.ID
			}
		}
	}
	return out, nil
}

func ruleStateOf(bundle *workflowbundle.Bundle) RuleState {
	return RuleState{
		Published:             bundle.PublishedRevisionID != "",
		Status:                bundle.Status,
		HasUnpublishedChanges: bundle.HasUnpublishedChanges,
	}
}

// diffContent returns what differs between a draft and a published revision,
// or nil when they are the same. Tags do not count: they say on which records a
// rule is listed, which follows the draft at once, and a rule nobody linked has
// the links of the catalog, which change with the ERP.
func diffContent(draft, published workflowbundle.RevisionContent) (*workflowbundle.DraftChanges, error) {
	draft.Graph.Tags, published.Graph.Tags = nil, nil
	graphChanged, err := differs(draft.Graph, published.Graph)
	if err != nil {
		return nil, err
	}
	changes := &workflowbundle.DraftChanges{Graph: graphChanged, Tables: []workflowbundle.TableChange{}}

	publishedByID := make(map[string]workflowbundle.RevisionTable, len(published.Tables))
	for _, table := range published.Tables {
		publishedByID[table.ID] = table
	}
	for _, table := range draft.Tables {
		live, exists := publishedByID[table.ID]
		delete(publishedByID, table.ID)
		if !exists {
			changes.Tables = append(changes.Tables, workflowbundle.TableChange{ID: table.ID, Name: table.Name, Change: workflowbundle.TableAdded})
			continue
		}
		modified, err := differs(table, live)
		if err != nil {
			return nil, err
		}
		if modified {
			changes.Tables = append(changes.Tables, workflowbundle.TableChange{ID: table.ID, Name: table.Name, Change: workflowbundle.TableModified})
		}
	}
	for _, table := range published.Tables {
		if _, removed := publishedByID[table.ID]; removed {
			changes.Tables = append(changes.Tables, workflowbundle.TableChange{ID: table.ID, Name: table.Name, Change: workflowbundle.TableRemoved})
		}
	}

	if !changes.Graph && len(changes.Tables) == 0 {
		return nil, nil
	}
	return changes, nil
}

// differs compares two values by their canonical JSON, so key order, number
// formatting and empty-versus-absent collections do not count as a change.
func differs(a, b any) (bool, error) {
	left, err := canonicalJSON(a)
	if err != nil {
		return false, err
	}
	right, err := canonicalJSON(b)
	if err != nil {
		return false, err
	}
	return !bytes.Equal(left, right), nil
}

func canonicalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("encode for comparison: %w", err)
	}
	var decoded any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode for comparison: %w", err)
	}
	return json.Marshal(pruneEmpty(decoded))
}

// pruneEmpty drops null values and empty collections from objects.
func pruneEmpty(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for key, item := range value {
			pruned := pruneEmpty(item)
			if isEmptyJSON(pruned) {
				delete(value, key)
				continue
			}
			value[key] = pruned
		}
		return value
	case []any:
		for i, item := range value {
			value[i] = pruneEmpty(item)
		}
		return value
	default:
		return v
	}
}

func isEmptyJSON(v any) bool {
	switch value := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(value) == 0
	case []any:
		return len(value) == 0
	default:
		return false
	}
}
