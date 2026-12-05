package agent

import (
	"context"
	"testing"

	agentactivitybiz "github.com/tutti-os/tutti/packages/agent/store-sqlite"
)

func TestSessionDetailPreservesHandoffGroupFromSessionList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const workspaceID = "workspace-1"
	wantGroups := map[string]string{"session-a": "session-a", "session-b": "session-a"}
	reader := &fakeSessionReader{sessions: map[string]PersistedSession{}}
	for _, sessionID := range []string{"session-a", "session-b", "unpaired"} {
		reader.sessions[workspaceID+":"+sessionID] = PersistedSession{
			ID: sessionID, WorkspaceID: workspaceID, Provider: "codex",
			RailSectionKey: "conversations", CreatedAtUnixMS: 1, UpdatedAtUnixMS: 2,
			Metadata: agentactivitybiz.SessionMetadata{Visible: true},
		}
	}
	service := newIsolatedAgentService(newFakeRuntime())
	service.SessionReader = reader
	service.HandoffSessionReader = handoffGroupQueryReader{groups: wantGroups}

	sessions, err := service.List(ctx, workspaceID)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(sessions) != len(reader.sessions) {
		t.Fatalf("List returned %d sessions, want %d", len(sessions), len(reader.sessions))
	}
	for _, session := range sessions {
		want := wantGroups[session.ID]
		if session.HandoffGroupID != want {
			t.Errorf("List handoff group for %s = %q, want %q", session.ID, session.HandoffGroupID, want)
		}
		for _, projection := range []SessionDetailProjection{
			SessionDetailProjectionMessageHydration,
			SessionDetailProjectionFull,
		} {
			detail, err := service.GetDetailWithProjection(ctx, workspaceID, session.ID, projection)
			if err != nil {
				t.Fatalf("GetDetailWithProjection(%s, %s): %v", session.ID, projection, err)
			}
			if got := detail.Session.HandoffGroupID; got != want {
				t.Errorf("%s handoff group for %s = %q, want %q", projection, session.ID, got, want)
			}
		}
	}
}

type handoffGroupQueryReader struct {
	fakeHandoffSessionReader
	groups map[string]string
}

func (r handoffGroupQueryReader) ListAgentSessionHandoffGroupIDs(_ context.Context, _ string, sessionIDs []string) (map[string]string, error) {
	groups := make(map[string]string)
	for _, id := range sessionIDs {
		if group, ok := r.groups[id]; ok {
			groups[id] = group
		}
	}
	return groups, nil
}
