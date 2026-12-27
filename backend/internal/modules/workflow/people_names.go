package workflow

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	workflowrepo "github.com/LinearBits/linear-erp/internal/modules/workflow/repository"
	"github.com/LinearBits/linear-erp/internal/pkg/conv"
	"github.com/LinearBits/linear-erp/internal/platform/coderevision"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
)

// people finds what the accounts of a company are called.
type people struct{ crud plugincaps.CRUDPort }

// names returns the names of accounts by their id. An account that cannot be
// read is left out: a list without a name is still worth showing.
func (p people) names(ctx context.Context, userIDs map[string]bool) map[string]string {
	ids := make([]any, 0, len(userIDs))
	for id := range userIDs {
		if uuid.Validate(id) == nil {
			ids = append(ids, id)
		}
	}
	if p.crud == nil || len(ids) == 0 {
		return nil
	}
	users, err := p.crud.ListData(ctx, "User", map[string]any{"id": map[string]any{"$in": ids}, "__skip_total": true}, int32(len(ids)), 0)
	if err != nil {
		logging.InfraEvent(ctx, slog.LevelWarn, "workflow.people_names_failed",
			logging.ErrorAttr(err),
			slog.String(logging.FieldFailureLocation, "workflow.people.names"),
			slog.String(logging.FieldFailureStep, "list_users"),
		)
		return nil
	}
	named := make(map[string]string, len(users))
	for _, user := range users {
		named[conv.AsString(user["id"])] = accountName(user)
	}
	return named
}

// accountName is what people call an account: the full name, else the e-mail
// address.
func accountName(user map[string]any) string {
	for _, key := range []string{"full_name", "name", "email"} {
		if value := strings.TrimSpace(conv.AsString(user[key])); value != "" {
			return value
		}
	}
	return ""
}

// nameRevisions says who sent, approved and sent back each change.
func (s *Service) nameRevisions(ctx context.Context, revisions []coderevision.Revision) []coderevision.Revision {
	ids := map[string]bool{}
	for _, rev := range revisions {
		ids[rev.SubmittedByID], ids[rev.ApprovedByID], ids[rev.RejectedByID] = true, true, true
	}
	names := s.people.names(ctx, ids)
	for i := range revisions {
		rev := &revisions[i]
		rev.SubmittedByName, rev.ApprovedByName, rev.RejectedByName = names[rev.SubmittedByID], names[rev.ApprovedByID], names[rev.RejectedByID]
	}
	return revisions
}

// nameAskers says what people call whoever asked for each decision. A workflow
// the caller may not open keeps its name to itself.
func (s *Service) nameAskers(ctx context.Context, runs []workflowrepo.LogicExecution) []workflowrepo.LogicExecution {
	ids, workflows := map[string]bool{}, map[string]string{}
	for _, run := range runs {
		if run.AskedBy == nil {
			continue
		}
		ids[run.AskedBy.UserID] = true
		if _, seen := workflows[run.AskedBy.WorkflowID]; seen || run.AskedBy.WorkflowID == "" {
			continue
		}
		workflows[run.AskedBy.WorkflowID] = ""
		if wf, err := s.repo.GetWorkflow(ctx, run.AskedBy.WorkflowID); err == nil && wf != nil {
			workflows[wf.ID] = wf.Name
		}
	}
	names := s.people.names(ctx, ids)
	for i := range runs {
		if asked := runs[i].AskedBy; asked != nil {
			asked.Name, asked.WorkflowName = names[asked.UserID], workflows[asked.WorkflowID]
		}
	}
	return runs
}
