package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

func TestHandoffSharedContextFollowsAcceptedEffectiveHistory(t *testing.T) {
	ctx, store := openHandoffSharingFixture(t)
	const ws = "handoff"
	ids := buildHandoffSharingChain(t, ctx, store, ws)
	sharedID := saveHandoffFixtureRecord(t, ctx, store, ws, ids[0], "shared commit")
	target := ids[1]
	group, err := store.SaveHandoffMaterials(ctx, ws, ids[0], 0, []handoffsharing.Material{
		{Kind: "decision", Title: "Scope", Text: "Local commit only"},
		{Kind: "task", Title: "Proposal", Text: "Push to GitHub", AgentAuthored: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	read := func(targetID string) handoffsharing.Snapshot {
		t.Helper()
		snapshot, err := store.GetHandoffSharedContext(ctx, ws, ids[0], targetID)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	if got := read(target); got.Commit == nil || got.Commit.Revision != 1 {
		t.Fatalf("new recipient must receive revision 1, got %+v", got)
	}
	content, err := json.Marshal([]map[string]any{{
		"type": "text", "text": "group shared context",
		"source": map[string]any{"kind": "handoff-shared-context", "id": sharedID, "revision": 1, "components": map[string]int{"materials": group.Revision, "epoch": group.Epoch}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	run := func(query string, args ...any) {
		t.Helper()
		if _, err := store.writeDB.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO workspace_agent_turns
	  (workspace_id, agent_session_id, turn_id, phase, outcome, created_at_unix_ms, updated_at_unix_ms, settled_at_unix_ms)
	  VALUES (?, ?, 'turn1', 'settled', 'failed', 1, 1, 1)`, ws, target)
	if _, _, err := agentstore.New(store.writeDB, agentstore.Options{}).RecordTurnSubmission(ctx, agentstore.TurnSubmission{
		WorkspaceID: ws, AgentSessionID: target, TurnID: "turn1",
		ContentJSON: string(content), CapabilityRefsJSON: "null", TuttiModeSnapshotJSON: "null",
	}); err != nil {
		t.Fatal(err)
	}
	if read(target).Commit == nil {
		t.Fatal("a persisted prompt without provider acceptance must not suppress the revision")
	}
	run(`UPDATE workspace_agent_turns SET root_provider_turn_id = 'provider-turn1'
	  WHERE workspace_id = ? AND agent_session_id = ? AND turn_id = 'turn1'`, ws, target)
	if got := read(target); got.Commit != nil || got.Materials != nil || !got.Delivered {
		t.Fatal("a revision accepted by the provider must not be offered again to its recipient")
	}
	if read(ids[2]).Commit == nil {
		t.Fatal("acceptance in one session must not suppress delivery to another member")
	}
	full := read(ids[2]).MaterialText()
	if !strings.Contains(full, "user decision") || !strings.Contains(full, "agent task") || !strings.Contains(full, "Local commit only") {
		t.Fatalf("lost authorship: %s", full)
	}
	added, err := store.SaveHandoffMaterials(ctx, ws, ids[0], group.Revision, append(group.Items, handoffsharing.Material{Kind: "artifact", Title: "Check", Text: "Tests passed", AgentAuthored: true}))
	if err != nil {
		t.Fatal(err)
	}
	delta := read(target)
	if delta.Commit != nil || delta.Delivered || !strings.Contains(delta.MaterialText(), "Tests passed") || !strings.Contains(delta.MaterialText(), "Local commit only") || strings.Contains(delta.MaterialText(), "Push to GitHub") {
		t.Fatalf("incorrect delta: %+v %s", delta, delta.MaterialText())
	}
	manualDelta, err := store.ResolveHandoffSharedContext(ctx, ws, target, handoffsharing.ContextReference{SharedID: sharedID, Revision: 1, MaterialsRevision: added.Revision, Manual: true})
	if err != nil || manualDelta.Commit == nil || manualDelta.MaterialText() != delta.MaterialText() {
		t.Fatalf("manual Git expanded materials: %+v, %v", manualDelta, err)
	}
	if _, err := store.SaveHandoffMaterials(ctx, ws, ids[0], added.Revision, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(target); !got.ResetMaterials || got.Materials == nil || len(got.Materials.Items) != 0 {
		t.Fatalf("withdrawal was not communicated: %+v", got)
	}
	ref := handoffsharing.ContextReference{SharedID: sharedID, Revision: 1}
	auto, err := store.ResolveHandoffSharedContext(ctx, ws, target, ref)
	if err != nil || !auto.Delivered || auto.Commit != nil {
		t.Fatalf("auto send after delivery = %+v, %v", auto, err)
	}
	ref.Manual = true
	manual, err := store.ResolveHandoffSharedContext(ctx, ws, target, ref)
	if err != nil || manual.Commit == nil {
		t.Fatalf("explicit resend = %+v, %v", manual, err)
	}
	run(`UPDATE workspace_agent_turn_history SET history_state = 'retracted'
	  WHERE workspace_id = ? AND agent_session_id = ? AND turn_id = 'turn1'`, ws, target)
	if read(target).Commit == nil {
		t.Fatal("a retracted submission must not suppress the revision")
	}
	index, err := store.GetHandoffMaterialIndex(ctx, ws, target)
	if err != nil || len(index.Members) == 0 || index.Members[0].SessionID != target || index.Members[0].LatestTurnOutcome != "" || index.Members[0].LatestTurnPhase != "" {
		t.Fatalf("retracted turn appeared as recent activity: %+v %v", index.Members, err)
	}
	updated, err := store.SaveHandoffSharedCommit(ctx, ws, ids[0], handoffsharing.CommitRecord{Note: "updated"}, 1)
	if err != nil || updated.Commit == nil || updated.Commit.Revision != 2 {
		t.Fatalf("updated revision = %+v, %v", updated, err)
	}
	if _, err := store.ResolveHandoffSharedContext(ctx, ws, target, ref); !errors.Is(err, handoffsharing.ErrConflict) {
		t.Fatalf("stale queued reference resolved: %v", err)
	}
	seedTerminalAnalyticsSession(t, store, ws, "unrelated", "root", "", "")
	if _, err := store.GetHandoffSharedContext(ctx, ws, ids[0], "unrelated"); !errors.Is(err, handoffsharing.ErrGroupNotFound) {
		t.Fatalf("an unrelated target read the shared record: %v", err)
	}
}

func TestSQLiteStoreHandoffSharedRecordAfterGroupSplit(t *testing.T) {
	for _, recorded := range []bool{false, true} {
		name := "unrecorded"
		if recorded {
			name = "recorded"
		}
		t.Run(name, func(t *testing.T) {
			ctx, store := openHandoffSharingFixture(t)
			const ws = "handoff"
			ids := buildHandoffSharingChain(t, ctx, store, ws)
			if recorded {
				saveHandoffFixtureRecord(t, ctx, store, ws, ids[0], "before split")
			}
			if deleted, err := store.DeleteSession(ctx, ws, ids[2]); err != nil || !deleted {
				t.Fatalf("delete bridge = %v, %v", deleted, err)
			}
			if recorded {
				for _, id := range []string{ids[0], ids[3]} {
					if _, err := store.GetHandoffMaterialIndex(ctx, ws, id); !errors.Is(err, handoffsharing.ErrConflict) {
						t.Fatalf("ambiguous index read: %v", err)
					}
					if _, err := store.GetHandoffShared(ctx, ws, id); !errors.Is(err, handoffsharing.ErrConflict) {
						t.Fatalf("a shared record spanning both active groups must remain conflicted: %v", err)
					}
				}
				return
			}
			left := saveHandoffFixtureRecord(t, ctx, store, ws, ids[0], "left")
			right := saveHandoffFixtureRecord(t, ctx, store, ws, ids[3], "right")
			if left == right {
				t.Fatal("split groups should create independent shared records")
			}
			for id, want := range map[string]string{ids[1]: left, ids[4]: right} {
				got, err := store.GetHandoffShared(ctx, ws, id)
				if err != nil || got.ID != want || got.Commit == nil {
					t.Fatalf("read independent record %q = %+v, %v", want, got, err)
				}
			}
		})
	}
}

func TestSQLiteStoreHandoffSharedRecordSurvivesRemovingOriginalMembers(t *testing.T) {
	ctx, store := openHandoffSharingFixture(t)
	const ws = "handoff"
	ids := buildHandoffSharingChain(t, ctx, store, ws)
	saved := saveHandoffFixtureRecord(t, ctx, store, ws, ids[0], "handoff")
	// A new pair forms after the last original record owners are removed.
	next := addHandoffSharingMember(t, ctx, store, ws, ids[4], "extension:dsh")
	last := addHandoffSharingMember(t, ctx, store, ws, next, "extension:dsh")
	for _, id := range ids {
		if deleted, err := store.DeleteSession(ctx, ws, id); err != nil || !deleted {
			t.Fatalf("delete original %q = %v, %v", id, deleted, err)
		}
	}
	got, err := store.GetHandoffShared(ctx, ws, last)
	if err != nil || got.ID != saved || got.Commit == nil || got.Commit.Note != "handoff" {
		t.Fatalf("previous record = %+v, %v, want shared ID %q", got, err, saved)
	}
}

func openHandoffSharingFixture(t *testing.T) (context.Context, *SQLiteStore) {
	t.Helper()
	ctx := t.Context()
	store, err := OpenSQLiteStore(filepath.Join(t.TempDir(), "handoff.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	seedTerminalAnalyticsWorkspace(t, store, "handoff")
	return ctx, store
}

func buildHandoffSharingChain(t *testing.T, ctx context.Context, store *SQLiteStore, workspaceID string) []string {
	t.Helper()
	seedTerminalAnalyticsSession(t, store, workspaceID, "source", "root", "", "")
	ids := []string{"source"}
	for _, target := range []string{"extension:dsh", "local:claude-code", "extension:antigravity", "extension:qoder"} {
		ids = append(ids, addHandoffSharingMember(t, ctx, store, workspaceID, ids[len(ids)-1], target))
	}
	return ids
}

func addHandoffSharingMember(t *testing.T, ctx context.Context, store *SQLiteStore, workspaceID, sourceID, targetID string) string {
	t.Helper()
	id, err := store.ReserveNewAgentSessionHandoff(ctx, workspaceID, sourceID, targetID, sourceID+"-request")
	if err != nil || id == "" {
		t.Fatalf("reserve member = %q, %v", id, err)
	}
	_, err = store.ReportSessionState(ctx, agentstore.SessionStateReport{
		WorkspaceID: workspaceID, AgentSessionID: id, AgentTargetID: targetID,
		Origin: "runtime", Provider: "codex", Kind: "root", Status: "active", OccurredAtUnixMS: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func saveHandoffFixtureRecord(t *testing.T, ctx context.Context, store *SQLiteStore, workspaceID, id, note string) string {
	t.Helper()
	record := handoffsharing.CommitRecord{Note: note}
	result, err := store.SaveHandoffSharedCommit(ctx, workspaceID, id, record, 0)
	if err != nil || result.ID == "" {
		t.Fatalf("save %q = %+v, %v", note, result, err)
	}
	return result.ID
}

func TestHandoffActivityPrioritizesCallerAndActiveMembersWhenTruncated(t *testing.T) {
	ctx, store := openHandoffSharingFixture(t)
	const ws = "handoff"
	ids := buildHandoffSharingChain(t, ctx, store, ws)
	for len(ids) < 14 {
		ids = append(ids, addHandoffSharingMember(t, ctx, store, ws, ids[len(ids)-1], "local:codex"))
	}
	seedTerminalAnalyticsTurn(t, store, ws, ids[0], "started", agentstore.TurnOriginUserPrompt, 20)
	last := ids[len(ids)-1]
	index, err := store.GetHandoffMaterialIndex(ctx, ws, last)
	if err != nil || !index.MembersTruncated || len(index.Members) != 12 || index.Members[0].SessionID != last || index.Members[1].SessionID != ids[0] {
		t.Fatalf("bounded membership: %+v %v", index.Members, err)
	}
}
