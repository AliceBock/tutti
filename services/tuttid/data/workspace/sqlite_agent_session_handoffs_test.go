package workspace

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
)

func TestSQLiteStoreRailPagesIncludeOffPageHandoffMembers(t *testing.T) {
	ctx := context.Background()
	store := openTestSQLiteStore(t)
	const workspaceID = "ws-handoff-rail"
	seedTerminalAnalyticsWorkspace(t, store, workspaceID)
	seed := func(id, target, provider string, time int64) {
		t.Helper()
		_, err := store.ReportSessionState(ctx, agentactivitybiz.SessionStateReport{
			WorkspaceID: workspaceID, AgentSessionID: id, AgentTargetID: target,
			Provider: provider, Origin: "runtime", Status: "completed",
			RuntimeContext:   map[string]any{"externalImportNoProject": true},
			OccurredAtUnixMS: time,
			StartedAtUnixMS:  time,
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	seed("standalone", "local:codex", "codex", 600)
	seed("source", "local:codex", "codex", 500)
	seed("middle", "local:codex", "codex", 400)
	older, err := store.ReserveAgentSessionHandoff(ctx, workspaceID, "source", "local:claude-code")
	if err != nil || older == "" {
		t.Fatalf("reserve Claude session: (%q, %v)", older, err)
	}
	seed(older, "local:claude-code", "claude-code", 100)

	first, ok, err := store.ListSessionSections(ctx, agentactivitybiz.ListSessionSectionsInput{
		WorkspaceID: workspaceID, SectionKeys: []string{"conversations"}, LimitPerSection: 2,
	})
	if err != nil || !ok || len(first.Sections) != 1 {
		t.Fatalf("list rail sections: (%+v, %v, %v)", first, ok, err)
	}
	assertPage := func(page agentactivitybiz.SessionSectionPage, want []string) {
		t.Helper()
		ids := activitySessionIDs(page.Sessions)
		if !slices.Equal(ids, want) || page.TotalCount != 4 || !page.HasMore || page.NextCursor != "500|source" {
			t.Fatalf("got rows %v, total %d, hasMore %v, cursor %q; want rows %v, total 4, hasMore true, cursor 500|source",
				ids, page.TotalCount, page.HasMore, page.NextCursor, want)
		}
	}
	assertPage(first.Sections[0], []string{"standalone", "source", older})

	nextInput := agentactivitybiz.ListSessionSectionInput{
		WorkspaceID: workspaceID, SectionKey: "conversations",
		CursorSortTimeUnixMS: 600, CursorSessionID: "standalone", Limit: 1,
	}
	next, ok, err := store.ListSessionSection(ctx, nextInput)
	if err != nil || !ok {
		t.Fatalf("list next rail section: (%v, %v)", ok, err)
	}
	assertPage(next, []string{"source", older})

	nextInput.AgentTargetID = "local:codex"
	filtered, ok, err := store.ListSessionSection(ctx, nextInput)
	if err != nil || !ok || len(filtered.Sessions) != 1 || filtered.Sessions[0].ID != "source" {
		t.Fatalf("filtered page included a foreign target: (%+v, %v, %v)", filtered, ok, err)
	}
}

func TestSQLiteStoreHandoffMessageTimesUseChatMessages(t *testing.T) {
	ctx := context.Background()
	store := openTestSQLiteStore(t)
	const workspaceID = "ws-handoff-messages"
	seedTerminalAnalyticsWorkspace(t, store, workspaceID)
	for _, id := range []string{"source", "target", "empty"} {
		seedTerminalAnalyticsSession(t, store, workspaceID, id, "root", "", "")
	}
	for index, input := range []struct {
		session, role, kind        string
		occurred, created, deleted int64
	}{
		{"source", "user", "text", 100, 100, 0},
		{"source", "assistant", "tool_call", 900, 900, 0},
		{"source", "assistant", "text", 800, 800, 1},
		{"target", "assistant", "text", 200, 150, 0},
		{"target", "user", "text", 0, 300, 0},
	} {
		if _, err := store.writeDB.ExecContext(ctx, `
INSERT INTO workspace_agent_messages (
  workspace_id, agent_session_id, message_id, version, role, kind,
  occurred_at_unix_ms, created_at_unix_ms, updated_at_unix_ms, deleted_at_unix_ms
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, workspaceID, input.session, index+1, index+1, input.role, input.kind,
			input.occurred, input.created, 1000, input.deleted); err != nil {
			t.Fatal(err)
		}
	}
	times, err := store.ListAgentSessionHandoffMessageTimes(ctx, workspaceID, []string{"source", "target", "empty"})
	if err != nil || len(times) != 2 || times["source"] != 100 || times["target"] != 300 {
		t.Fatalf("handoff message times = %v, err = %v", times, err)
	}
}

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
	for _, entry := range []struct {
		workspace, session, target string
		want                       bool
	}{
		{workspaceID, ids[0], targetID, true},
		{workspaceID, sourceID, targetID, false},
		{workspaceID, ids[0], "local:claude-code", false},
		{"other-workspace", ids[0], targetID, false},
	} {
		found, err := store.HasAgentSessionHandoffReservation(ctx, entry.workspace, entry.session, entry.target)
		if err != nil || found != entry.want {
			t.Fatalf("reservation lookup for %v = (%t, %v), want %t", entry, found, err, entry.want)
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

func TestSQLiteStoreHandoffNewDestinationKeepsDistinctStableOrdinals(t *testing.T) {
	ctx := t.Context()
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "handoff-multiple.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	const ws, source, target = "handoff-multiple", "antigravity", "extension:dsh"
	seedTerminalAnalyticsWorkspace(t, store, ws)
	seedTerminalAnalyticsSession(t, store, ws, source, "root", "", "")
	addTarget := func(id string) {
		t.Helper()
		seedTerminalAnalyticsSession(t, store, ws, id, "root", "", "")
		if _, err := store.writeDB.ExecContext(ctx,
			"UPDATE workspace_agent_sessions SET agent_target_id = ? WHERE workspace_id = ? AND agent_session_id = ?", target, ws, id); err != nil {
			t.Fatal(err)
		}
	}
	first, err := store.ReserveAgentSessionHandoff(ctx, ws, source, target)
	if err != nil || first == "" {
		t.Fatalf("legacy destination = %q, %v", first, err)
	}
	addTarget(first)
	second, err := store.ReserveNewAgentSessionHandoff(ctx, ws, source, target, "create-second")
	if err != nil || second == "" || second == first {
		t.Fatalf("new destination = %q, %v, first = %q", second, err, first)
	}
	if retry, err := store.ReserveNewAgentSessionHandoff(ctx, ws, source, target, "create-second"); err != nil || retry != second {
		t.Fatalf("retry destination = %q, %v, want %q", retry, err, second)
	}
	addTarget(second)
	group, err := store.ListAgentSessionHandoffDestinations(ctx, ws, second, true)
	if err != nil || len(group) != 3 {
		t.Fatalf("navigation must include the active leaf and siblings: %#v, %v", group, err)
	}
	parents := map[string]string{}
	for _, member := range group {
		parents[member.SessionID] = member.SourceSessionID
	}
	if parents[first] != source || parents[second] != source || parents[source] != "" {
		t.Fatalf("handoff ancestry from a leaf = %#v", parents)
	}
	members, err := store.ListAgentSessionHandoffDestinations(ctx, ws, source, false)
	if err != nil || len(members) != 2 || members[0].SessionID != first || members[0].Ordinal != 1 ||
		members[1].SessionID != second || members[1].Ordinal != 2 {
		t.Fatalf("destinations = %#v, %v, want first (1) and second (2)", members, err)
	}
	if deleted, err := store.DeleteSession(ctx, ws, first); err != nil || !deleted {
		t.Fatalf("delete first destination = %t, %v", deleted, err)
	}
	third, err := store.ReserveNewAgentSessionHandoff(ctx, ws, source, target, "create-third")
	if err != nil || third == "" || third == second {
		t.Fatalf("third destination = %q, %v", third, err)
	}
	addTarget(third)
	members, err = store.ListAgentSessionHandoffDestinations(ctx, ws, source, false)
	if err != nil || len(members) != 2 || members[0].SessionID != second || members[0].Ordinal != 2 ||
		members[1].SessionID != third || members[1].Ordinal != 3 {
		t.Fatalf("destinations after deletion = %#v, %v, want second (2) and third (3)", members, err)
	}
}

func TestSQLiteStoreHandoffBackfillsLegacyDuplicateDestinations(t *testing.T) {
	ctx, store := openHandoffSharingFixture(t)
	const ws, source, target = "handoff", "source", "extension:dsh"
	seedTerminalAnalyticsSession(t, store, ws, source, "root", "", "")
	peer := addHandoffSharingMember(t, ctx, store, ws, source, "extension:qoder")
	first, err := store.ReserveAgentSessionHandoff(ctx, ws, source, target)
	if err != nil || first == "" {
		t.Fatalf("first legacy reservation = %q, %v", first, err)
	}
	second, err := store.ReserveAgentSessionHandoff(ctx, ws, peer, target)
	if err != nil || second == "" || second == first {
		t.Fatalf("second legacy reservation = %q, %v", second, err)
	}
	for _, id := range []string{first, second} {
		seedTerminalAnalyticsSession(t, store, ws, id, "root", "", "")
		if _, err := store.writeDB.ExecContext(ctx,
			"UPDATE workspace_agent_sessions SET agent_target_id = ?, title = 'Shared title' WHERE workspace_id = ? AND agent_session_id = ?", target, ws, id); err != nil {
			t.Fatal(err)
		}
	}
	// Model a database from the version before the ordinal backfill.
	if _, err := store.writeDB.ExecContext(ctx, "DELETE FROM tuttid_schema_migrations WHERE id = 'agent_session_handoff_ordinals_backfill_v1'"); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := store.Migrate(ctx); err != nil {
			t.Fatal(err)
		}
		members, err := store.ListAgentSessionHandoffDestinations(ctx, ws, source, false)
		if err != nil {
			t.Fatal(err)
		}
		var ordinals []int
		for _, member := range members {
			if member.TargetID == target {
				ordinals = append(ordinals, member.Ordinal)
			}
		}
		if len(ordinals) != 2 || ordinals[0] != 1 || ordinals[1] != 2 {
			t.Fatalf("legacy DSH ordinals = %v, want [1 2]", ordinals)
		}
	}
}
