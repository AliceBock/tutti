package workspace

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
)

func TestSQLiteStoreReserveAgentSessionHandoff(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "handoff.db")
	openStore := func() *SQLiteStore {
		store, err := OpenSQLiteStore(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = store.Close() })
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		return store
	}
	store := openStore()
	const workspaceID, sourceID, targetID = "ws-handoff", "source", "local:codex"
	seedTerminalAnalyticsWorkspace(t, store, workspaceID)
	seedTerminalAnalyticsSession(t, store, workspaceID, sourceID, "root", "", "")

	var workers sync.WaitGroup
	ids := make([]string, 6)
	for i := range ids {
		workers.Add(1)
		go func() {
			defer workers.Done()
			id, err := store.ReserveAgentSessionHandoff(ctx, workspaceID, sourceID, targetID)
			if err != nil {
				t.Errorf("reserve handoff: %v", err)
			}
			ids[i] = id
		}()
	}
	workers.Wait()
	for _, id := range ids {
		if id == "" || id != ids[0] {
			t.Fatalf("concurrent reservations = %v", ids)
		}
	}

	different, err := store.ReserveAgentSessionHandoff(ctx, workspaceID, sourceID, "local:claude-code")
	if err != nil || different == "" || different == ids[0] {
		t.Fatalf("reservation for a different target = %q, %v", different, err)
	}
	seedTerminalAnalyticsSession(t, store, workspaceID, ids[0], "root", "", "")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openStore()
	if id, err := store.ReserveAgentSessionHandoff(ctx, workspaceID, sourceID, targetID); err != nil || id != ids[0] {
		t.Fatalf("reservation after reopen = %q, %v; want %q", id, err, ids[0])
	}
	if deleted, err := store.DeleteSession(ctx, workspaceID, ids[0]); err != nil || !deleted {
		t.Fatalf("delete paired session: deleted=%t, err=%v", deleted, err)
	}
	next, err := store.ReserveAgentSessionHandoff(ctx, workspaceID, sourceID, targetID)
	if err != nil || next == "" || next == ids[0] {
		t.Fatalf("reservation after deletion = %q, %v", next, err)
	}
	if id, err := store.ReserveAgentSessionHandoff(ctx, "other-workspace", sourceID, targetID); err != nil || id != "" {
		t.Fatalf("reservation outside the source workspace = %q, %v", id, err)
	}
}
