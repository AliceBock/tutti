package workspace

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	agentstore "github.com/tutti-os/tutti/packages/agent/store-sqlite"
	"github.com/tutti-os/tutti/services/tuttid/biz/handoffsharing"
)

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
