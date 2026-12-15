package audit

import (
	"context"
	"errors"
	"testing"
)

// userRepo is a capture repository that also holds user records.
type userRepo struct {
	captureRepo
	users map[string]map[string]any
	reads int
}

func (r *userRepo) Get(_ context.Context, entity, id string) (map[string]any, error) {
	r.reads++
	if row, ok := r.users[id]; ok && entity == "User" {
		return row, nil
	}
	return nil, errors.New("not found")
}

// The activity feed shows who acted from user_name; a row that carries the
// actor's id only reads "Someone created ...". The name is read once per
// actor, not once per row.
func TestWorkerPool_NamesTheActorFromTheUserRecordOncePerActor(t *testing.T) {
	repo := &userRepo{
		captureRepo: captureRepo{created: make(chan createCall, 8)},
		users: map[string]map[string]any{
			"u-1": {"id": "u-1", "full_name": "Mona Adel", "email": "mona@example.com"},
			"u-2": {"id": "u-2", "full_name": " ", "email": "till@example.com"},
		},
	}
	pool := NewWorkerPool(repo, 1, 4)
	write := func(userID string, payload map[string]any) map[string]any {
		t.Helper()
		if err := pool.write(WorkItem{Payload: payload, TenantID: "t-1", UserID: userID}); err != nil {
			t.Fatal(err)
		}
		return (<-repo.created).payload
	}

	first := write("u-1", map[string]any{"id": "a-1", "actor_id": "u-1"})
	if first["user_name"] != "Mona Adel" || first["user_email"] != "mona@example.com" {
		t.Fatalf("the row must name its actor, got %#v", first)
	}
	write("u-1", map[string]any{"id": "a-2", "actor_id": "u-1"})
	if repo.reads != 1 {
		t.Fatalf("user reads = %d, want one per actor", repo.reads)
	}
	if got := write("u-2", map[string]any{"id": "a-3"}); got["user_name"] != "till@example.com" {
		t.Fatalf("an actor without a recorded name is named by e-mail, got %#v", got)
	}
	// An actor that is not a readable user: the row is still written, and not looked up again.
	unknown := write("ghost", map[string]any{"id": "a-4"})
	write("ghost", map[string]any{"id": "a-5"})
	if _, named := unknown["user_name"]; named || repo.reads != 3 {
		t.Fatalf("unknown actor: row %#v, reads %d (want unnamed, 3 reads)", unknown, repo.reads)
	}
	if got := write("u-1", map[string]any{"id": "a-6", "user_name": "API key: reports"}); got["user_name"] != "API key: reports" {
		t.Fatalf("a row that names its actor keeps the name, got %#v", got)
	}
	if got := write("", map[string]any{"id": "a-7"}); got["user_name"] != nil {
		t.Fatalf("a row without an actor names nobody, got %#v", got)
	}
}

func TestWorkerPool_SubmitReturnsFalseWhenQueueFull(t *testing.T) {
	pool := NewWorkerPool(nil, 1, 1)

	ok1 := pool.Submit(WorkItem{Payload: map[string]any{"id": "1"}})
	ok2 := pool.Submit(WorkItem{Payload: map[string]any{"id": "2"}})

	if !ok1 {
		t.Fatal("first submit should succeed")
	}
	if ok2 {
		t.Fatal("second submit should fail when queue is full")
	}
}

func TestWorkerPool_SubmitReturnsFalseAfterShutdown(t *testing.T) {
	pool := NewWorkerPool(nil, 1, 1)

	if err := pool.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown failed: %v", err)
	}
	if ok := pool.Submit(WorkItem{Payload: map[string]any{"id": "1"}}); ok {
		t.Fatal("submit should fail after shutdown")
	}
}

func TestWorkerPool_StatsTracksSubmittedAndDropped(t *testing.T) {
	pool := NewWorkerPool(nil, 1, 1)

	_ = pool.Submit(WorkItem{Payload: map[string]any{"id": "1"}})
	_ = pool.Submit(WorkItem{Payload: map[string]any{"id": "2"}}) // dropped

	stats := pool.Stats()
	if stats.Submitted != 1 {
		t.Fatalf("submitted=%d, want 1", stats.Submitted)
	}
	if stats.Dropped != 1 {
		t.Fatalf("dropped=%d, want 1", stats.Dropped)
	}
	if stats.Written != 0 {
		t.Fatalf("written=%d, want 0", stats.Written)
	}
	if stats.Failed != 0 {
		t.Fatalf("failed=%d, want 0", stats.Failed)
	}
}
