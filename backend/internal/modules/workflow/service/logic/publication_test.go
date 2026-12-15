package logic

import (
	"context"
	"errors"
	"testing"

	workflowbundle "github.com/LinearBits/linear-erp/internal/modules/workflow/logic/bundle"
	wftypes "github.com/LinearBits/linear-erp/internal/modules/workflow/types"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
)

// A company that deletes its draft rows after a publish edits the inherited
// template again, but production still runs its revision. The bundle must say so.
func TestEditorBundle_ReportsTheLiveRevisionWhenTheDraftRowsAreGone(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	ctx := authorCtx()
	if err := fake.DeleteDecisionTable(ctx, table.ID); err != nil {
		t.Fatal(err)
	}

	live := production(t, s, ctx, creditCheck)
	wantReason(t, "production after the draft rows were deleted", live, "v1")
	if live.Trace["source"] != wftypes.TemplateScopeCompany {
		t.Fatalf("production must still run the company revision, got source %v", live.Trace["source"])
	}

	bundle, err := s.EditorBundle(ctx, creditCheck)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Provenance.Source != wftypes.TemplateScopePlatform {
		t.Fatalf("the editor content is the inherited template, got source %q", bundle.Provenance.Source)
	}
	if bundle.PublishedRevisionID != live.Trace["revision_id"] || !bundle.HasUnpublishedChanges || bundle.Status != "draft" {
		t.Fatalf("the bundle must name the live revision and report it differs, got published=%q changes=%v status=%q",
			bundle.PublishedRevisionID, bundle.HasUnpublishedChanges, bundle.Status)
	}
	if bundle.DraftChanges == nil || len(bundle.DraftChanges.Tables) != 1 ||
		bundle.DraftChanges.Tables[0].ID != table.ID || bundle.DraftChanges.Tables[0].Change != workflowbundle.TableRemoved {
		t.Fatalf("the published table must be listed as removed from the editor content, got %+v", bundle.DraftChanges)
	}
}

func TestEditorBundle_NamesTheRevisionAwaitingApproval(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	fake.gate = true
	ctx := authorCtx()

	before, err := s.EditorBundle(ctx, creditCheck)
	if err != nil || before.PendingRevisionID != "" {
		t.Fatalf("nothing is pending after a direct publish, got %q (err=%v)", before.PendingRevisionID, err)
	}

	fake.editDraftTable(ctx, creditCheck, table.ID, creditTable(t, "v2"))
	submitted, err := s.Publish(ctx, creditCheck, "v2")
	if err != nil {
		t.Fatal(err)
	}
	if submitted.Bundle.PendingRevisionID != submitted.Revision.ID || submitted.Bundle.PublishedRevisionID == submitted.Revision.ID {
		t.Fatalf("the bundle must name the pending revision beside the live one, got pending=%q published=%q revision=%q",
			submitted.Bundle.PendingRevisionID, submitted.Bundle.PublishedRevisionID, submitted.Revision.ID)
	}

	if _, err := s.Reject(reviewerCtx(), creditCheck, submitted.Revision.ID, "not yet"); err != nil {
		t.Fatal(err)
	}
	after, err := s.EditorBundle(ctx, creditCheck)
	if err != nil || after.PendingRevisionID != "" {
		t.Fatalf("a rejected revision is no longer pending, got %q (err=%v)", after.PendingRevisionID, err)
	}
}

// draftedKeys lists the rules a company has draft rows for, as the catalog
// reads them in bulk.
func (f *ruleFake) draftedKeys(ctx context.Context, logicKeys ...string) []string {
	var drafted []string
	for _, logicKey := range logicKeys {
		if rule := f.rule(ctx, logicKey); rule.graph != nil || len(rule.tables) > 0 {
			drafted = append(drafted, logicKey)
		}
	}
	return drafted
}

func TestCompanyRuleStates_AgreeWithTheEditorBundle(t *testing.T) {
	tests := []struct {
		name string
		// arrange brings the credit rule into the state under test.
		arrange func(t *testing.T, fake *ruleFake, s *Service)
		// want is nil when the company does not override the rule.
		want *RuleState
	}{
		{
			name:    "no override is not listed",
			arrange: func(*testing.T, *ruleFake, *Service) {},
		},
		{
			name: "a draft that was never published",
			arrange: func(t *testing.T, fake *ruleFake, _ *Service) {
				fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))
			},
			want: &RuleState{Status: "draft", HasUnpublishedChanges: true},
		},
		{
			name: "a published draft that was not touched since",
			arrange: func(t *testing.T, fake *ruleFake, s *Service) {
				fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))
				mustPublish(t, s, authorCtx(), creditCheck)
			},
			want: &RuleState{Published: true, Status: "published"},
		},
		{
			name: "a revision approved after the author kept editing",
			arrange: func(t *testing.T, fake *ruleFake, s *Service) {
				table := fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))
				mustPublish(t, s, authorCtx(), creditCheck)
				fake.gate = true
				fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v2"))
				submitted := mustPublish(t, s, authorCtx(), creditCheck)
				fake.editDraftTable(authorCtx(), creditCheck, table.ID, creditTable(t, "v3 draft"))
				if _, err := s.Approve(reviewerCtx(), creditCheck, submitted.Revision.ID); err != nil {
					t.Fatalf("approve: %v", err)
				}
			},
			want: &RuleState{Published: true, Status: "draft", HasUnpublishedChanges: true},
		},
		{
			name: "a published rule whose draft rows were deleted",
			arrange: func(t *testing.T, fake *ruleFake, s *Service) {
				table := fake.addDraftTable(authorCtx(), creditCheck, "Credit", creditTable(t, "v1"))
				mustPublish(t, s, authorCtx(), creditCheck)
				if err := fake.DeleteDecisionTable(authorCtx(), table.ID); err != nil {
					t.Fatal(err)
				}
			},
			want: &RuleState{Published: true, Status: "draft", HasUnpublishedChanges: true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newRuleFake(t)
			fake.setTemplate(creditCheck)
			s := fake.service()
			ctx := authorCtx()
			tt.arrange(t, fake, s)

			states, err := s.CompanyRuleStates(ctx, fake.draftedKeys(ctx, creditCheck))
			if err != nil {
				t.Fatal(err)
			}
			got, listed := states[creditCheck]
			if tt.want == nil {
				if listed {
					t.Fatalf("a rule the company does not override must not be listed, got %+v", got)
				}
				return
			}
			if !listed || got != *tt.want {
				t.Fatalf("state = %+v (listed=%v), want %+v", got, listed, *tt.want)
			}
			bundle, err := s.EditorBundle(ctx, creditCheck)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != bundle.Status || got.HasUnpublishedChanges != bundle.HasUnpublishedChanges ||
				got.Published != (bundle.PublishedRevisionID != "") {
				t.Fatalf("the catalog state %+v disagrees with the editor bundle (status=%q changes=%v published=%q)",
					got, bundle.Status, bundle.HasUnpublishedChanges, bundle.PublishedRevisionID)
			}
		})
	}
}

// A live revision of a rule that has neither draft rows nor a stored template
// still counts: production runs it.
func TestCompanyRuleStates_LiveRevisionWithoutAnythingToEdit(t *testing.T) {
	fake, s, table := publishedCreditRule(t)
	ctx := authorCtx()
	if err := fake.DeleteDecisionTable(ctx, table.ID); err != nil {
		t.Fatal(err)
	}
	delete(fake.templates, creditCheck)

	states, err := s.CompanyRuleStates(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := RuleState{Published: true, Status: "draft", HasUnpublishedChanges: true}
	if states[creditCheck] != want {
		t.Fatalf("state = %+v, want %+v", states[creditCheck], want)
	}
}

func mustPublish(t *testing.T, s *Service, ctx context.Context, logicKey string) *PublishResult {
	t.Helper()
	result, err := s.Publish(ctx, logicKey, "")
	if err != nil {
		t.Fatalf("publish %s: %v", logicKey, err)
	}
	return result
}

// The publish is committed before the response bundle is read. A failed read
// is reported, but the published revision must not be "withdrawn".
func TestPublish_ABundleReadFailureAfterThePublishLeavesItPublished(t *testing.T) {
	fake := newRuleFake(t)
	fake.setTemplate(creditCheck)
	s := fake.service()
	ctx := authorCtx()
	fake.addDraftTable(ctx, creditCheck, "Credit", creditTable(t, "v1"))

	readErr := errors.New("connection reset")
	reads := 0
	draftBundle := s.hooks.DraftBundle
	s.hooks.DraftBundle = func(ctx context.Context, logicKey string) (*workflowbundle.Bundle, error) {
		// The first read is the submit's; the second builds the response.
		if reads++; reads == 2 {
			return nil, readErr
		}
		return draftBundle(ctx, logicKey)
	}

	if _, err := s.Publish(ctx, creditCheck, "v1"); !errors.Is(err, readErr) {
		t.Fatalf("the failed bundle read must be reported, got %v", err)
	}
	if fake.withdrawals != 0 {
		t.Fatalf("a published revision must not be withdrawn, got %d attempts", fake.withdrawals)
	}
	wantReason(t, "production", production(t, s, ctx, creditCheck), "v1")
	for _, rev := range fake.revisions {
		if rev.Status != coderevision.StatusPublished {
			t.Fatalf("revision %s must stay published, got %q", rev.ID, rev.Status)
		}
	}
}

// A platform operator may act on the revisions of any company. Whatever
// company they have selected, the action happens in the revision's company.
func TestRevisionActions_APlatformOperatorActsInTheRevisionsCompany(t *testing.T) {
	owner := userCtx(otherCompany, "author")
	operator := platformAdminCtx(fakeCompany)

	arrange := func(t *testing.T) (*ruleFake, *Service, string, string) {
		t.Helper()
		fake := newRuleFake(t)
		fake.setTemplate(creditCheck)
		s := fake.service()
		table := fake.addDraftTable(owner, creditCheck, "Credit", creditTable(t, "v1"))
		v1 := mustPublish(t, s, owner, creditCheck)
		return fake, s, table.ID, v1.Revision.ID
	}
	selectedCompanyUntouched := func(t *testing.T, fake *ruleFake, s *Service) {
		t.Helper()
		if drafted := fake.draftedKeys(operator, creditCheck); len(drafted) != 0 {
			t.Fatal("the operator's selected company must not receive another company's rule")
		}
		bundle, err := s.EditorBundle(operator, creditCheck)
		if err != nil {
			t.Fatal(err)
		}
		if bundle.PublishedRevisionID != "" || bundle.Provenance.Source != wftypes.TemplateScopePlatform {
			t.Fatalf("the selected company still inherits the template, got source=%q published=%q",
				bundle.Provenance.Source, bundle.PublishedRevisionID)
		}
	}

	t.Run("restore draft", func(t *testing.T) {
		fake, s, tableID, v1 := arrange(t)
		fake.editDraftTable(owner, creditCheck, tableID, creditTable(t, "v2 draft"))

		bundle, err := s.RestoreDraft(operator, creditCheck, v1)
		if err != nil {
			t.Fatalf("restore: %v", err)
		}
		if bundle.PublishedRevisionID != v1 || bundle.HasUnpublishedChanges {
			t.Fatalf("the returned bundle is the revision's company's, restored to v1, got published=%q changes=%v",
				bundle.PublishedRevisionID, bundle.HasUnpublishedChanges)
		}
		wantReason(t, "the owning company's draft", simulate(t, s, owner, creditCheck), "v1")
		selectedCompanyUntouched(t, fake, s)
	})

	t.Run("approve", func(t *testing.T) {
		fake, s, tableID, _ := arrange(t)
		fake.gate = true
		fake.editDraftTable(owner, creditCheck, tableID, creditTable(t, "v2"))
		submitted := mustPublish(t, s, owner, creditCheck)

		approved, err := s.Approve(operator, creditCheck, submitted.Revision.ID)
		if err != nil {
			t.Fatalf("approve: %v", err)
		}
		if approved.Bundle.PublishedRevisionID != submitted.Revision.ID {
			t.Fatalf("the returned bundle is the revision's company's, got published=%q", approved.Bundle.PublishedRevisionID)
		}
		wantReason(t, "the owning company's production", production(t, s, owner, creditCheck), "v2")
		selectedCompanyUntouched(t, fake, s)
	})

	t.Run("request live restore", func(t *testing.T) {
		fake, s, _, v1 := arrange(t)

		requested, err := s.RequestLiveRestore(operator, creditCheck, v1, "back to v1")
		if err != nil {
			t.Fatalf("request live restore: %v", err)
		}
		if requested.CompanyID != otherCompany {
			t.Fatalf("the restore request belongs to the revision's company, got %q", requested.CompanyID)
		}
		selectedCompanyUntouched(t, fake, s)
	})
}
