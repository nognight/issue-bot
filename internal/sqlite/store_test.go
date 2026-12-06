package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"issuebot.local/core"
)

func TestExpiredClaimIsNotPublishedAgain(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "tasks.db")
	store, err := Open(ctx, path, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	req := core.Request{
		DeliveryID: "one", RepositoryID: 123, Repository: "example/demo",
		Number: 42, CommentID: 456, ActorID: 789, Actor: "developer", Command: core.Plan,
	}
	if inserted, err := store.Enqueue(ctx, req); err != nil || !inserted {
		t.Fatalf("enqueue = %t, %v", inserted, err)
	}
	task, err := store.Claim(ctx, -time.Second)
	if err != nil || task == nil {
		t.Fatalf("claim = %+v, %v", task, err)
	}

	restarted, err := Open(ctx, path, "demo")
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	if next, err := restarted.Claim(ctx, time.Minute); err != nil || next != nil {
		t.Fatalf("claim after expiry = %+v, %v", next, err)
	}
	var state core.State
	err = restarted.db.QueryRowContext(ctx, "SELECT state FROM tasks WHERE id = ?", task.ID).Scan(&state)
	if err != nil || state != core.Indeterminate {
		t.Fatalf("expired task state = %s, %v", state, err)
	}
}
