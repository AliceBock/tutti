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

func TestSQLiteStoreReserveAgentSessionHandoffReusesPairedSessionOfTarget(t *testing.T) {
	ctx := context.Background()
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "handoff-reuse.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	const ws = "ws-reuse"
	setTarget := func(id, target string) {
		t.Helper()
		if _, err := store.writeDB.ExecContext(ctx,
			`UPDATE workspace_agent_sessions SET agent_target_id = ? WHERE workspace_id = ? AND agent_session_id = ?`,
			target, ws, id); err != nil {
			t.Fatal(err)
		}
	}
	seedTerminalAnalyticsWorkspace(t, store, ws)
	seedTerminalAnalyticsSession(t, store, ws, "sess-a", "root", "", "")
	setTarget("sess-a", "local:codex")

	idB, err := store.ReserveAgentSessionHandoff(ctx, ws, "sess-a", "extension:dsh")
	if err != nil || idB == "" {
		t.Fatalf("reserve A->B = (%q, %v)", idB, err)
	}
	seedTerminalAnalyticsSession(t, store, ws, idB, "root", "", "")
	setTarget(idB, "extension:dsh")

	// Handing B back to Codex must point at A, not reserve a new session.
	back, err := store.ReserveAgentSessionHandoff(ctx, ws, idB, "local:codex")
	if err != nil || back != "sess-a" {
		t.Fatalf("reserve B->codex = (%q, %v), want sess-a", back, err)
	}
	// And A to DSH again keeps B.
	again, err := store.ReserveAgentSessionHandoff(ctx, ws, "sess-a", "extension:dsh")
	if err != nil || again != idB {
		t.Fatalf("reserve A->dsh again = (%q, %v), want %q", again, err, idB)
	}
}

func TestSQLiteStoreListPairedAgentSessionHandoffIDs(t *testing.T) {
	ctx := context.Background()
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "handoff-paired.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	const ws = "ws-paired"
	seedTerminalAnalyticsWorkspace(t, store, ws)
	seedTerminalAnalyticsSession(t, store, ws, "sess-a", "root", "", "")
	seedTerminalAnalyticsSession(t, store, ws, "sess-unrelated", "root", "", "")

	idB, err := store.ReserveAgentSessionHandoff(ctx, ws, "sess-a", "extension:dsh")
	if err != nil || idB == "" {
		t.Fatalf("reserve A->B = (%q, %v)", idB, err)
	}
	seedTerminalAnalyticsSession(t, store, ws, idB, "root", "", "")

	idC, err := store.ReserveAgentSessionHandoff(ctx, ws, idB, "extension:antigravity")
	if err != nil || idC == "" {
		t.Fatalf("reserve B->C = (%q, %v)", idC, err)
	}
	seedTerminalAnalyticsSession(t, store, ws, idC, "root", "", "")

	// Uncreated reservation should be omitted.
	if _, err := store.ReserveAgentSessionHandoff(ctx, ws, "sess-a", "local:claude-code"); err != nil {
		t.Fatalf("reserve uncreated: %v", err)
	}

	// Deleted paired session should be omitted.
	idDeleted, err := store.ReserveAgentSessionHandoff(ctx, ws, "sess-a", "local:cursor")
	if err != nil || idDeleted == "" {
		t.Fatalf("reserve deleted = (%q, %v)", idDeleted, err)
	}
	seedTerminalAnalyticsSession(t, store, ws, idDeleted, "root", "", "")
	if deleted, err := store.DeleteSession(ctx, ws, idDeleted); err != nil || !deleted {
		t.Fatalf("delete paired session: %t, %v", deleted, err)
	}

	for _, check := range []struct {
		from string
		want map[string]bool
	}{
		{"sess-a", map[string]bool{idB: true, idC: true}},
		{idB, map[string]bool{"sess-a": true, idC: true}},
		{idC, map[string]bool{"sess-a": true, idB: true}},
		{"sess-unrelated", map[string]bool{}},
	} {
		got, err := store.ListPairedAgentSessionHandoffIDs(ctx, ws, check.from)
		if err != nil {
			t.Fatalf("ListPairedAgentSessionHandoffIDs(%s) error = %v", check.from, err)
		}
		if len(got) != len(check.want) {
			t.Fatalf("ListPairedAgentSessionHandoffIDs(%s) = %v, want %v", check.from, got, check.want)
		}
		for _, id := range got {
			if !check.want[id] {
				t.Fatalf("ListPairedAgentSessionHandoffIDs(%s) included unexpected %q", check.from, id)
			}
		}
	}

	groups, err := store.ListAgentSessionHandoffGroupIDs(ctx, ws, []string{"sess-a", idB, idC, "sess-unrelated", idDeleted})
	if err != nil {
		t.Fatalf("ListAgentSessionHandoffGroupIDs() error = %v", err)
	}
	groupA := groups["sess-a"]
	if groupA == "" || groups[idB] != groupA || groups[idC] != groupA {
		t.Fatalf("expected sess-a, %s, %s to share a non-empty group ID, got %v", idB, idC, groups)
	}
	if _, ok := groups["sess-unrelated"]; ok {
		t.Fatalf("unrelated session should not have a handoff group: %v", groups)
	}
	if _, ok := groups[idDeleted]; ok {
		t.Fatalf("deleted session should not have a handoff group: %v", groups)
	}
}
