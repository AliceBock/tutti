package storesqlite

import (
	"context"
	"testing"
)

func TestSearchConversationMessagesEffectiveHistory(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t, testOptions(&staticProjectPaths{}))
	for _, id := range []string{"live", "elsewhere", "hidden", "peer", "sibling", "chats"} {
		workspace, cwd := "ws-1", "/app"
		if id == "elsewhere" {
			workspace = "ws-2"
		}
		if id == "peer" {
			cwd = "/app-worktree"
		}
		if _, err := s.ReportSessionState(ctx, SessionStateReport{WorkspaceID: workspace, AgentSessionID: id, Origin: "runtime", Provider: "codex", Cwd: cwd, Title: id, OccurredAtUnixMS: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ReportSessionMessages(ctx, SessionMessageReport{
			WorkspaceID: workspace, AgentSessionID: id, Origin: "WORKSPACE_AGENT_SESSION_ORIGIN_IMPORTED", HistoricalImport: true,
			Messages: []MessageUpdate{
				{MessageID: "first", TurnID: "one", Role: "user", Kind: "text", Status: "completed", OccurredAtUnixMS: 10, Payload: map[string]any{"text": "first 复测/确认"}},
				{MessageID: "final", TurnID: "one", Role: "assistant", Kind: "text", Status: "completed", OccurredAtUnixMS: 20, Payload: map[string]any{"text": "final"}},
				{MessageID: "removed", TurnID: "two", Role: "user", Kind: "text", Status: "completed", OccurredAtUnixMS: 30},
			},
		}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `
 UPDATE workspace_agent_messages SET payload_json=replace(payload_json,'/', '\/') WHERE message_id='first';
 UPDATE workspace_agent_sessions SET session_metadata_json=json_set(session_metadata_json,'$.visible',json('false')) WHERE agent_session_id='hidden';
 UPDATE workspace_agent_turn_history SET history_state='retracted',retracted_by_operation_id='op' WHERE turn_id='two';`); err != nil {
		t.Fatal(err)
	}
	// Worktrees and subdirectories belong to the same project. A peer
	// attached to another project and a Chat may both share the caller's cwd.
	if _, err := s.db.ExecContext(ctx, `
UPDATE workspace_agent_sessions SET rail_section_kind='project',
 rail_project_path='/app', rail_section_key='project:/app'
 WHERE agent_session_id IN ('live','peer','hidden','elsewhere');
UPDATE workspace_agent_sessions SET rail_section_kind='project',
 rail_project_path='/other', rail_section_key='project:/other' WHERE agent_session_id='sibling';
UPDATE workspace_agent_sessions SET cwd='/app/src' WHERE agent_session_id IN ('live','sibling','chats');`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input ConversationSearchInput
		want  string
	}{
		{ConversationSearchInput{WorkspaceID: "ws-1", ProjectSessionID: "live"}, "/peer/final/peer/first/live/final/live/first"},
		{ConversationSearchInput{WorkspaceID: "ws-1", SessionIDs: []string{"peer"}, Author: "user", Since: 10, Until: 20}, "/peer/first"},
		{ConversationSearchInput{WorkspaceID: "ws-1", SessionIDs: []string{}}, ""},
		{ConversationSearchInput{WorkspaceID: "ws-1", Query: "FINAL", ProjectSessionID: "live"}, "/peer/final/live/final"},
		{ConversationSearchInput{WorkspaceID: "ws-1", Query: "missing"}, ""},
		{ConversationSearchInput{WorkspaceID: "ws-1", ProjectSessionID: "chats"}, ""},
		{ConversationSearchInput{WorkspaceID: "ws-1", ProjectSessionID: "elsewhere"}, ""},
		{ConversationSearchInput{WorkspaceID: "ws-1", ProjectSessionID: "hidden"}, ""},
		{ConversationSearchInput{WorkspaceID: "ws-1", Query: "复测/确认", ProjectSessionID: "live"}, "/peer/first/live/first"},
	} {
		got := ""
		err := s.VisitConversationMessages(ctx, tc.input, func(m Message, final string) bool {
			if m.Role == "assistant" && final != m.MessageID {
				t.Fatalf("wrong final %q", final)
			}
			got += "/" + m.AgentSessionID + "/" + m.MessageID
			return true
		})
		if err != nil || got != tc.want {
			t.Fatalf("%+v got %s want %s error %v", tc.input, got, tc.want, err)
		}
	}
}
