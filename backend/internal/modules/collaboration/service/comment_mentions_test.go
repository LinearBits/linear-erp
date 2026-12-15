package service

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/LinearBits/linear-erp/internal/platform/crud"
	apperr "github.com/LinearBits/linear-erp/internal/platform/errors"
	"github.com/LinearBits/linear-erp/internal/platform/plugincaps"
	"github.com/LinearBits/linear-erp/internal/platform/pluginkit"
	"github.com/LinearBits/linear-erp/internal/platform/tenant"
	"github.com/LinearBits/linear-erp/internal/testutil"
	"github.com/LinearBits/linear-erp/internal/testutil/authztest"
	"github.com/LinearBits/linear-erp/internal/testutil/depstest"
)

// notesRecorder keeps the notifications written through it.
type notesRecorder struct{ rows []map[string]any }

func (n *notesRecorder) Create(_ context.Context, data map[string]any) (map[string]any, error) {
	n.rows = append(n.rows, maps.Clone(data))
	return data, nil
}

func (n *notesRecorder) writer() notificationWriter { return n }

func (n *notesRecorder) take() []string {
	var out []string
	for _, row := range n.rows {
		out = append(out, convID(row["auth_user_id"]))
	}
	n.rows = nil
	slices.Sort(out)
	return out
}

// memberReaders answers for each user in their own context: members hold a
// role in the company, viewers of them may view tasks, and a task hides from
// the user its hidden_from names.
type memberReaders struct {
	authztest.DenyAll
	members map[string]bool
	viewers map[string]bool
}

func (a memberReaders) ContextForUser(ctx context.Context, req plugincaps.AuthorizeRequest) (context.Context, error) {
	if !a.members[req.UserID] {
		return nil, apperr.Forbidden("user has no active role in this tenant/company")
	}
	scope := tenant.FromContext(ctx)
	scope.UserID = req.UserID
	return tenant.WithScope(ctx, scope), nil
}

func (a memberReaders) CheckPermission(ctx context.Context, resource, action string) error {
	if a.viewers[tenant.FromContext(ctx).UserID] && strings.EqualFold(resource, "task") && action == "view" {
		return nil
	}
	return apperr.Forbidden("no")
}

func (memberReaders) PassesDataScope(ctx context.Context, _ string, item map[string]any) bool {
	return item["hidden_from"] != tenant.FromContext(ctx).UserID
}

// companyMembers answers the member lookup from a set of ids.
type companyMembers map[string]bool

func (c companyMembers) Members(_ context.Context, ids []string) (map[string]Member, error) {
	out := map[string]Member{}
	for _, id := range ids {
		if c[id] {
			out[id] = Member{ID: id, Name: id}
		}
	}
	return out, nil
}

// failingMembers cannot read the company's members.
type failingMembers struct{}

func (failingMembers) Members(context.Context, []string) (map[string]Member, error) {
	return nil, apperr.ServiceUnavailable("down")
}

func TestReadMentionsKeepsOnePerPersonWithANameInTheText(t *testing.T) {
	got := readMentions(`[{"user_id":"u2","name":" Omar   Said "},{"id":"u3","name":"Nadia"},{"user_id":"u2","name":"Omar"},{"user_id":"u4"},{"name":"No id"},"junk"]`)
	want := []commentMention{{UserID: "u2", Name: "Omar Said"}, {UserID: "u3", Name: "Nadia"}}
	if !slices.Equal(got, want) {
		t.Fatalf("readMentions = %#v, want %#v", got, want)
	}
	if got := readMentions([]any{map[string]any{"user_id": "u2", "name": "Omar Said"}}); len(got) != 1 {
		t.Fatalf("a decoded list = %#v", got)
	}
	if got := mentionsIn("Thanks @Omar Said", want); !slices.Equal(got, want[:1]) {
		t.Fatalf("mentionsIn = %#v, want only the name still in the text", got)
	}
	if got := addedMentions(want[:1], want); !slices.Equal(got, want[1:]) {
		t.Fatalf("addedMentions = %#v, want Nadia", got)
	}
}

func TestMentionsNotifyEachReaderOnceAndEditsOnlyTheNewlyMentioned(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	repo.Seed("User", map[string]any{"id": "u1", "tenant_id": "t1", "full_name": "Amira Hassan"})
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	records := recordStub{"task/t1": {"id": "t1", "title": "Count stock", "hidden_from": "u3"}}
	authz := memberReaders{
		members: map[string]bool{"u1": true, "u2": true, "u3": true, "u4": true, "u7": true, "u8": true},
		viewers: map[string]bool{"u1": true, "u2": true, "u3": true, "u7": true, "u8": true},
	}
	notes := &notesRecorder{}
	comments := newCommentReadService(newCommentService(deps, companyMembers(authz.members)), records, authz)
	comments.notes = notes.writer
	author := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "staff"})
	mention := func(id, name string) map[string]any { return map[string]any{"user_id": id, "name": name} }

	created, err := comments.Create(author, map[string]any{
		"entity_type": "task", "entity_id": "t1",
		"content": "@Omar Said and @Karim, please count. cc @Nadia @Lina @Amira Hassan",
		"mentions": []any{
			mention("u2", "Omar Said"),
			mention("u2", "Omar Said"),    // the same person twice
			mention("u7", "Karim"),        // may read the task
			mention("u3", "Nadia"),        // outside the task's data scope
			mention("u4", "Lina"),         // no task view right
			mention("u1", "Amira Hassan"), // the author
			mention("u9", "Ghost"),        // not in the text
		},
	})
	if err != nil {
		t.Fatalf("create comment: %v", err)
	}
	if got := notes.rows; len(got) != 2 {
		t.Fatalf("notified %d people, want Omar and Karim: %#v", len(got), got)
	}
	first := notes.rows[0]
	commentID := convID(created["id"])
	if first["type"] != "mention" || first["auth_user_id"] != "u2" ||
		first["title"] != "Amira Hassan mentioned you on Count stock" ||
		first["actor_name"] != "Amira Hassan" || first["entity_type"] != "task" ||
		first["entity_id"] != "t1" || first["entity_name"] != "Count stock" ||
		first["action_url"] != "/collaboration/board?task=t1&comment="+commentID ||
		!strings.HasPrefix(convID(first["message"]), "@Omar Said and @Karim") {
		t.Fatalf("mention notification = %#v", first)
	}
	if got := notes.take(); !slices.Equal(got, []string{"u2", "u7"}) {
		t.Fatalf("notified %v, want u2 and u7", got)
	}
	stored := readMentions(created["mentions"])
	if len(stored) != 5 || slices.ContainsFunc(stored, func(m commentMention) bool { return m.UserID == "u9" }) {
		t.Fatalf("stored mentions = %#v, want the five named in the text", stored)
	}

	// An edit that adds Rana tells only Rana; Omar and Karim were told already.
	authz.members["u8"], authz.viewers["u8"] = true, true
	if _, err := comments.Update(author, commentID, map[string]any{
		"content":  "@Omar Said and @Karim, please count with @Rana.",
		"mentions": []any{mention("u2", "Omar Said"), mention("u7", "Karim"), mention("u8", "Rana")},
	}); err != nil {
		t.Fatalf("edit comment: %v", err)
	}
	if got := notes.take(); !slices.Equal(got, []string{"u8"}) {
		t.Fatalf("an edit notified %v, want only the newly mentioned u8", got)
	}

	// Pinning, or an edit that drops a name, tells nobody; the dropped name
	// stops being a mention, so bringing it back is news again.
	other := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u2", TenantID: "t1", CompanyID: "c1", Role: "staff"})
	if _, err := comments.Update(other, commentID, map[string]any{"is_pinned": true}); err != nil {
		t.Fatalf("pin: %v", err)
	}
	edited, err := comments.Update(author, commentID, map[string]any{"content": "@Karim, please count with @Rana."})
	if err != nil {
		t.Fatalf("edit without mentions: %v", err)
	}
	if got := notes.take(); len(got) != 0 {
		t.Fatalf("a pin or a shorter edit notified %v", got)
	}
	if got := readMentions(edited["mentions"]); len(got) != 2 || got[0].UserID != "u7" || got[1].UserID != "u8" {
		t.Fatalf("mentions after dropping Omar = %#v", got)
	}
	if _, err := comments.Update(author, commentID, map[string]any{
		"content":  "@Karim, @Rana and @Omar Said",
		"mentions": []any{mention("u7", "Karim"), mention("u8", "Rana"), mention("u2", "Omar Said")},
	}); err != nil {
		t.Fatalf("edit mentioning Omar again: %v", err)
	}
	if got := notes.take(); !slices.Equal(got, []string{"u2"}) {
		t.Fatalf("mentioning Omar again notified %v", got)
	}

	if _, err := comments.Create(author, map[string]any{
		"entity_type": "task", "entity_id": "t1", "content": "hello", "mentions": "u2",
	}); err == nil {
		t.Fatal("mentions that are not a list must be refused")
	}
}

// A mention names someone the @ list offers: a member of the company. An id
// from elsewhere, or of someone who has left, is refused; a mention stored
// before they left stays, so the comment can still be edited.
func TestMentionsAcceptOnlyMembersOfTheCompany(t *testing.T) {
	repo := testutil.NewMockEntityRepository()
	deps := depstest.Complete(pluginkit.ServiceDeps{CRUD: crud.NewCRUDPort(repo), Config: testutil.Config()})
	records := recordStub{"task/t1": {"id": "t1", "title": "Count stock"}}
	members := companyMembers{"u1": true, "u2": true}
	authz := memberReaders{members: members, viewers: map[string]bool{"u1": true, "u2": true}}
	comments := newCommentReadService(newCommentService(deps, members), records, authz)
	notes := &notesRecorder{}
	comments.notes = notes.writer
	author := tenant.WithScope(context.Background(), tenant.Scope{UserID: "u1", TenantID: "t1", CompanyID: "c1", Role: "staff"})
	mention := func(id, name string) map[string]any { return map[string]any{"user_id": id, "name": name} }

	_, err := comments.Create(author, map[string]any{
		"entity_type": "task", "entity_id": "t1", "content": "@Omar Said and @Stranger",
		"mentions": []any{mention("u2", "Omar Said"), mention("u5", "Stranger")},
	})
	if !apperr.IsBadRequest(err) || !strings.Contains(err.Error(), "Remove @Stranger") {
		t.Fatalf("mentioning someone outside the company: err = %v, want a refusal naming them", err)
	}
	if len(notes.rows) != 0 {
		t.Fatalf("a refused comment notified %v", notes.take())
	}

	created, err := comments.Create(author, map[string]any{
		"entity_type": "task", "entity_id": "t1", "content": "@Omar Said, count it",
		"mentions": []any{mention("u2", "Omar Said")},
	})
	if err != nil {
		t.Fatalf("mentioning a member: %v", err)
	}
	if got := notes.take(); !slices.Equal(got, []string{"u2"}) {
		t.Fatalf("notified %v, want Omar", got)
	}

	// Omar leaves. The comment keeps his mention through an edit; a new
	// mention of him is refused.
	delete(members, "u2")
	id := convID(created["id"])
	edited, err := comments.Update(author, id, map[string]any{
		"content": "@Omar Said, count it twice", "mentions": []any{mention("u2", "Omar Said")},
	})
	if err != nil {
		t.Fatalf("editing a comment that mentions someone who left: %v", err)
	}
	if got := readMentions(edited["mentions"]); len(got) != 1 || got[0].UserID != "u2" {
		t.Fatalf("mentions after the edit = %#v, want Omar kept", got)
	}
	if _, err := comments.Create(author, map[string]any{
		"entity_type": "task", "entity_id": "t1", "content": "@Omar Said again",
		"mentions": []any{mention("u2", "Omar Said")},
	}); !apperr.IsBadRequest(err) {
		t.Fatalf("mentioning someone who left: err = %v, want a refusal", err)
	}

	// A lookup that fails saves nothing rather than skipping the check.
	failing := newCommentReadService(newCommentService(deps, failingMembers{}), records, authz)
	if _, err := failing.Create(author, map[string]any{
		"entity_type": "task", "entity_id": "t1", "content": "@Amira",
		"mentions": []any{mention("u1", "Amira")},
	}); err == nil {
		t.Fatal("a comment whose mentions could not be checked must not be saved")
	}
	if _, err := failing.Create(author, map[string]any{"entity_type": "task", "entity_id": "t1", "content": "No one"}); err != nil {
		t.Fatalf("a comment without mentions needs no lookup: %v", err)
	}
}

func TestCommentLinkOpensTheDiscussion(t *testing.T) {
	for _, tc := range []struct{ entity, want string }{
		{"task", "/collaboration/board?task=t+1&comment=c1"},
		{"Project", "/collaboration/project?id=t+1&comment=c1"},
		{"invoice", ""},
	} {
		if got := commentLink(tc.entity, "t 1", "c1"); got != tc.want {
			t.Errorf("commentLink(%s) = %q, want %q", tc.entity, got, tc.want)
		}
	}
	if got := excerpt("  one\n two   three ", 9); got != "one two…" {
		t.Errorf("excerpt = %q", got)
	}
}
